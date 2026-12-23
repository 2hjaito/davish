package app

import (
	"context"
	"os"

	"davish/internal/audit"
	"davish/internal/cron"
	"davish/internal/disk"
	"davish/internal/docker"
	"davish/internal/mcp"
	"davish/internal/nginx"
	"davish/internal/ports"
	"davish/internal/store"
	"davish/internal/svc"
)

// newMCP wires the read-only MCP tools (ADR 0048). The services here are
// their own instances, given a runner that labels every command "mcp" for
// the command log and no sudo, so an agent reads only what the user's own
// login may.
func (a *App) newMCP(dir string, runner *audit.Runner) *mcp.Controller {
	sockDir, err := store.LocalDir()
	if err != nil {
		sockDir = dir
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "Davish"
	}
	lab := mcp.Labeled{R: runner}
	d := docker.New(lab)
	d.UseConns(a.conns)
	return mcp.NewController(mcp.Env{
		ConfigDir: dir, SocketDir: sockDir,
		Locked:     a.lock.Check,
		Servers:    a.mcpServers,
		Executable: exe,
		Log:        a.log,
	}, mcp.Deps{
		Run: lab, Docker: d, Services: svc.New(lab), Disk: disk.New(lab, a.files),
		Ports: ports.NewLister(lab), Cron: cron.New(lab, a.conns), Nginx: nginx.New(lab, a.conns, emitter{a}),
		AppVersion: a.version,
	})
}

// mcpServers lists every saved server with its connection state.
func (a *App) mcpServers() []mcp.ServerRef {
	all, err := a.store.Servers(context.Background())
	if err != nil {
		return nil
	}
	out := make([]mcp.ServerRef, 0, len(all))
	for _, s := range all {
		out = append(out, mcp.ServerRef{ID: s.ID, Name: s.Name, Host: s.Host, Tag: s.Tag, State: string(a.conns.State(s.ID))})
	}
	return out
}

// MCPStatus is Settings → MCP: on or off, the servers allowed, and the
// command an agent runs.
func (a *App) MCPStatus() mcp.Status {
	return a.mcp.Status()
}

// MCPSetEnabled turns the MCP socket on or off.
func (a *App) MCPSetEnabled(on bool) (mcp.Status, error) {
	if err := a.lock.Check(); err != nil {
		return mcp.Status{}, err
	}
	return a.mcp.SetEnabled(on)
}

// MCPSetServers replaces the servers an agent may read.
func (a *App) MCPSetServers(ids []string) (mcp.Status, error) {
	if err := a.lock.Check(); err != nil {
		return mcp.Status{}, err
	}
	return a.mcp.SetServers(ids)
}
