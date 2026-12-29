package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	stdsync "sync"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
)

// Keyring is the OS keychain as sync uses it (store.OSKeyring satisfies it).
type Keyring interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

// Keychain entries. Server ids are 16 hex characters, so "sync:" never
// collides with a server's secrets in the same service.
const (
	keyService = "davish"
	keyDevice  = "sync:refresh"
	// keyVault is the cached vault key and id key of this device (keys.go).
	keyVault = "sync:vk"
	// keySecret is this device's copy of the Secret Key (spec 5.1).
	keySecret = "sync:secret"
	// keyPin is the pinned (epoch, fingerprint) of the vault key (spec 5.7).
	// It is not a secret, but it lives with the keys so it goes with them.
	keyPin = "sync:pin"
)

// The states Status reports, as the frontend reads them (event sync:status).
const (
	StateOff       = "off"        // sync is not available in this build or run
	StateSignedOut = "signed-out" // available, no account linked here
	StateSigningIn = "signing-in" // waiting for the person to confirm in the browser
	StateSignedIn  = "signed-in"
)

// Codes Status.Error may carry; the frontend translates them.
const (
	ErrCodeDenied     = "denied"     // the person refused on the website
	ErrCodeExpired    = "expired"    // the code ran out before anyone confirmed
	ErrCodeSignedOut  = "signed_out" // the server ended this device's session
	ErrCodeNetwork    = "network"    // the API could not be reached
	ErrCodeBadServer  = "bad_server" // the API answered something unexpected
	ErrCodeRateLimit  = "rate_limited"
	ErrCodeNoKeychain = "no_keychain" // signed in, but nothing could be saved
)

// Status is what Settings → Account shows.
type Status struct {
	State string `json:"state"`
	// UserCode and VerifyURL are set while signing in: the code to compare
	// and the page to confirm it on.
	UserCode  string `json:"userCode,omitempty"`
	VerifyURL string `json:"verifyUrl,omitempty"`
	Email     string `json:"email,omitempty"`
	Name      string `json:"name,omitempty"`
	// Avatar is the account's picture address ("" for none); AvatarImage
	// downloads it.
	Avatar string `json:"avatar,omitempty"`
	// AvatarUpload says whether the account takes an uploaded picture.
	AvatarUpload bool `json:"avatarUpload,omitempty"`
	Devices      int  `json:"devices,omitempty"`
	// Error is the stable code of the last failure, or "".
	Error string `json:"error,omitempty"`
	// NoKeychain means the sign-in lives only until the app quits.
	NoKeychain bool `json:"noKeychain,omitempty"`
}

// AuthConfig wires an Auth. Only Beta and BaseURL decide whether it ever does
// anything; with Beta false it never reads the keychain or the network.
type AuthConfig struct {
	Beta    bool
	BaseURL string
	Keyring Keyring
	Device  api.DeviceInfo
	// Emit receives every change of Status.
	Emit func(Status)
	Log  *slog.Logger
	// HTTP options for the API client (tests pass their own).
	HTTP api.Options
	// wait sleeps between polls; tests make it instant.
	wait func(context.Context, time.Duration) error
	now  func() time.Time
}

// stored is the keychain entry of a signed-in device. It holds the refresh
// token, which is a secret: it never goes to the frontend or a log.
type stored struct {
	Refresh  string `json:"refresh"`
	DeviceID string `json:"device_id"`
	UserID   string `json:"user_id"`
}

// Auth signs this device in and out of a davish.app account (spec 4.3, 4.4).
// The access token lives only in memory; the refresh token in the keychain.
type Auth struct {
	cfg AuthConfig

	// net serialises what talks to the API (sign-in start, refresh, sign-out)
	// so two refreshes never race with one refresh token. It is never held
	// by Status, which must answer at once even when the network hangs.
	net stdsync.Mutex

	mu     stdsync.Mutex // guards everything below; never held across the network
	client *api.Client
	loaded bool // the keychain was read once
	status Status
	dev    stored
	access string
	expiry time.Time
	cancel context.CancelFunc // of a running sign-in
	wg     stdsync.WaitGroup
}

