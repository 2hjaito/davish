// Package docker lists, inspects and controls containers through the
// docker CLI on the server. The Docker socket is never forwarded.
package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// app is the name commands are recorded under in the audit log.
const app = "docker"

// Runner runs a command on a server and records it in the audit log.
type Runner interface {
	Run(ctx context.Context, serverID, app string, cmd shellx.Command) (audit.Result, error)
	RunLine(ctx context.Context, serverID, app, line string) (audit.Result, error)
}

// Container is one row of docker ps -a.
type Container struct {
	ID    string `json:"id"` // full ID
	Name  string `json:"name"`
	Image string `json:"image"`
	// State is created, running, restarting, paused, exited, removing or dead.
	State string `json:"state"`
	// Status is docker's own summary: "Up 3 hours", "Exited (1) 2 minutes ago".
	Status  string `json:"status"`
	Ports   string `json:"ports"`
	Command string `json:"command"`
	Created string `json:"created"`
	// RunningFor is docker's "6 days ago": since it was created.
	RunningFor string `json:"runningFor"`
	// Project and Service come from docker compose's labels, empty for a
	// container started by hand.
	Project string `json:"project,omitempty"`
	Service string `json:"service,omitempty"`
	// ProjectDir and ProjectFile are where the compose project lives: its
	// working folder and first compose file.
	ProjectDir  string `json:"projectDir,omitempty"`
	ProjectFile string `json:"projectFile,omitempty"`
}

// readTimeout bounds a read: a hung docker daemon must not leave the app
// waiting for ever. Volumes need longer, docker system df -v adds up sizes.
const (
	readTimeout   = 30 * time.Second
	volumeTimeout = 90 * time.Second
)

// read runs a command that only reads, within limit.
func (s *Service) read(ctx context.Context, serverID string, cmd shellx.Command, limit time.Duration) (audit.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	res, err := s.exec(ctx, serverID, cmd)
	if errors.Is(err, context.DeadlineExceeded) {
		return res, apperr.New(apperr.CmdTimeout, "docker did not answer in time")
	}
	return res, err
}

// Service talks to the docker or podman CLI on each server.
type Service struct {
	run   Runner
	root  Root
	conns Conns

	// mu guards avail and chosen: each server's runtimes, once asked, and
	// the one the user picked when it has both (ADR 0039).
	mu     sync.Mutex
	avail  map[string][]Runtime
	chosen map[string]string
}

// New creates the service.
func New(run Runner) *Service {
	return &Service{run: run, avail: map[string][]Runtime{}, chosen: map[string]string{}}
}

// List returns every container, running or not, sorted by name.
func (s *Service) List(ctx context.Context, serverID string) ([]Container, error) {
	rt := s.runtime(ctx, serverID)
	res, err := s.read(ctx, serverID, rt.cmd("ps", "-a", "--no-trunc", "--format", "{{json .}}"), readTimeout)
	if err != nil {
		return nil, err
	}
	if err := checkExit(res); err != nil {
		return nil, err
	}
	return parsePS(res.Stdout, time.Now())
}

func parsePS(out []byte, now time.Time) ([]Container, error) {
	// An empty list, not nil: JSON null reads as "still loading" in the app.
	list := []Container{}
	err := eachJSON(out, func(line []byte) error {
		// Docker gives every field as text; Podman gives names, command and
		// ports as lists, labels as an object, and no status text.
		var r struct {
			ID, Image, State, Status, CreatedAt, RunningFor string
			Names, Command, Ports, Labels                   json.RawMessage
			Created                                         json.RawMessage
			StartedAt, ExitedAt                             int64
			ExitCode                                        int
		}
		if err := json.Unmarshal(line, &r); err != nil {
			return err
		}
		labels := labelsOf(r.Labels)
		c := Container{
			ID:         r.ID,
			Name:       strings.Split(textOrList(r.Names, ","), ",")[0],
			Image:      r.Image,
			State:      r.State,
			Status:     r.Status,
			Ports:      portsOf(r.Ports),
			Command:    strings.Trim(textOrList(r.Command, " "), `"`),
			Created:    r.CreatedAt,
			RunningFor: r.RunningFor,
			Project:    labels["com.docker.compose.project"],
			Service:    labels["com.docker.compose.service"],
			ProjectDir: labels["com.docker.compose.project.working_dir"],
			// Several compose files are joined with commas: the first one is kept.
			ProjectFile: strings.Split(labels["com.docker.compose.project.config_files"], ",")[0],
		}
		if c.Created == "" {
			if t, ok := timeOf(r.Created); ok {
				c.Created = t.Local().Format(dockerTime)
				c.RunningFor = humanDuration(now.Sub(t)) + " ago"
			}
		}
		if c.Status == "" {
			c.Status = podmanStatus(r.State, r.ExitCode, r.StartedAt, r.ExitedAt, now)
		}
		list = append(list, c)
		return nil
	})
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "unexpected docker ps output", err)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

