package app

import (
	"errors"
	goruntime "runtime"
	"time"

	"davish/internal/apperr"
	"davish/internal/conn"
	"davish/internal/platform"
	"davish/internal/rdp"
	"davish/internal/sshconfig"
	"davish/internal/store"
	"davish/internal/wsl"
)

// ServerView is a saved server as the frontend sees it: no secrets, only
// whether they are stored.
type ServerView struct {
	store.Server
	HasPassword   bool       `json:"hasPassword"`
	HasPassphrase bool       `json:"hasPassphrase"`
	State         conn.State `json:"state"`
	// GitOnly is set for a saved server that is really a Git remote
	// (github.com and the like): it has no shell, so the list must not offer
	// to connect to it. Imported before the import learned to skip them.
	GitOnly bool `json:"gitOnly"`
}

// ServerInput is what the add/edit dialog sends. Password and Passphrase are
// optional: empty keeps the stored one. They go straight to the keychain.
type ServerInput struct {
	store.Server
	Password   string `json:"password"`
	Passphrase string `json:"passphrase"`
	// CredentialID is the saved credential picked in the form (ADR 0045):
	// its password or passphrase is copied to the server unless one was
	// typed.
	CredentialID string `json:"credentialID,omitempty"`
}

// ListServers returns saved servers in display order with their state.
func (a *App) ListServers() ([]ServerView, error) {
	all, err := a.store.Servers(a.ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ServerView, 0, len(all))
	for _, s := range all {
		views = append(views, a.view(s))
	}
	return views, nil
}

// WSLDistributions lists the WSL distributions of this computer, for the
// distribution dropdown of the server form. Only Windows has them: anywhere
// else the call answers WSL_UNAVAILABLE, and the form does not offer the
// kind at all.
func (a *App) WSLDistributions() ([]string, error) {
	if !wsl.Available() {
		return nil, apperr.New(apperr.WSLUnavailable, "a WSL distribution needs Windows, and this is "+goruntime.GOOS)
	}
	return wsl.List(a.ctx)
}

// SaveServer adds or updates a server and stores any secret given with it.
// A new or changed proxy command is saved unconfirmed: the caller cannot
// vouch for it, so the user confirms it before it first runs (ADR 0031).
func (a *App) SaveServer(in ServerInput) (ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return ServerView{}, err
	}
	var prev store.Server
	if in.ID != "" {
		prev, _ = a.store.Server(a.ctx, in.ID) //nolint:errcheck // a new id has no previous endpoint
	}
	// The kind is offered on Windows only, and a record saved elsewhere could
	// never run a command.
	if in.WSL() && !wsl.Available() {
		return ServerView{}, apperr.New(apperr.WSLUnavailable, "a WSL distribution needs Windows, and this is "+goruntime.GOOS)
	}
	srv, err := a.store.Save(a.ctx, in.Server)
	if err != nil {
		return ServerView{}, err
	}
	if prev.RDP() && (prev.Host != srv.Host || prev.Port != srv.Port || !srv.RDP()) {
		rdp.Forget(prev.Host, prev.Port)
	}
	if in.Password != "" {
		if err := a.secrets.Set(srv.ID, store.SecretPassword, in.Password); err != nil {
			return ServerView{}, err
		}
	}
	if in.Passphrase != "" {
		if err := a.secrets.Set(srv.ID, store.SecretPassphrase, in.Passphrase); err != nil {
			return ServerView{}, err
		}
	}
	if in.CredentialID != "" && in.Password == "" && in.Passphrase == "" {
		if err := a.store.UseCredential(a.ctx, srv.ID, in.CredentialID); err != nil {
			return ServerView{}, err
		}
	}
	return a.view(srv), nil
}

// ServerProxyPlan returns what the proxy command of server id will run, for
// the user to confirm before it does (ADR 0031).
func (a *App) ServerProxyPlan(id string) (conn.ProxyPlan, error) {
	srv, err := a.store.Server(a.ctx, id)
	if err != nil {
		return conn.ProxyPlan{}, err
	}
	return conn.PlanProxy(srv)
}

// ConfirmServerProxy records that the user confirmed the command whose hash
// ServerProxyPlan returned.
func (a *App) ConfirmServerProxy(id, hash string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.store.ConfirmProxy(a.ctx, id, hash)
}

