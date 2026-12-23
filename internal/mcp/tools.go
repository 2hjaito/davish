package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/cron"
	"davish/internal/disk"
	"davish/internal/docker"
	"davish/internal/nginx"
	"davish/internal/ports"
	"davish/internal/shellx"
	"davish/internal/svc"
)

// App is the label every command run for an agent carries in the command
// log.
const App = "mcp"

// Line limits for logs, and the default.
const (
	maxLines     = 200
	defaultLines = 50
	maxProcs     = 50
	defaultProcs = 15
)

// ServerRef is a server the agent may read.
type ServerRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Host  string `json:"host"`
	Tag   string `json:"tag,omitempty"`
	State string `json:"state"`
}

// Gate is the app's say on every call: the lock, the feature switch, the
// servers allowed, and whether a server is connected.
type Gate interface {
	// Servers lists the allowed servers, or an error when none may be read
	// now (locked, turned off).
	Servers() ([]ServerRef, error)
	// Use resolves an allowed server by ID or exact name and checks it can
	// be read now, returning its ID.
	Use(server string) (string, error)
}

// LineRunner runs one read-only command line on a server.
type LineRunner interface {
	RunLine(ctx context.Context, serverID, app, line string) (audit.Result, error)
}

// The read-only parts of the services the tools use.
type (
	// Containers lists containers and reads their logs.
	Containers interface {
		List(ctx context.Context, serverID string) ([]docker.Container, error)
		Logs(ctx context.Context, serverID, name string) (docker.Logs, error)
	}
	// Units reads systemd units and their journal.
	Units interface {
		List(ctx context.Context, serverID string) ([]svc.Unit, error)
		Status(ctx context.Context, serverID, unit string) (svc.Status, error)
		Journal(ctx context.Context, serverID, unit string) (svc.Journal, error)
	}
	// Mounts lists mounted filesystems.
	Mounts interface {
		Mounts(ctx context.Context, serverID string) ([]disk.Mount, error)
	}
	// Listening lists listening ports.
	Listening interface {
		List(ctx context.Context, serverID string) (ports.List, error)
	}
	// Crontabs reads crontabs.
	Crontabs interface {
		List(ctx context.Context, serverID string) (cron.Table, error)
	}
	// Sites lists nginx sites.
	Sites interface {
		List(ctx context.Context, serverID string) ([]nginx.Site, error)
	}
)

// Deps are what the tools read with. Every command they send goes through
// a runner labelled App (see Label), so it shows in the command log.
type Deps struct {
	Gate       Gate
	Run        LineRunner
	Docker     Containers
	Services   Units
	Disk       Mounts
	Ports      Listening
	Cron       Crontabs
	Nginx      Sites
	AppVersion string
}

// Instructions tell the agent how to use the tools.
const Instructions = "Davish shows the user's Linux servers, read-only. Call list_servers first; " +
	"pass a server's id or exact name as `server`. Only servers the user allowed in Davish appear, " +
	"and only while they are connected in Davish. Nothing here changes a server: to act, tell the " +
	"user what to do in Davish."

// NewServer is the MCP server with Davish's read-only tools.
func NewServer(d Deps) *Server {
	return &Server{Name: "davish", Version: d.AppVersion, Instructions: Instructions, Tools: d.tools()}
}

func schema(props map[string]any, required ...string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var (
	serverProp = map[string]any{"type": "string", "description": "The server's id or exact name, from list_servers."}
	linesProp  = map[string]any{"type": "integer", "minimum": 1, "maximum": maxLines, "description": "How many of the last lines (default 50, at most 200)."}
)

type args struct {
	Server string `json:"server"`
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Lines  int    `json:"lines"`
	Sort   string `json:"sort"`
	Limit  int    `json:"limit"`
}

// on decodes the arguments, resolves the server and runs f with its ID.
func (d Deps) on(f func(ctx context.Context, id string, a args) (any, error)) func(context.Context, json.RawMessage) (string, error) {
	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a args
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", errors.New("the arguments are not valid JSON")
		}
		id, err := d.Gate.Use(a.Server)
		if err != nil {
			return "", err
		}
		v, err := f(ctx, id, a)
		if err != nil {
			return "", explain(err)
		}
		if s, ok := v.(string); ok {
			return s, nil
		}
		b, err := json.Marshal(v)
		return string(b), err
	}
}

