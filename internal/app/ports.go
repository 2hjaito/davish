package app

import "davish/internal/ports"

// PortsList returns the server's listening TCP ports.
func (a *App) PortsList(serverID string) (ports.List, error) {
	if err := a.lock.Check(); err != nil {
		return ports.List{}, err
	}
	return a.ports.List(a.ctx, serverID)
}

// PortsListAsRoot reads the same list as root, for the names of processes the
// user does not own and a firewall that will not answer without it.
func (a *App) PortsListAsRoot(serverID string) (ports.List, error) {
	if err := a.lock.Check(); err != nil {
		return ports.List{}, err
	}
	return a.ports.ListAsRoot(a.ctx, serverID)
}

// PortsProbe fetches http://host:port/ from the server itself.
func (a *App) PortsProbe(serverID, host string, port int, hostHeader string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.ports.Probe(a.ctx, serverID, host, port, hostHeader)
}

// TunnelStart forwards a server port to 127.0.0.1 on this machine.
func (a *App) TunnelStart(serverID, host string, port int, hostHeader string) (ports.Tunnel, error) {
	if err := a.lock.Check(); err != nil {
		return ports.Tunnel{}, err
	}
	return a.tunnels.Start(serverID, host, port, hostHeader)
}

// TunnelStop closes a tunnel.
func (a *App) TunnelStop(id string) {
	a.tunnels.Stop(id)
}

// TunnelList returns the running tunnels.
func (a *App) TunnelList() []ports.Tunnel {
	return a.tunnels.List()
}

// BrowserOpen starts (or reuses) the in-app browser's proxy for a server
// port; see .claude/docs/adr/0008-in-app-browser.md.
func (a *App) BrowserOpen(serverID string, port int) (ports.Site, error) {
	if err := a.lock.Check(); err != nil {
		return ports.Site{}, err
	}
	return a.browser.Open(serverID, port)
}

// BrowserSites lists the proxies, to map their local ports back to the VPS.
func (a *App) BrowserSites() []ports.Site {
	return a.browser.Sites()
}
