package app

import (
	"davish/internal/conn"
	"davish/internal/store"
)

// ServerView is a saved server as the frontend sees it: no secrets, only
// whether they are stored.
type ServerView struct {
	store.Server
	HasPassword   bool       `json:"hasPassword"`
	HasPassphrase bool       `json:"hasPassphrase"`
	State         conn.State `json:"state"`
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

// SaveServer adds or updates a server and stores any secret given with it.
// A new or changed proxy command is saved unconfirmed: the caller cannot
// vouch for it, so the user confirms it before it first runs (ADR 0031).
func (a *App) SaveServer(in ServerInput) (ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return ServerView{}, err
	}
	srv, err := a.store.Save(a.ctx, in.Server)
	if err != nil {
		return ServerView{}, err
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
	a.conns.Disconnect(id)
	return a.store.Delete(a.ctx, id)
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
	return ServerView{Server: s, HasPassword: hasPw, HasPassphrase: hasPp, State: a.conns.State(s.ID)}
}
