package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// ConfigName is the file, in the data folder, holding whether MCP is on and
// which servers an agent may read. Go reads it, unlike settings.json.
const ConfigName = "mcp.json"

// Config is what the user chose in Settings → MCP.
type Config struct {
	Enabled bool     `json:"enabled"`
	Servers []string `json:"servers"`
}

// Status is what Settings shows.
type Status struct {
	Config
	// Running is true while the socket is open.
	Running bool `json:"running"`
	// Busy means another Davish on this computer serves MCP already.
	Busy bool `json:"busy"`
	// Command is the line an agent runs, for the snippet to copy.
	Command string `json:"command"`
}

// Env is what the controller needs from the app.
type Env struct {
	ConfigDir string // the data folder, for ConfigName
	SocketDir string // this computer's config folder, for the socket and token
	// Locked returns an error while Davish is locked.
	Locked func() error
	// Servers lists every saved server with its connection state.
	Servers func() []ServerRef
	// Executable is the path of the Davish program, for Command.
	Executable string
	Log        *slog.Logger
}

// Controller keeps the switch, the allow list and the socket in step, and
// is the Gate every tool call goes through.
type Controller struct {
	env  Env
	host *Host

	mu   sync.Mutex
	cfg  Config
	busy bool
}

// NewController reads the saved choice and opens the socket when MCP is on.
// deps.Gate is set per connection: the controller itself for outside
// agents, one server for a Grant.
func NewController(env Env, deps Deps) *Controller {
	c := &Controller{env: env}
	c.host = NewHost(env.SocketDir, func(g Gate) *Server {
		d := deps
		d.Gate = g
		return NewServer(d)
	}, env.Log)
	c.cfg = loadConfig(env.ConfigDir, env.Log)
	if c.cfg.Enabled {
		c.start()
	}
	return c
}

func loadConfig(dir string, log *slog.Logger) Config {
	var cfg Config
	b, err := os.ReadFile(filepath.Join(dir, ConfigName)) //nolint:gosec // the app's own data folder
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		log.Warn("mcp: mcp.json could not be read, MCP stays off", "op", "mcp", "err", err)
		return Config{}
	}
	return cfg
}

func (c *Controller) save() error {
	b, err := json.MarshalIndent(c.cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.env.ConfigDir, 0o700); err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	return writePrivate(filepath.Join(c.env.ConfigDir, ConfigName), string(b)+"\n")
}

// start opens the socket; c.mu is held or not yet shared.
func (c *Controller) start() {
	c.busy = false
	switch err := c.host.Start(c); {
	case errors.Is(err, ErrBusy):
		c.busy = true
	case err != nil:
		c.env.Log.Warn("mcp: the socket could not be opened", "op", "mcp", "err", err)
	}
}

// Status is the saved choice and whether the socket is open.
func (c *Controller) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg := c.cfg
	cfg.Servers = slices.Clone(cfg.Servers)
	if cfg.Servers == nil {
		cfg.Servers = []string{}
	}
	return Status{Config: cfg, Running: c.host.Running(), Busy: c.busy, Command: c.env.Executable}
}

// SetEnabled turns MCP on or off: the socket opens or closes at once, and
// a fresh token is written each time it opens.
func (c *Controller) SetEnabled(on bool) (Status, error) {
	c.mu.Lock()
	c.cfg.Enabled = on
	err := c.save()
	if on {
		c.start()
	} else {
		c.host.Stop()
		c.busy = false
	}
	c.mu.Unlock()
	return c.Status(), err
}

// SetServers replaces the servers an agent may read.
func (c *Controller) SetServers(ids []string) (Status, error) {
	c.mu.Lock()
	c.cfg.Servers = slices.Compact(slices.Sorted(slices.Values(ids)))
	err := c.save()
	c.mu.Unlock()
	return c.Status(), err
}

// Close shuts outside agents out, leaving the choice as saved. Grants end
// with their own revoke.
func (c *Controller) Close() { c.host.Stop() }

// Grant lets one agent read one server, for the assistant (ADR 0049): it
// works with MCP off and does not touch the allow list, and the lock still
// stops every call. revoke ends it.
func (c *Controller) Grant(serverID string) (token string, revoke func(), err error) {
	return c.host.Grant(oneServer{c: c, id: serverID})
}

// oneServer is the Gate of a Grant: the one server, while Davish is unlocked.
type oneServer struct {
	c  *Controller
	id string
}

func (g oneServer) list() ([]ServerRef, error) {
	if err := g.c.env.Locked(); err != nil {
		return nil, errLocked
	}
	out := []ServerRef{}
	for _, s := range g.c.env.Servers() {
		if s.ID == g.id {
			out = append(out, s)
		}
	}
	return out, nil
}

func (g oneServer) Servers() ([]ServerRef, error) { return g.list() }

func (g oneServer) Use(server string) (string, error) {
	list, err := g.list()
	if err != nil {
		return "", err
	}
	return pick(list, server, "is not the server this conversation is about")
}

// allowed lists the allowed servers, or why none may be read now.
func (c *Controller) allowed() ([]ServerRef, error) {
	if err := c.env.Locked(); err != nil {
		return nil, errLocked
	}
	c.mu.Lock()
	cfg := c.cfg
	c.mu.Unlock()
	if !cfg.Enabled {
		return nil, errors.New("MCP is off in Davish")
	}
	var out []ServerRef
	for _, s := range c.env.Servers() {
		if slices.Contains(cfg.Servers, s.ID) {
			out = append(out, s)
		}
	}
	return out, nil
}

// Servers is the Gate's list.
func (c *Controller) Servers() ([]ServerRef, error) {
	list, err := c.allowed()
	if err == nil && list == nil {
		list = []ServerRef{}
	}
	return list, err
}

// Use is the Gate's check before a tool reads a server.
func (c *Controller) Use(server string) (string, error) {
	list, err := c.allowed()
	if err != nil {
		return "", err
	}
	return pick(list, server, "is not a server the user allowed in Davish (Settings → AI agents (MCP))")
}

var errLocked = errors.New("davish is locked: ask the user to unlock it")

// pick resolves server, by ID or exact name, among list and checks it is
// connected; notListed ends the error for one that is not there.
func pick(list []ServerRef, server, notListed string) (string, error) {
	if server == "" {
		return "", errors.New("say which server: call list_servers for their ids")
	}
	i := slices.IndexFunc(list, func(s ServerRef) bool { return s.ID == server })
	if i < 0 {
		i = slices.IndexFunc(list, func(s ServerRef) bool { return s.Name == server })
	}
	if i < 0 {
		return "", fmt.Errorf("%q %s", server, notListed)
	}
	if list[i].State != "connected" {
		return "", fmt.Errorf("%s is not connected: ask the user to connect to it in Davish", list[i].Name)
	}
	return list[i].ID, nil
}
