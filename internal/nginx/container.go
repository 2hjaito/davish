package nginx

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/docker"
	"davish/internal/shellx"
)

// nginx in a container (#370). The config is copied out with docker cp,
// which needs no shell in the image and sees the container's mounts. A
// file that a bind mount or a volume puts on the server is edited there;
// a file that lives only in the container is shown read-only, since edits
// to it are lost when the container is recreated. nginx -t and the reload
// run in the container with docker exec.

// Engine tells which container CLI a server uses, docker or podman, as the
// Docker app picked it (ADR 0039).
type Engine interface {
	Bin(ctx context.Context, serverID string) string
}

// UseEngine lets the service reach nginx in containers through e's CLI.
func (s *Service) UseEngine(e Engine) { s.engine = e }

func (s *Service) bin(ctx context.Context, serverID string) string {
	if s.engine == nil {
		return docker.RuntimeDocker.Bin
	}
	return s.engine.Bin(ctx, serverID)
}

// ContainerConfig is the nginx of one container: its sites and what tests
// and reloads it.
type ContainerConfig struct {
	Container string `json:"container"`
	Image     string `json:"image"`
	// Managed is set for nginx-proxy-manager, which writes its nginx files
	// from its own database: they are shown, never edited.
	Managed bool   `json:"managed"`
	Sites   []Site `json:"sites"`
	// Test and Reload are exactly what ContainerTest and ContainerReload run.
	Test   string `json:"test"`
	Reload string `json:"reload"`
}

const (
	// etcNginx is copied out of every container.
	etcNginx = "/etc/nginx"
	// mainConf is a site of its own in a container when it holds server
	// blocks, as it often does there.
	mainConf = "/etc/nginx/nginx.conf"
	// npmData is where nginx-proxy-manager writes its hosts, one folder
	// per kind.
	npmData = "/data/nginx"
)

var npmDirs = []string{"proxy_host", "redirection_host", "dead_host", "stream"}

// containerTimeout bounds a docker command: a hung daemon must not leave
// the app waiting for ever.
const containerTimeout = 30 * time.Second

// mount is one mount of a container, as docker inspect lists it.
type mount struct {
	Type        string
	Source      string // on the server
	Destination string // in the container
}

// container is what matters here of docker inspect.
type container struct {
	Name    string
	Image   string
	Running bool
	Mounts  []mount
}

func parseContainer(out []byte) (container, error) {
	var docs []struct {
		Name   string
		State  struct{ Running bool }
		Config struct{ Image string }
		Mounts []mount
	}
	if err := json.Unmarshal(out, &docs); err != nil || len(docs) != 1 {
		return container{}, apperr.New(apperr.Internal, "unexpected docker inspect output")
	}
	d := docs[0]
	return container{Name: strings.TrimPrefix(d.Name, "/"), Image: d.Config.Image, Running: d.State.Running, Mounts: d.Mounts}, nil
}

// onServer gives where the container's path p lives on the server, when a
// bind mount or a volume puts it there; file is set when p is itself the
// mount, a file mounted on its own.
func onServer(mounts []mount, p string) (host string, file, ok bool) {
	best, bestDst := -1, ""
	for i, m := range mounts {
		if (m.Type != "bind" && m.Type != "volume") || m.Source == "" || m.Destination == "" {
			continue
		}
		d := path.Clean(m.Destination)
		if p != d && !strings.HasPrefix(p, strings.TrimSuffix(d, "/")+"/") {
			continue
		}
		if best < 0 || len(d) > len(bestDst) {
			best, bestDst = i, d
		}
	}
	if best < 0 {
		return "", false, false
	}
	src := mounts[best].Source
	if p == bestDst {
		return src, true, true
	}
	return path.Join(src, strings.TrimPrefix(p, bestDst)), false, true
}

// npmImage matches nginx-proxy-manager's repository, as the Docker app's
// tech.ts does.
var npmImage = regexp.MustCompile(`(^|/)nginx-proxy-manager$`)

// managedImage tells nginx-proxy-manager from its image reference.
func managedImage(image string) bool {
	r, _, _ := strings.Cut(image, "@")
	if i := strings.LastIndex(r, ":"); i > strings.LastIndex(r, "/") {
		r = r[:i]
	}
	return npmImage.MatchString(strings.ToLower(r))
}