// NewAuth returns an Auth. It does no I/O: the keychain is read the first
// time Status is asked for with sync available.
func NewAuth(cfg AuthConfig) *Auth {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Emit == nil {
		cfg.Emit = func(Status) {}
	}
	if cfg.wait == nil {
		cfg.wait = sleep
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	a := &Auth{cfg: cfg, status: Status{State: StateOff}}
	if cfg.Beta {
		a.status.State = StateSignedOut
	}
	return a
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Status reports the state, reading the keychain the first time.
func (a *Auth) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.State == StateOff {
		return a.status
	}
	a.loadLocked()
	return a.status
}

// loadLocked reads the stored device once. A missing or unreadable entry
// leaves the state signed out; an unreadable one is logged without content.
func (a *Auth) loadLocked() {
	if a.loaded {
		return
	}
	a.loaded = true
	raw, err := a.cfg.Keyring.Get(keyService, keyDevice)
	if err != nil {
		return
	}
	var d stored
	if json.Unmarshal([]byte(raw), &d) != nil || d.Refresh == "" || !api.ValidID(d.DeviceID) {
		a.cfg.Log.Warn("sync: ignoring an unreadable keychain entry")
		return
	}
	a.dev = d
	a.status = Status{State: StateSignedIn}
}

func (a *Auth) clientLocked() (*api.Client, error) {
	if a.client == nil {
		c, err := api.New(a.cfg.BaseURL, a.cfg.HTTP)
		if err != nil {
			return nil, err
		}
		a.client = c
	}
	return a.client, nil
}

func (a *Auth) setLocked(s Status) {
	a.status = s
	a.cfg.Emit(s)
}

// ErrUnavailable means sync is off in this run.
var ErrUnavailable = errors.New("sync is not available")

// SignIn starts the device flow and returns at once with the code to show;
// polling goes on in the background until the person confirms, refuses, the
// code expires or CancelSignIn is called.
func (a *Auth) SignIn(ctx context.Context) (Status, error) {
	a.net.Lock()
	defer a.net.Unlock()
	a.mu.Lock()
	if a.status.State == StateOff {
		a.mu.Unlock()
		return Status{State: StateOff}, ErrUnavailable
	}
	a.loadLocked()
	if a.status.State == StateSigningIn || a.status.State == StateSignedIn {
		s := a.status
		a.mu.Unlock()
		return s, nil
	}
	c, err := a.clientLocked()
	a.mu.Unlock()
	if err != nil {
		return a.Status(), err
	}

	code, err := c.DeviceCode(ctx, a.cfg.Device)
	verify := code.VerificationURIComplete
	if verify == "" {
		verify = code.VerificationURI
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case err != nil:
		a.setLocked(Status{State: StateSignedOut, Error: errorCode(err)})
		return a.status, nil
	case !sameSite(a.cfg.BaseURL, verify):
		a.cfg.Log.Warn("sync: the API sent a sign-in page on another site")
		a.setLocked(Status{State: StateSignedOut, Error: ErrCodeBadServer})
		return a.status, nil
	}
	// The poll outlives this call (the binding returns at once with the code),
	// so it keeps ctx's values but not its cancellation; CancelSignIn, Close
	// or the code's own lifetime end it.
	pollCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(code.ExpiresIn)*time.Second)
	a.cancel = cancel
	a.setLocked(Status{State: StateSigningIn, UserCode: code.UserCode, VerifyURL: verify})
	a.wg.Add(1)
	go a.poll(pollCtx, c, code)
	return a.status, nil
}

// poll asks for the tokens every interval (spec 4.3, step 3).
func (a *Auth) poll(ctx context.Context, c *api.Client, code api.DeviceCode) {
	defer a.wg.Done()
	interval := time.Duration(code.Interval) * time.Second
	for {
		if err := a.cfg.wait(ctx, interval); err != nil {
			a.finishSignIn(Status{State: StateSignedOut, Error: timeoutOrCancel(ctx)})
			return
		}
		tok, err := c.DeviceToken(ctx, code.DeviceCode)
		switch {
		case err == nil:
			a.signedIn(ctx, c, tok)
			return
		case errors.Is(err, api.ErrAuthorizationPending):
		case errors.Is(err, api.ErrSlowDown):
			interval += 5 * time.Second
		case errors.Is(err, api.ErrRateLimited):
			interval *= 2
		case ctx.Err() != nil:
			a.finishSignIn(Status{State: StateSignedOut, Error: timeoutOrCancel(ctx)})
			return
		default:
			a.finishSignIn(Status{State: StateSignedOut, Error: errorCode(err)})
			return
		}
	}
}

// timeoutOrCancel tells an expired code from the person pressing Cancel,
// which is not an error to show.
func timeoutOrCancel(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrCodeExpired
	}
	return ""
}

