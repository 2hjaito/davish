package sync

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	stdsync "sync"
	"time"

	"davish/internal/store"
	"davish/internal/sync/engine"
	"davish/internal/sync/link"
	"davish/internal/sync/records"
)

// Syncer owns the background engine (S6): it starts it once this computer
// can sync (the beta is on, an account is signed in, this device holds its
// keys and the computer is linked) and stops it when that ends. Nothing runs
// otherwise: no HTTP client, no keychain read beyond the sign-in's, no timer
// (spec 8.6).
type Syncer struct {
	auth     *Auth
	keys     *Keys
	dir      string
	store    *store.Store
	settings *store.Settings
	secrets  *store.Secrets
	log      *slog.Logger
	emit     func(engine.Status)
	deleted  func([]engine.Deletion)

	mu  stdsync.Mutex
	ctx context.Context
	eng *engine.Engine
}

// SyncerConfig wires a Syncer. Emit receives every engine status.
type SyncerConfig struct {
	Auth     *Auth
	Keys     *Keys
	Dir      string
	Store    *store.Store
	Settings *store.Settings
	Secrets  *store.Secrets
	Log      *slog.Logger
	Emit     func(engine.Status)
	// Deleted is told what a deletion from the account removed here.
	Deleted func([]engine.Deletion)
}

// NewSyncer returns a Syncer; it does nothing until Start.
func NewSyncer(cfg SyncerConfig) *Syncer {
	log := cfg.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Syncer{auth: cfg.Auth, keys: cfg.Keys, dir: cfg.Dir, store: cfg.Store,
		settings: cfg.Settings, secrets: cfg.Secrets, log: log, emit: cfg.Emit, deleted: cfg.Deleted}
}

// Start remembers ctx for the engine's life and starts it if this computer
// can sync. Call it after the first window is drawn: it may read the
// keychain.
func (s *Syncer) Start(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	s.Restart()
	s.shareSystems() //nolint:contextcheck // it uses s.ctx, set above
}

// Restart stops a running engine and starts a new one if this computer can
// sync now: after a link, an unlock or a new sign-in.
func (s *Syncer) Restart() {
	s.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil {
		return
	}
	user, _, device, err := s.auth.identity()
	if err != nil {
		return
	}
	if _, ok := s.keys.held(user); !ok {
		return
	}
	ls, err := link.ReadState(s.dir)
	if err != nil || ls.Step != link.StepLinked || ls.LastAccount != user {
		return
	}
	s.eng = engine.New(engine.Config{
		Dir: s.dir, Store: s.store, Settings: s.settings, Remote: authRemote{s.auth},
		Codec:   func() (*records.Codec, error) { return s.keys.codec(user) },
		Account: user, Device: device, Emit: s.emit, Log: s.log,
		Secrets: s.secrets, OnDeleted: s.deleted,
	})
	s.eng.Start(s.ctx)
}

// Stop ends the engine, if one runs, and waits for its cycle to end.
func (s *Syncer) Stop() {
	s.mu.Lock()
	eng := s.eng
	s.eng = nil
	s.mu.Unlock()
	if eng != nil {
		eng.Stop()
	}
}

// Wake asks a running engine for a pull now, as when the window gets focus.
func (s *Syncer) Wake() {
	s.mu.Lock()
	eng := s.eng
	s.mu.Unlock()
	if eng != nil {
		eng.Wake()
		return
	}
	s.shareSystems()
}

// shareSystems tells davish.app the kinds of system, when the person shows
// them and no engine runs to do it in its cycle. It returns at once: a
// connection or the window must not wait for the network. What fails is sent
// at the next connection, focus or start.
func (s *Syncer) shareSystems() {
	s.mu.Lock()
	ctx, eng := s.ctx, s.eng
	s.mu.Unlock()
	if ctx == nil || eng != nil {
		return
	}
	go func() {
		user, _, device, err := s.auth.identity()
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(ctx, shareTimeout)
		defer cancel()
		if err := engine.ShareSystems(ctx, s.dir, s.store, authRemote{s.auth}, user, device); err != nil {
			s.log.Warn("sync: could not send the kinds of system", "err", err)
		}
	}()
}

// Status is the running engine's status, or stopped.
func (s *Syncer) Status() engine.Status {
	s.mu.Lock()
	eng := s.eng
	s.mu.Unlock()
	if eng == nil {
		return engine.Status{State: engine.StateStopped}
	}
	return eng.Status()
}