// label reads key from docker's "k=v,k=v" label list.
func label(labels, key string) string {
	for kv := range strings.SplitSeq(labels, ",") {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}

// eachJSON calls fn for every non-empty line of out.
func eachJSON(out []byte, fn func(line []byte) error) error {
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := fn(line); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Stats is a running container's resource use, from docker stats.
type Stats struct {
	ID       string  `json:"id"`
	CPU      float64 `json:"cpu"` // percent of one core, can pass 100
	MemUsed  int64   `json:"memUsed"`
	MemLimit int64   `json:"memLimit"`
	PIDs     int     `json:"pids"`
}

// Stats samples every running container once. docker stats waits for a
// second sample to compute CPU, so this takes about two seconds; the UI
// asks for it apart from List.
func (s *Service) Stats(ctx context.Context, serverID string) ([]Stats, error) {
	rt := s.runtime(ctx, serverID)
	if rt.Podman {
		return s.podmanStats(ctx, serverID, rt)
	}
	res, err := s.read(ctx, serverID, rt.cmd("stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"), readTimeout)
	if err != nil {
		return nil, err
	}
	if err := checkExit(res); err != nil {
		return nil, err
	}
	return parseStats(res.Stdout)
}

func parseStats(out []byte) ([]Stats, error) {
	list := []Stats{}
	err := eachJSON(out, func(line []byte) error {
		var r struct{ ID, CPUPerc, MemUsage, PIDs string }
		if err := json.Unmarshal(line, &r); err != nil {
			return err
		}
		st := Stats{ID: r.ID, CPU: percent(r.CPUPerc)}
		used, limit, _ := strings.Cut(r.MemUsage, "/")
		st.MemUsed = size(used)
		st.MemLimit = size(limit)
		st.PIDs, _ = strconv.Atoi(strings.TrimSpace(r.PIDs))
		list = append(list, st)
		return nil
	})
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "unexpected docker stats output", err)
	}
	return list, nil
}

// podmanStatsFormat names fields Podman's stats template has, as docker's
// does; its {{json .}} is another shape (ADR 0039).
const podmanStatsFormat = "{{.ID}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.PIDs}}"

func (s *Service) podmanStats(ctx context.Context, serverID string, rt Runtime) ([]Stats, error) {
	res, err := s.read(ctx, serverID, rt.cmd("stats", "--no-stream", "--no-trunc", "--format", podmanStatsFormat), readTimeout)
	if err != nil {
		return nil, err
	}
	if err := checkExit(res); err != nil {
		return nil, err
	}
	return parsePodmanStats(res.Stdout), nil
}

// parsePodmanStats reads podmanStatsFormat's lines: ID, "1.23%",
// "12.5MB / 2.08GB", PIDs. A line it cannot read is left out.
func parsePodmanStats(out []byte) []Stats {
	list := []Stats{}
	for line := range strings.SplitSeq(string(out), "\n") {
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) < 4 || f[0] == "" {
			continue
		}
		st := Stats{ID: f[0], CPU: percent(f[1])}
		used, limit, _ := strings.Cut(f[2], "/")
		st.MemUsed = size(used)
		st.MemLimit = size(limit)
		st.PIDs, _ = strconv.Atoi(strings.TrimSpace(f[3]))
		list = append(list, st)
	}
	return list
}

func percent(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "%"), 64)
	return v
}

var sizeRE = regexp.MustCompile(`^([0-9.]+)\s*([A-Za-z]*)$`)

var sizeUnits = map[string]float64{
	"": 1, "b": 1,
	"kb": 1e3, "mb": 1e6, "gb": 1e9, "tb": 1e12,
	"kib": 1 << 10, "mib": 1 << 20, "gib": 1 << 30, "tib": 1 << 40,
}

// size reads docker's human sizes: "1.004MiB", "7.749GiB", "0B", "12kB".
func size(s string) int64 {
	m := sizeRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	mult, ok := sizeUnits[strings.ToLower(m[2])]
	if err != nil || !ok {
		return 0
	}
	return int64(v * mult)
}

// checkExit maps a failed docker command to an error code, and keeps what the
// client itself said: docker explains a failure better than a code can, and a
// panel that shows nothing at all explains nothing (#705).
func checkExit(res audit.Result) error {
	if res.Exit == 0 {
		return nil
	}
	if res.Exit == 127 {
		return apperr.New(apperr.CmdMissing, "docker is not installed on the server")
	}
	msg := string(res.Stderr)
	if strings.TrimSpace(msg) == "" {
		// A client that complains on its output stream still says why.
		msg = string(res.Stdout)
	}
	switch {
	// Not in the docker group, and no way to root: the socket is root's.
	case SocketDenied(res):
		return apperr.New(apperr.CmdNeedsRoot, "the docker socket requires root")
	case strings.Contains(msg, "No such container"):
		return apperr.New(apperr.NotFound, "no such container")
	// Docker Desktop's client answering for a distribution it does not
	// manage: "The command 'docker' could not be found in this WSL 2 distro.
	// We recommend to activate the WSL integration in Docker Desktop
	// settings." There is no daemon and no socket here, and docker says so
	// itself.
	case noEngineHere(msg):
		return apperr.New(apperr.DockerNoEngine, say(msg))
	case strings.Contains(msg, "Cannot connect to the Docker daemon"), strings.Contains(msg, "Is the docker daemon running"):
		return apperr.New(apperr.DockerDown, "the docker daemon is not running: "+say(msg))
	}
	return apperr.New(apperr.CmdFailed, "docker failed: "+say(msg))
}

// noEngineHere reports whether the client said that no engine answers where it
// was asked — not that the daemon is down, but that there is nothing to reach.
func noEngineHere(msg string) bool {
	return strings.Contains(msg, "could not be found in this WSL") ||
		strings.Contains(msg, "activate the WSL integration")
}

// say is the client's own words on one short line, for a message the user
// reads: never more than a sentence or two of it, since docker can be wordy
// and none of it is a log Davish keeps.
func say(b string) string {
	s := strings.Join(strings.Fields(b), " ")
	if s == "" {
		return "it printed nothing"
	}
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