func (a *Auth) finishSignIn(s Status) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.State != StateSigningIn {
		return // cancelled or signed out meanwhile
	}
	a.cancel = nil
	a.setLocked(s)
}

func (a *Auth) signedIn(ctx context.Context, c *api.Client, tok api.Tokens) {
	d := stored{Refresh: tok.RefreshToken, DeviceID: tok.DeviceID, UserID: tok.User.ID}
	acc, accErr := c.Account(ctx, tok.AccessToken)
	devices, _ := c.Devices(ctx, tok.AccessToken)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.State != StateSigningIn {
		// Cancelled while the last poll was in flight: do not keep a session
		// the person stopped. The server-side device stays until revoked.
		return
	}
	a.cancel = nil
	a.dev, a.access, a.expiry = d, tok.AccessToken, a.expiryFor(tok)
	s := Status{State: StateSignedIn, Email: tok.User.Email, Devices: len(devices)}
	if accErr == nil {
		s.Email, s.Name = acc.Email, acc.Name
		s.Avatar, s.AvatarUpload = acc.AvatarURL, acc.AvatarUpload
	}
	if err := a.saveLocked(); err != nil {
		s.NoKeychain = true
		s.Error = ErrCodeNoKeychain
	}
	a.setLocked(s)
}

func (a *Auth) expiryFor(tok api.Tokens) time.Time {
	// Renew a minute early so a request never carries a token that dies on
	// the way.
	return a.cfg.now().Add(time.Duration(tok.ExpiresIn)*time.Second - time.Minute)
}

func (a *Auth) saveLocked() error {
	b, err := json.Marshal(a.dev)
	if err != nil {
		return err
	}
	if err := a.cfg.Keyring.Set(keyService, keyDevice, string(b)); err != nil {
		a.cfg.Log.Warn("sync: the keychain refused the sign-in; it lasts until the app quits")
		return err
	}
	return nil
}

// CancelSignIn stops waiting for the browser.
func (a *Auth) CancelSignIn() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.State != StateSigningIn {
		return
	}
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.setLocked(Status{State: StateSignedOut})
}

// Token returns a valid access token, refreshing it when needed. A refresh
// the server refuses as a session problem signs this device out and the
// person is told (spec 4.4).
func (a *Auth) Token(ctx context.Context) (string, error) {
	a.net.Lock()
	defer a.net.Unlock()
	return a.tokenNet(ctx)
}

// tokenNet is Token for a caller that holds a.net.
func (a *Auth) tokenNet(ctx context.Context) (string, error) {
	a.mu.Lock()
	if a.status.State == StateOff {
		a.mu.Unlock()
		return "", ErrUnavailable
	}
	a.loadLocked()
	if a.status.State != StateSignedIn {
		a.mu.Unlock()
		return "", ErrNotSignedIn
	}
	if a.access != "" && a.cfg.now().Before(a.expiry) {
		tok := a.access
		a.mu.Unlock()
		return tok, nil
	}
	c, err := a.clientLocked()
	refresh := a.dev.Refresh
	a.mu.Unlock()
	if err != nil {
		return "", err
	}

	tok, err := c.Refresh(ctx, refresh)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dev.Refresh != refresh {
		return "", ErrNotSignedIn // signed out while the refresh was in flight
	}
	if err != nil {
		if api.IsAuth(err) {
			if ferr := a.forgetLocked(); ferr != nil {
				a.cfg.Log.Warn("sync: could not clear the keychain", "err", ferr)
			}
			a.setLocked(Status{State: StateSignedOut, Error: ErrCodeSignedOut})
		}
		return "", err
	}
	// The old refresh token is dead now: keep the new one before anything
	// else can fail, or the next start would present a spent token.
	a.dev.Refresh = tok.RefreshToken
	a.access, a.expiry = tok.AccessToken, a.expiryFor(tok)
	if err := a.saveLocked(); err != nil && !a.status.NoKeychain {
		a.status.NoKeychain = true
		a.cfg.Emit(a.status)
	}
	return a.access, nil
}