// History lists the copies that lost a conflict on this computer.
func (s *Syncer) History() ([]engine.HistoryItem, error) {
	return engine.History(s.dir)
}

// Restore puts a kept copy back on this computer; a running engine pushes
// it as a new edit.
func (s *Syncer) Restore(ctx context.Context, id, lostAt string) error {
	return engine.Restore(ctx, s.dir, s.store, s.settings, id, lostAt)
}

// shareTimeout bounds one request of shareSystems.
const shareTimeout = 20 * time.Second

// ErrNotRunning means sync is not running on this computer now.
var ErrNotRunning = errors.New("sync: not running")

// Held is what deletions wait for the person.
func (s *Syncer) Held() (engine.Held, error) {
	return engine.HeldNow(s.dir)
}

// Decide settles the held deletions: deleteThem, or keep them.
func (s *Syncer) Decide(ctx context.Context, deleteThem bool, fingerprint string) error {
	s.mu.Lock()
	eng := s.eng
	s.mu.Unlock()
	if eng == nil {
		return ErrNotRunning
	}
	return eng.Decide(ctx, deleteThem, fingerprint)
}

// Undo puts back what a deletion from the account removed here.
func (s *Syncer) Undo(ctx context.Context, ids []string) error {
	return engine.Undo(ctx, s.dir, s.store, s.settings, ids)
}

// Outbox is what the next push would send and the last batch sent. It reads
// and seals in memory; it sends nothing and writes nothing.
func (s *Syncer) Outbox(ctx context.Context) (engine.Outbox, error) {
	s.mu.Lock()
	eng := s.eng
	s.mu.Unlock()
	if eng == nil {
		return engine.Outbox{}, ErrNotRunning
	}
	return eng.Outbox(ctx)
}

// NewDevices returns the computers that signed in since this one last
// looked (Auth.NewDevices), remembered in the data folder.
func (s *Syncer) NewDevices(ctx context.Context) ([]Device, error) {
	return s.auth.NewDevices(ctx, s.dir)
}

// Used remembers that this computer connected to a server, for the device
// list of the account. It does nothing when signed out, or when not linked
// and the kinds of system are not shown on davish.app.
func (s *Syncer) Used(server, distro string) {
	user, _, device, err := s.auth.identity()
	if err != nil {
		return
	}
	if err := engine.NoteUse(s.dir, user, device, server, distro, time.Now()); err != nil {
		s.log.Warn("sync: could not note the connection", "server", server, "err", err)
		return
	}
	s.shareSystems()
}

// ShowsSystems tells whether this computer shows on davish.app which kinds
// of system it connected to.
func (s *Syncer) ShowsSystems() bool {
	user, _, device, err := s.auth.identity()
	return err == nil && engine.ShowsSystems(s.dir, user, device)
}

// ShowSystems turns that on or off, and tells davish.app at once.
func (s *Syncer) ShowSystems(ctx context.Context, show bool) error {
	user, _, device, err := s.auth.identity()
	if err != nil {
		return err
	}
	return engine.ShowSystems(ctx, s.dir, s.store, authRemote{s.auth}, user, device, show)
}

// Devices is Auth.Devices with the servers each device connected to last. A
// server this computer does not have is left out, and so are the lists of
// devices signed out of the account.
func (s *Syncer) Devices(ctx context.Context) ([]Device, error) {
	list, err := s.auth.Devices(ctx)
	if err != nil {
		return nil, err
	}
	user, _, _, err := s.auth.identity()
	if err != nil {
		return list, nil //nolint:nilerr // signed out meanwhile: the list alone
	}
	uses, err := engine.Activity(s.dir, user)
	if err != nil {
		s.log.Warn("sync: could not read the device activity", "err", err)
		return list, nil
	}
	servers, err := s.store.Servers(ctx)
	if err != nil {
		s.log.Warn("sync: could not read the servers for the device list", "err", err)
		return list, nil
	}
	byID := map[string]store.Server{}
	for _, srv := range servers {
		byID[srv.ID] = srv
	}
	for i, d := range list {
		if d.Revoked {
			continue
		}
		for _, u := range uses[d.ID] {
			if srv, ok := byID[u.ID]; ok {
				list[i].Servers = append(list[i].Servers, DeviceServer{ID: u.ID, Name: srv.Name,
					Distro: cmp.Or(u.Distro, srv.Distro), At: u.At})
			}
		}
	}
	return list, nil
}