// containerSites lists the sites of a container from the copy of
// /etc/nginx, and of /data/nginx for nginx-proxy-manager (nil otherwise).
// Nothing toggles: the links in sites-enabled live in the container.
func containerSites(etc, data *tree, c container) []Site {
	managed := managedImage(c.Image)
	sites := listSites(etc)
	for i := range sites {
		sites[i].Toggleable = false
	}
	if text, err := etc.read(mainConf); err == nil && len(Parse(text).Servers) > 0 {
		main := Site{Name: path.Base(mainConf), Path: mainConf, Kind: KindConf, Enabled: true}
		readSite(etc, &main, Parse)
		sites = append(sites, main)
	}
	if managed && data != nil {
		for _, dir := range npmDirs {
			for _, name := range data.names(path.Join(npmData, dir)) {
				if !strings.HasSuffix(name, ".conf") {
					continue
				}
				site := Site{Name: dir + "/" + name, Path: path.Join(npmData, dir, name), Kind: KindConf, Enabled: true}
				readSite(data, &site, Parse)
				sites = append(sites, site)
			}
		}
	}
	if !managed {
		for i := range sites {
			// Through a link, the file to edit is where the link ends.
			sites[i].HostPath, sites[i].FileMount, _ = onServer(c.Mounts, etc.resolve(sites[i].Path))
		}
	}
	sortSites(sites)
	return sites
}

// docker runs line, docker or podman commands, and again as root when the
// docker socket refuses the user, as the Docker app does (ADR 0018).
// Without a way to root the refusal stays in the result; sudo's own
// errors, such as SUDO_PASSWORD_REQUIRED, reach the UI to ask.
func (s *Service) docker(ctx context.Context, serverID, line string) (audit.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, containerTimeout)
	defer cancel()
	res, err := s.run.RunLine(ctx, serverID, app, line)
	if errors.Is(err, context.DeadlineExceeded) {
		return res, apperr.New(apperr.CmdTimeout, "docker did not answer in time")
	}
	if err != nil || !docker.SocketDenied(res) {
		return res, err
	}
	rres, ok, rerr := s.asRoot(ctx, serverID, line)
	if rerr != nil || ok {
		return rres, rerr
	}
	return res, nil
}

// dockerFailed maps a failure of docker itself rather than of the command
// run in the container; nil when docker did its part.
func dockerFailed(res audit.Result) error {
	if res.Exit == 0 {
		return nil
	}
	msg := string(res.Stderr)
	switch {
	case docker.SocketDenied(res):
		return apperr.New(apperr.CmdNeedsRoot, "the docker socket requires root")
	case strings.Contains(strings.ToLower(msg), "no such container"):
		return apperr.New(apperr.NotFound, "no such container")
	case strings.Contains(msg, "is not running"), strings.Contains(msg, "container state improper"):
		return apperr.New(apperr.CmdFailed, "the container is not running")
	case strings.Contains(msg, "Cannot connect to the Docker daemon"), strings.Contains(msg, "Is the docker daemon running"):
		return apperr.New(apperr.DockerDown, "the docker daemon is not running")
	}
	return nil
}

// dockerError is the error of a failed docker command.
func dockerError(res audit.Result) error {
	if res.Exit == 127 {
		return apperr.New(apperr.CmdMissing, "docker is not installed on the server")
	}
	if err := dockerFailed(res); err != nil {
		return err
	}
	return apperr.New(apperr.CmdFailed, "docker failed")
}

// execFailed maps a docker exec that did not get to run nginx.
func execFailed(res audit.Result) error {
	if (res.Exit == 126 || res.Exit == 127) && strings.Contains(string(res.Stderr), "executable file not found") {
		return apperr.New(apperr.CmdMissing, "nginx is not in the container")
	}
	return dockerFailed(res)
}

func (s *Service) inspect(ctx context.Context, serverID, bin, name string) (container, error) {
	res, err := s.docker(ctx, serverID, shellx.Cmd(bin, "inspect", "--type", "container", name).String())
	if err != nil {
		return container{}, err
	}
	if res.Exit != 0 {
		return container{}, dockerError(res)
	}
	return parseContainer(res.Stdout)
}

