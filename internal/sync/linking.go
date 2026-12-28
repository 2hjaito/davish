package sync

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/link"
	"davish/internal/sync/records"
	"davish/internal/vault"
)

// ErrKeysNotHeld means this device does not hold the account's keys yet:
// sync must be turned on or unlocked here before linking (S3).
var ErrKeysNotHeld = errors.New("sync: this device does not hold the account's keys")

// Linking runs the first link of this computer with the signed-in account
// (internal/sync/link), with the keys this device holds. It builds a Linker
// for each call, so a sign-out or a new unlock in between is always seen.
type Linking struct {
	auth     *Auth
	keys     *Keys
	dir      string
	store    *store.Store
	settings *store.Settings
	secrets  *store.Secrets
	log      *slog.Logger
}

// LinkingConfig wires a Linking. Dir is the data folder that holds
// servers.json and settings.json.
type LinkingConfig struct {
	Auth     *Auth
	Keys     *Keys
	Dir      string
	Store    *store.Store
	Settings *store.Settings
	Secrets  *store.Secrets
	Log      *slog.Logger
}

// NewLinking returns the link flows. It does no I/O.
func NewLinking(cfg LinkingConfig) *Linking {
	log := cfg.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Linking{
		auth: cfg.Auth, keys: cfg.Keys, dir: cfg.Dir,
		store: cfg.Store, settings: cfg.Settings, secrets: cfg.Secrets, log: log,
	}
}

// LinkState is what Settings and the start of the app need to know about
// linking, read from this computer's files only: no network, no keychain.
type LinkState struct {
	// Linked: this computer finished a link with LastEmail's account.
	Linked bool `json:"linked"`
	// InProgress: a link started and did not finish; Email names its
	// account. The app asks to resume or cancel it.
	InProgress bool   `json:"inProgress"`
	Email      string `json:"email,omitempty"`
	LastEmail  string `json:"lastEmail,omitempty"`
	// Backups are the stamps of the copies taken before a link wrote,
	// newest first.
	Backups []string `json:"backups"`
}

// State reads where linking stands on this computer.
func (l *Linking) State() (LinkState, error) {
	st, err := link.ReadState(l.dir)
	if err != nil {
		return LinkState{}, err
	}
	backups, err := link.Backups(l.dir)
	if err != nil {
		return LinkState{}, err
	}
	if backups == nil {
		backups = []string{}
	}
	return LinkState{
		Linked:     st.Step == link.StepLinked,
		InProgress: st.InProgress(),
		Email:      st.Email,
		LastEmail:  st.LastEmail,
		Backups:    backups,
	}, nil
}

// Preview is what linking would do; nothing is written.
func (l *Linking) Preview(ctx context.Context) (link.Preview, error) {
	lk, done, err := l.linker()
	if err != nil {
		return link.Preview{}, err
	}
	defer done()
	return lk.Preview(ctx)
}

// Merge links this computer as the preview with fingerprint said, joining
// the pairs set true in joins (keyed by this computer's server id).
func (l *Linking) Merge(ctx context.Context, fingerprint string, joins map[string]bool, otherAccount bool) (link.Result, error) {
	lk, done, err := l.linker()
	if err != nil {
		return link.Result{}, err
	}
	defer done()
	return lk.Merge(ctx, fingerprint, joins, otherAccount)
}

// Resume goes on with a link that did not finish.
func (l *Linking) Resume(ctx context.Context) (link.Result, error) {
	lk, done, err := l.linker()
	if err != nil {
		return link.Result{}, err
	}
	defer done()
	return lk.Resume(ctx)
}

// Cancel drops a link that did not finish. What it already wrote here
// stays; the backup it took is kept for Restore.
func (l *Linking) Cancel() error {
	return link.Cancel(l.dir)
}

// PlanRestore lists what restoring the backup stamp would change on this
// computer. It only reads.
func (l *Linking) PlanRestore(ctx context.Context, stamp string) (link.RestorePlan, error) {
	return link.PlanRestore(ctx, l.dir, l.store, l.settings, l.secrets, stamp)
}

// Restore puts the backup stamp back on this computer only, if it would
// still change what the plan with fingerprint showed.
func (l *Linking) Restore(ctx context.Context, stamp, fingerprint string) (link.RestorePlan, error) {
	return link.Restore(ctx, l.dir, l.store, l.settings, l.secrets, stamp, fingerprint)
}