// DeleteServer disconnects and removes a server with its secrets.
func (a *App) DeleteServer(id string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	if srv, err := a.store.Server(a.ctx, id); err == nil && srv.RDP() {
		rdp.Forget(srv.Host, srv.Port)
	}
	a.conns.Disconnect(id)
	return a.store.Delete(a.ctx, id)
}

// LaunchRDP opens server id in the system Remote Desktop client. The saved
// password, if any, comes from the keychain and is not placed on a command
// line or in a file.
func (a *App) LaunchRDP(id string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	srv, err := a.store.Server(a.ctx, id)
	if err != nil {
		return err
	}
	if !srv.RDP() {
		return apperr.New(apperr.InvalidInput, "this server is not a Remote Desktop connection")
	}
	pw, err := a.secrets.Get(id, store.SecretPassword)
	if errors.Is(err, store.ErrNoSecret) {
		pw, err = "", nil
	}
	if err != nil {
		return err
	}
	err = rdp.Launch(rdp.Request{
		Host: srv.Host, Port: srv.Port, User: srv.User, Domain: srv.Domain, Password: pw,
	})
	if err != nil {
		a.log.Warn("rdp launch failed", "server", id, "err", err)
		return err
	}
	a.log.Info("rdp launch", "server", id, "host", srv.Host, "port", srv.Port)
	return nil
}

// ReorderServers sets the display order.
func (a *App) ReorderServers(ids []string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.store.Reorder(a.ctx, ids)
}

// Connect opens the server's connection; state changes arrive as conn:status.
func (a *App) Connect(id string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.conns.Connect(a.ctx, id)
}

// Disconnect closes the server's connection.
func (a *App) Disconnect(id string) {
	a.conns.Disconnect(id)
}

// ProbeConnections checks every connection at once and reconnects the ones
// that no longer answer; a phone calls it when its network changes.
func (a *App) ProbeConnections() {
	a.conns.Probe(5 * time.Second)
}

// AcceptHostKey trusts the host key the user approved, then connects.
func (a *App) AcceptHostKey(id, fingerprint string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	if err := a.conns.TrustHostKey(id, fingerprint); err != nil {
		return err
	}
	// The key is trusted now. A connect that then fails (an agent with no
	// keys, a refused login) shows in the server's own error dialog through
	// conn:status; returning it here put it in the host key dialog too, as
	// "Something went wrong" over a step that had worked.
	_ = a.conns.Connect(a.ctx, id) //nolint:errcheck // reported through conn:status
	return nil
}

// HostKeyChange shows the key a server presented when it no longer matched
// the pinned one, and the pinned keys a replacement would remove.
func (a *App) HostKeyChange(id string) (conn.HostKeyChange, error) {
	return a.conns.HostKeyChange(id)
}

// ReplaceHostKey removes the pinned keys the person saw (old) and trusts the
// new key, then connects. Both lists must still match what was shown.
func (a *App) ReplaceHostKey(id, fingerprint string, old []string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	if err := a.conns.ReplaceHostKey(id, fingerprint, old); err != nil {
		return err
	}
	_ = a.conns.Connect(a.ctx, id) //nolint:errcheck // reported through conn:status
	return nil
}

// view is s as the server list shows it. A keychain that cannot be read
// leaves the password and passphrase marks off instead of failing the whole
// list (store.Secrets.Saved); the log says so once per run.
func (a *App) view(s store.Server) ServerView {
	hasPw, hasPp, err := a.secrets.Saved(s.ID)
	if err != nil {
		a.keychainWarn.Do(func() {
			a.log.Warn("keychain unreadable: servers show no saved password or passphrase", "err", err)
		})
	}
	if s.WSL() && s.Distro == "" {
		// The logo of a WSL distribution comes from its name, so the lists
		// show Ubuntu for Ubuntu before it has ever been opened.
		s.Distro = platform.LogoForWSLDistro(s.WSLDistro)
	}
	return ServerView{
		Server:        s,
		HasPassword:   hasPw,
		HasPassphrase: hasPp,
		State:         a.conns.State(s.ID),
		GitOnly:       sshconfig.GitOnly(s.Host),
	}
}