// copyOut reads src out of the container into t with docker cp; found is
// false when the container has no such path.
func (s *Service) copyOut(ctx context.Context, serverID, bin, name, src string, t *tree) (found bool, err error) {
	res, err := s.docker(ctx, serverID, shellx.Cmd(bin, "cp", name+":"+src, "-").String())
	if err != nil {
		return false, err
	}
	if res.Exit != 0 {
		// Docker's own failures first: a missing socket also says "no such
		// file or directory".
		if err := dockerFailed(res); err != nil {
			return false, err
		}
		msg := strings.ToLower(string(res.Stderr))
		if strings.Contains(msg, "could not find the file") || strings.Contains(msg, "could not be found on container") ||
			strings.Contains(msg, "no such file or directory") {
			return false, nil
		}
		return false, dockerError(res)
	}
	if err := t.add(src, res.Stdout); err != nil {
		return false, apperr.Wrap(apperr.Internal, "unexpected docker cp output", err)
	}
	return true, nil
}

// containerCommands are the test, the reload (only after the test passes)
// and both as root, for a terminal.
func containerCommands(bin, name string) (test, reload, sudo string) {
	t := shellx.Cmd(bin, "exec", name, "nginx", "-t")
	r := shellx.Cmd(bin, "exec", name, "nginx", "-s", "reload")
	return t.String(), t.String() + " && " + r.String(),
		shellx.Cmd("sudo", t.Args()...).String() + " && " + shellx.Cmd("sudo", r.Args()...).String()
}

// ContainerList reads the nginx config of the container name, with the
// certificates of enabled sites.
func (s *Service) ContainerList(ctx context.Context, serverID, name string) (ContainerConfig, error) {
	if err := docker.CheckName(name); err != nil {
		return ContainerConfig{}, err
	}
	bin := s.bin(ctx, serverID)
	c, err := s.inspect(ctx, serverID, bin, name)
	if err != nil {
		return ContainerConfig{}, err
	}
	etc := newTree()
	found, err := s.copyOut(ctx, serverID, bin, name, etcNginx, etc)
	if err != nil {
		return ContainerConfig{}, err
	}
	if !found {
		return ContainerConfig{}, apperr.New(apperr.NotFound, "the container has no /etc/nginx")
	}
	managed := managedImage(c.Image)
	var data *tree
	if managed {
		data = newTree()
		found, err := s.copyOut(ctx, serverID, bin, name, npmData, data)
		if err != nil {
			return ContainerConfig{}, err
		}
		if !found {
			data = nil
		}
	}
	cfg := ContainerConfig{Container: name, Image: c.Image, Managed: managed, Sites: containerSites(etc, data, c)}
	cfg.Test, cfg.Reload, _ = containerCommands(bin, name)
	read := s.containerReader(serverID, c.Mounts, etc, data)
	for i := range cfg.Sites {
		if cfg.Sites[i].Enabled {
			cfg.Sites[i].Certs = s.certs.check(read, serverID, cfg.Sites[i].Servers)
		}
	}
	return cfg, nil
}

// containerReader reads a container's file from the copies, or from the
// server when a mount puts it there, such as /etc/letsencrypt.
func (s *Service) containerReader(serverID string, mounts []mount, trees ...*tree) readBytes {
	var sc *sftp.Client
	var scErr error
	opened := false
	return func(p string) ([]byte, error) {
		for _, t := range trees {
			if t == nil {
				continue
			}
			if text, err := t.read(p); err == nil {
				return []byte(text), nil
			}
		}
		host, _, ok := onServer(mounts, p)
		if !ok {
			return nil, errNotInTree
		}
		if !opened {
			sc, scErr = s.conns.SFTP(serverID)
			opened = true
		}
		if scErr != nil {
			return nil, scErr
		}
		text, err := readFile(sc, host)
		return []byte(text), err
	}
}