// linker builds a Linker for the signed-in account with this device's keys.
// done closes the codec, which wipes its key copy.
func (l *Linking) linker() (*link.Linker, func(), error) {
	user, email, device, err := l.auth.identity()
	if err != nil {
		return nil, nil, err
	}
	codec, err := l.keys.codec(user)
	if err != nil {
		return nil, nil, err
	}
	return &link.Linker{
		Dir: l.dir, Store: l.store, Settings: l.settings, Secrets: l.secrets,
		Remote: authRemote{l.auth}, Codec: codec,
		Account: user, Email: email, Device: device, Log: l.log,
	}, codec.Close, nil
}

// identity is the signed-in account and this device's id.
func (a *Auth) identity() (user, email, device string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.cfg.Beta {
		return "", "", "", ErrNotSignedIn
	}
	a.loadLocked()
	// Email is known once the account was read (Refresh); a link started
	// right after a restart names the account by id until then.
	if a.status.State != StateSignedIn || a.dev.UserID == "" || a.dev.DeviceID == "" {
		return "", "", "", ErrNotSignedIn
	}
	return a.dev.UserID, a.status.Email, a.dev.DeviceID, nil
}

// authRemote serves the account's records with a fresh access token for
// every call, so a long link outlives a token's expiry.
type authRemote struct{ a *Auth }

func (r authRemote) Pull(ctx context.Context, cursor string) (api.PullPage, error) {
	c, tok, _, err := r.a.session(ctx)
	if err != nil {
		return api.PullPage{}, err
	}
	return c.Pull(ctx, tok, cursor)
}

// ServerNow is the server's time now, from its last answer to this device.
func (r authRemote) ServerNow() (time.Time, bool) {
	r.a.mu.Lock()
	c := r.a.client
	r.a.mu.Unlock()
	if c == nil {
		return time.Time{}, false
	}
	return c.ServerNow()
}

func (r authRemote) Push(ctx context.Context, in api.Push) ([]api.PushResult, error) {
	c, tok, _, err := r.a.session(ctx)
	if err != nil {
		return nil, err
	}
	return c.Push(ctx, tok, in)
}

// SetSystems sends the kinds of system this device shows on davish.app.
func (r authRemote) SetSystems(ctx context.Context, systems []string) error {
	c, tok, _, err := r.a.session(ctx)
	if err != nil {
		return err
	}
	return c.SetSystems(ctx, tok, systems)
}

// codec opens records with the keys this device holds for user.
func (k *Keys) codec(user string) (*records.Codec, error) {
	h, ok := k.held(user)
	if !ok {
		return nil, ErrKeysNotHeld
	}
	var keys vault.Keys
	copy(keys.VK[:], h.VK)
	copy(keys.KID[:], h.KID)
	clear(h.VK)
	clear(h.KID)
	defer clear(keys.VK[:])
	defer clear(keys.KID[:])
	return records.NewCodec(keys, user, h.Epoch)
}

// LinkErrorCode is the stable code of a link error, for the frontend to say
// in the person's language. An error from the stores or the keychain here
// is "failed": the log holds its cause.
func LinkErrorCode(err error) string {
	var e *api.Error
	switch {
	case err == nil:
		return ""
	case errors.Is(err, link.ErrChanged):
		return "changed"
	case errors.Is(err, link.ErrOtherAccount):
		return "other_account"
	case errors.Is(err, link.ErrUndecided):
		return "undecided"
	case errors.Is(err, link.ErrOtherLink):
		return "other_link"
	case errors.Is(err, link.ErrBusy):
		return "busy"
	case errors.Is(err, link.ErrNothingToResume):
		return "nothing_to_resume"
	case errors.Is(err, link.ErrNoBackup):
		return "no_backup"
	case errors.Is(err, ErrKeysNotHeld):
		return "keys_not_held"
	case errors.Is(err, ErrNotSignedIn):
		return ErrCodeSignedOut
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return ErrCodeNetwork
	case api.IsAuth(err), errors.Is(err, api.ErrRateLimited), errors.Is(err, api.ErrBadResponse),
		errors.Is(err, api.ErrResponseTooLarge), errors.As(err, &e), isNetErr(err):
		return errorCode(err)
	}
	return "failed"
}

// isNetErr reports an error of reaching the API: the request never got an
// answer.
func isNetErr(err error) bool {
	var ue *url.Error
	var ne net.Error
	return errors.As(err, &ue) || errors.As(err, &ne)
}