// session is what the keys code needs to call the API: the client, a valid
// access token and the account id.
func (a *Auth) session(ctx context.Context) (*api.Client, string, string, error) {
	tok, err := a.Token(ctx)
	if err != nil {
		return nil, "", "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.clientLocked()
	if err != nil {
		return nil, "", "", err
	}
	return c, tok, a.dev.UserID, nil
}

// ErrNotSignedIn means there is no account on this device.
var ErrNotSignedIn = errors.New("sync: not signed in")

// Refresh reads the account again for Settings, refreshing the token if
// needed. It leaves the status as it is when offline.
func (a *Auth) Refresh(ctx context.Context) Status {
	a.net.Lock()
	defer a.net.Unlock()
	tok, err := a.tokenNet(ctx)
	if err != nil {
		return a.Status()
	}
	a.mu.Lock()
	c, err := a.clientLocked()
	a.mu.Unlock()
	if err != nil {
		return a.Status()
	}
	acc, err := c.Account(ctx, tok)
	if err != nil {
		return a.Status()
	}
	list, listErr := c.Devices(ctx, tok)

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status.State != StateSignedIn {
		return a.status
	}
	s := a.status
	s.Email, s.Name = acc.Email, acc.Name
	s.Avatar, s.AvatarUpload = acc.AvatarURL, acc.AvatarUpload
	if s.Error != ErrCodeNoKeychain {
		s.Error = ""
	}
	if listErr == nil {
		s.Devices = activeDevices(list)
	}
	a.setLocked(s)
	return s
}

func activeDevices(list []api.Device) int {
	n := 0
	for _, d := range list {
		if d.RevokedAt == nil {
			n++
		}
	}
	return n
}

// SignOut ends this device's session: the server is told when it can be
// reached, and the keychain entries go. Nothing synced to this computer is
// removed (spec 3.2).
func (a *Auth) SignOut(ctx context.Context) error {
	a.net.Lock()
	defer a.net.Unlock()
	a.mu.Lock()
	if a.status.State == StateOff {
		a.mu.Unlock()
		return ErrUnavailable
	}
	a.loadLocked()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	deviceID := a.dev.DeviceID
	a.mu.Unlock()

	// Tell the server first, at most a few seconds; signing out works offline.
	if deviceID != "" {
		rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if tok, err := a.tokenNet(rctx); err == nil {
			a.mu.Lock()
			c, cerr := a.clientLocked()
			a.mu.Unlock()
			if cerr == nil {
				if err := c.RevokeDevice(rctx, tok, deviceID); err != nil {
					a.cfg.Log.Info("sync: could not tell the server about the sign-out", "err", errorCode(err))
				}
			}
		}
		cancel()
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.forgetLocked()
	a.setLocked(Status{State: StateSignedOut})
	return err
}

// forgetLocked removes every keychain entry of sync and the tokens in memory.
func (a *Auth) forgetLocked() error {
	a.dev, a.access, a.expiry = stored{}, "", time.Time{}
	var errs []error
	for _, k := range []string{keyDevice, keyVault, keySecret, keyPin} {
		if err := a.cfg.Keyring.Delete(keyService, k); err != nil && !isMissing(err) {
			errs = append(errs, fmt.Errorf("remove %s: %w", k, err))
		}
	}
	return errors.Join(errs...)
}

func isMissing(err error) bool { return errors.Is(err, store.ErrNoSecret) }

// Close stops a running sign-in and waits for it.
func (a *Auth) Close() {
	a.mu.Lock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.mu.Unlock()
	a.wg.Wait()
}

// errorCode turns an error into one of the codes above, never its text.
func errorCode(err error) string {
	var e *api.Error
	switch {
	case errors.Is(err, api.ErrDenied):
		return ErrCodeDenied
	case errors.Is(err, api.ErrExpired):
		return ErrCodeExpired
	case api.IsAuth(err):
		return ErrCodeSignedOut
	case errors.Is(err, api.ErrRateLimited):
		return ErrCodeRateLimit
	case errors.Is(err, api.ErrBadResponse), errors.Is(err, api.ErrResponseTooLarge), errors.As(err, &e):
		return ErrCodeBadServer
	default:
		return ErrCodeNetwork
	}
}

// sameSite reports whether the sign-in page belongs to the API's site: the
// same host, or the parent of an "api." host (api.davish.app → davish.app),
// or any loopback page when the API itself is on the loopback (development).
// A server that names any other site is not followed.
func sameSite(apiBase, page string) bool {
	a, err1 := url.Parse(apiBase)
	p, err2 := url.Parse(page)
	if err1 != nil || err2 != nil {
		return false
	}
	ah, ph := strings.ToLower(a.Hostname()), strings.ToLower(p.Hostname())
	if isLoopback(ah) {
		return isLoopback(ph) && (p.Scheme == "http" || p.Scheme == "https")
	}
	if p.Scheme != "https" || p.User != nil {
		return false
	}
	return ph == ah || ph == strings.TrimPrefix(ah, "api.")
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