// ContainerFile returns the text of the file p in the container name, to
// show it read-only. Links are followed within the container.
func (s *Service) ContainerFile(ctx context.Context, serverID, name, p string) (string, error) {
	if err := docker.CheckName(name); err != nil {
		return "", err
	}
	bin := s.bin(ctx, serverID)
	for range 8 {
		if !path.IsAbs(p) || path.Clean(p) != p || p == "/" || strings.ContainsAny(p, "\x00\r\n") {
			return "", apperr.New(apperr.InvalidInput, "not a file path")
		}
		t := newTree()
		found, err := s.copyOut(ctx, serverID, bin, name, p, t)
		if err != nil {
			return "", err
		}
		if !found {
			return "", apperr.New(apperr.NotFound, "no such file in the container")
		}
		if text, ok := t.files[p]; ok {
			return string(text), nil
		}
		target, ok := t.links[p]
		if !ok {
			if t.big[p] {
				return "", apperr.New(apperr.FSTooLarge, "the file is too large to show")
			}
			return "", apperr.New(apperr.InvalidInput, "not a file")
		}
		p = resolve(path.Dir(p), target)
	}
	return "", apperr.New(apperr.InvalidInput, "too many links")
}

// target checks the container name and finds it running.
func (s *Service) target(ctx context.Context, serverID, name string) (string, container, error) {
	if err := docker.CheckName(name); err != nil {
		return "", container{}, err
	}
	bin := s.bin(ctx, serverID)
	c, err := s.inspect(ctx, serverID, bin, name)
	if err != nil {
		return "", container{}, err
	}
	if !c.Running {
		return "", container{}, apperr.New(apperr.CmdFailed, "the container is not running")
	}
	return bin, c, nil
}

// mapIssues says where the files nginx -t names live on the server, to
// open them there; never for nginx-proxy-manager's.
func mapIssues(t *TestResult, c container) {
	if managedImage(c.Image) {
		return
	}
	for i := range t.Issues {
		if f := t.Issues[i].File; f != "" {
			t.Issues[i].HostPath, _, _ = onServer(c.Mounts, f)
		}
	}
}

// ContainerTest runs nginx -t in the container name.
func (s *Service) ContainerTest(ctx context.Context, serverID, name string) (TestResult, error) {
	bin, c, err := s.target(ctx, serverID, name)
	if err != nil {
		return TestResult{}, err
	}
	test, _, _ := containerCommands(bin, name)
	res, err := s.docker(ctx, serverID, test)
	if err != nil {
		return TestResult{}, err
	}
	if err := execFailed(res); err != nil {
		return TestResult{}, err
	}
	t := parseTest(string(res.Stderr), res.Exit)
	mapIssues(&t, c)
	return t, nil
}

// ContainerReload tests the config in the container name and, if it
// passes, reloads nginx there. command must be ContainerConfig.Reload.
func (s *Service) ContainerReload(ctx context.Context, serverID, name, command string) (ReloadResult, error) {
	if err := docker.CheckName(name); err != nil {
		return ReloadResult{}, err
	}
	_, line, sudo := containerCommands(s.bin(ctx, serverID), name)
	if command != line {
		return ReloadResult{}, apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	r := ReloadResult{Sudo: sudo}
	_, c, err := s.target(ctx, serverID, name)
	if codeOf(err) == apperr.CmdNeedsRoot {
		r.NeedsRoot = true
		return r, nil
	}
	if err != nil {
		return ReloadResult{}, err
	}
	res, err := s.docker(ctx, serverID, line)
	if err != nil {
		return ReloadResult{}, err
	}
	if err := execFailed(res); err != nil {
		if codeOf(err) == apperr.CmdNeedsRoot {
			r.NeedsRoot = true
			return r, nil
		}
		return ReloadResult{}, err
	}
	out := string(res.Stderr)
	switch {
	case res.Exit == 0:
		r.Test, r.Reloaded = parseTest(out, 0), true
	case strings.Contains(out, "test is successful"):
		// The test passed; the signal to nginx failed.
		r.Test = parseTest(out, 0)
		mapIssues(&r.Test, c)
		return r, apperr.New(apperr.CmdFailed, "nginx did not reload")
	default:
		r.Test = parseTest(out, res.Exit)
	}
	mapIssues(&r.Test, c)
	return r, nil
}