// explain turns a service error into text for the agent, without the
// command output it may carry.
func explain(err error) error {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return fmt.Errorf("%s: %s", ae.Code, ae.Message)
	}
	return errors.New("the server could not be read")
}

func lines(n int) int {
	if n <= 0 {
		return defaultLines
	}
	return min(n, maxLines)
}

func last[T any](s []T, n int) []T {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

// overviewLine reads load, memory, uptime and disks from /proc and df.
const overviewLine = `uname -sr; echo "cpus: $(nproc 2>/dev/null)"; echo "load: $(cat /proc/loadavg)"; ` +
	`echo "uptime_seconds: $(cut -d' ' -f1 /proc/uptime)"; ` +
	`grep -E '^(MemTotal|MemAvailable|SwapTotal|SwapFree):' /proc/meminfo; ` +
	`df -hP -x tmpfs -x devtmpfs -x overlay -x squashfs 2>/dev/null`

// procsLine lists the busiest processes; the sort key and count come from
// fixed choices, and each line is cut so a long command line stays short.
func procsLine(sort string, n int) string {
	key := "-pcpu"
	if sort == "mem" {
		key = "-rss"
	}
	return shellx.Cmd("ps", "-eo", "pid,user,pcpu,pmem,rss,etime,args", "--sort="+key).String() +
		" | head -n " + strconv.Itoa(n+1) + " | cut -c1-260"
}

func (d Deps) run(ctx context.Context, id, line string) (string, error) {
	res, err := d.Run.RunLine(ctx, id, App, line)
	if err != nil {
		return "", err
	}
	if res.Exit != 0 && len(res.Stdout) == 0 {
		return "", apperr.New(apperr.Internal, "the command failed (this tool reads Linux only)")
	}
	return string(res.Stdout), nil
}

func (d Deps) tools() []Tool {
	return []Tool{
		{
			Name:        "list_servers",
			Description: "The servers the user allowed in Davish, with their state (only connected ones can be read).",
			Schema:      schema(nil),
			Call: func(context.Context, json.RawMessage) (string, error) {
				list, err := d.Gate.Servers()
				if err != nil {
					return "", err
				}
				b, err := json.Marshal(list)
				return string(b), err
			},
		},
		{
			Name:        "server_overview",
			Description: "Kernel, CPU count, load average, uptime, memory and swap, and disk use of each filesystem.",
			Schema:      schema(map[string]any{"server": serverProp}, "server"),
			Call: d.on(func(ctx context.Context, id string, _ args) (any, error) {
				return d.run(ctx, id, overviewLine)
			}),
		},
		{
			Name:        "top_processes",
			Description: "The busiest processes by CPU or memory: pid, user, %CPU, %MEM, RSS, elapsed time and command line (cut to 200 characters; it may contain secrets passed as arguments).",
			Schema: schema(map[string]any{
				"server": serverProp,
				"sort":   map[string]any{"type": "string", "enum": []string{"cpu", "mem"}, "description": "cpu (default) or mem."},
				"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": maxProcs, "description": "How many (default 15, at most 50)."},
			}, "server"),
			Call: d.on(func(ctx context.Context, id string, a args) (any, error) {
				n := a.Limit
				if n <= 0 {
					n = defaultProcs
				}
				return d.run(ctx, id, procsLine(a.Sort, min(n, maxProcs)))
			}),
		},
		{
			Name:        "disk_usage",
			Description: "Mounted filesystems with size, used and free space.",
			Schema:      schema(map[string]any{"server": serverProp}, "server"),
			Call: d.on(func(ctx context.Context, id string, _ args) (any, error) {
				return d.Disk.Mounts(ctx, id)
			}),
		},
		{
			Name:        "containers",
			Description: "Docker or Podman containers, running and stopped, with image, state, status and ports. Environment variables are never read.",
			Schema:      schema(map[string]any{"server": serverProp}, "server"),
			Call: d.on(func(ctx context.Context, id string, _ args) (any, error) {
				return d.Docker.List(ctx, id)
			}),
		},
		{
			Name:        "container_logs",
			Description: "The last lines a container logged (stdout and stderr, with timestamps).",
			Schema: schema(map[string]any{
				"server": serverProp,
				"name":   map[string]any{"type": "string", "description": "The container's name or ID, from containers."},
				"lines":  linesProp,
			}, "server", "name"),
			Call: d.on(func(ctx context.Context, id string, a args) (any, error) {
				l, err := d.Docker.Logs(ctx, id, a.Name)
				if err != nil {
					return nil, err
				}
				var b strings.Builder
				for _, x := range last(l.Lines, lines(a.Lines)) {
					b.WriteString(x.Time + " " + x.Text + "\n")
				}
				return b.String(), nil
			}),
		},
		{
			Name:        "service_status",
			Description: "systemd services: without `unit`, every loaded service with its state; with `unit`, that service's detailed status.",
			Schema: schema(map[string]any{
				"server": serverProp,
				"unit":   map[string]any{"type": "string", "description": "A unit name such as nginx.service (optional)."},
			}, "server"),
			Call: d.on(func(ctx context.Context, id string, a args) (any, error) {
				if a.Unit == "" {
					return d.Services.List(ctx, id)
				}
				return d.Services.Status(ctx, id, a.Unit)
			}),
		},
		{
			Name:        "journal",
			Description: "The last lines a systemd unit logged in the journal. Logs may contain secrets.",
			Schema: schema(map[string]any{
				"server": serverProp,
				"unit":   map[string]any{"type": "string", "description": "A unit name such as nginx.service."},
				"lines":  linesProp,
			}, "server", "unit"),
			Call: d.on(func(ctx context.Context, id string, a args) (any, error) {
				j, err := d.Services.Journal(ctx, id, a.Unit)
				if err != nil {
					return nil, err
				}
				if j.Restricted && len(j.Lines) == 0 {
					return "This user may not read the system journal (not in the adm or systemd-journal group).", nil
				}
				return strings.Join(last(j.Lines, lines(a.Lines)), "\n"), nil
			}),
		},
		{
			Name:        "nginx_sites",
			Description: "nginx sites: server names, listen ports, root or proxy target, and whether each is enabled.",
			Schema:      schema(map[string]any{"server": serverProp}, "server"),
			Call: d.on(func(ctx context.Context, id string, _ args) (any, error) {
				return d.Nginx.List(ctx, id)
			}),
		},
		{
			Name:        "listening_ports",
			Description: "TCP and UDP ports the server listens on, with the address and the program.",
			Schema:      schema(map[string]any{"server": serverProp}, "server"),
			Call: d.on(func(ctx context.Context, id string, _ args) (any, error) {
				return d.Ports.List(ctx, id)
			}),
		},
		{
			Name:        "cron_jobs",
			Description: "Scheduled jobs: the user's crontab and the system ones, with their schedules.",
			Schema:      schema(map[string]any{"server": serverProp}, "server"),
			Call: d.on(func(ctx context.Context, id string, _ args) (any, error) {
				return d.Cron.List(ctx, id)
			}),
		},
	}
}

// Labeled runs every command as App, so the command log says an agent
// asked for it. It is the runner the services built for MCP are given.
type Labeled struct{ R *audit.Runner }

// Run runs cmd as App.
func (l Labeled) Run(ctx context.Context, serverID, _ string, cmd shellx.Command) (audit.Result, error) {
	return l.R.Run(ctx, serverID, App, cmd)
}

// RunLine runs line as App.
func (l Labeled) RunLine(ctx context.Context, serverID, _, line string) (audit.Result, error) {
	return l.R.RunLine(ctx, serverID, App, line)
}

// RunInput runs line with stdin as App.
func (l Labeled) RunInput(ctx context.Context, serverID, _, line string, stdin []byte) (audit.Result, error) {
	return l.R.RunInput(ctx, serverID, App, line, stdin)
}
