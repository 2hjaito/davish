package sync

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	stdsync "sync"
	"testing"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/fakeapi"
)

// fakeKeyring is an in-memory keychain that counts its use and can refuse to
// store, like a Linux desktop without Secret Service.
type fakeKeyring struct {
	mu      stdsync.Mutex
	m       map[string]string
	calls   int
	failSet bool
	// failGet makes reading this user's entry fail as a refused keychain
	// prompt does, not as a missing entry.
	failGet string
}

func newKeyring() *fakeKeyring { return &fakeKeyring{m: map[string]string{}} }

func (k *fakeKeyring) Set(service, user, secret string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls++
	if k.failSet {
		return errors.New("no secret service")
	}
	k.m[service+"/"+user] = secret
	return nil
}

func (k *fakeKeyring) Get(service, user string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls++
	if k.failGet != "" && user == k.failGet {
		return "", errors.New("the user denied access")
	}
	v, ok := k.m[service+"/"+user]
	if !ok {
		return "", store.ErrNoSecret
	}
	return v, nil
}

func (k *fakeKeyring) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls++
	if _, ok := k.m[service+"/"+user]; !ok {
		return store.ErrNoSecret
	}
	delete(k.m, service+"/"+user)
	return nil
}

func (k *fakeKeyring) get(user string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.m["davish/"+user]
}

func (k *fakeKeyring) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls
}

// harness is an Auth on a fake API whose polls run at once. onWait runs
// before each poll, so a test can approve the code "while" the app waits.
type harness struct {
	srv    *fakeapi.Server
	kr     *fakeKeyring
	auth   *Auth
	states chan Status
	userID string
	mu     stdsync.Mutex
	waits  []time.Duration
	onWait func()
}

func newHarness(t *testing.T, beta bool) *harness {
	t.Helper()
	h := &harness{srv: fakeapi.New(), kr: newKeyring(), states: make(chan Status, 64)}
	t.Cleanup(h.srv.Close)
	h.userID = h.srv.AddUser("a@example.com")
	h.auth = h.newAuth(beta)
	t.Cleanup(h.auth.Close)
	return h
}

func (h *harness) newAuth(beta bool) *Auth {
	return NewAuth(AuthConfig{
		Beta: beta, BaseURL: h.srv.URL, Keyring: h.kr,
		Device: api.DeviceInfo{Name: "Test Mac", OS: "darwin", AppVersion: "1.17.0"},
		Emit:   func(s Status) { h.states <- s },
		wait: func(ctx context.Context, d time.Duration) error {
			h.mu.Lock()
			h.waits = append(h.waits, d)
			f := h.onWait
			h.mu.Unlock()
			if f != nil {
				f()
			}
			return ctx.Err()
		},
	})
}

// until reads emitted states until one is in want.
func (h *harness) until(t *testing.T, want string) Status {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case s := <-h.states:
			if s.State == want {
				return s
			}
		case <-deadline:
			t.Fatalf("never reached %s (now %+v)", want, h.auth.Status())
			return Status{}
		}
	}
}

// signIn runs the whole flow, approving on the first wait.
func (h *harness) signIn(t *testing.T) Status {
	t.Helper()
	s, err := h.auth.SignIn(context.Background())
	if err != nil || s.State != StateSigningIn {
		t.Fatalf("sign in = %+v, %v", s, err)
	}
	if err := h.srv.Approve(s.UserCode, h.userID); err != nil {
		t.Fatal(err)
	}
	return h.until(t, StateSignedIn)
}

func TestOffDoesNothing(t *testing.T) {
	h := newHarness(t, false)
	if s := h.auth.Status(); s.State != StateOff {
		t.Fatalf("status = %+v", s)
	}
	if _, err := h.auth.SignIn(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("sign in = %v", err)
	}
	if _, err := h.auth.Token(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("token = %v", err)
	}
	if err := h.auth.SignOut(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("sign out = %v", err)
	}
	h.auth.CancelSignIn()
	if h.kr.count() != 0 || h.srv.Hits() != 0 {
		t.Fatalf("sync off touched the keychain %d times and the network %d times", h.kr.count(), h.srv.Hits())
	}
}

func TestStatusNeverUsesTheNetwork(t *testing.T) {
	h := newHarness(t, true)
	for range 3 {
		if s := h.auth.Status(); s.State != StateSignedOut {
			t.Fatalf("status = %+v", s)
		}
	}
	if h.srv.Hits() != 0 {
		t.Fatal("Status made a request")
	}
	if h.kr.count() != 1 {
		t.Fatalf("keychain read %d times, want once", h.kr.count())
	}
}

func TestSignInApproved(t *testing.T) {
	h := newHarness(t, true)
	s := h.signIn(t)
	if s.Email != "a@example.com" || s.Devices != 1 || s.NoKeychain || s.Error != "" {
		t.Fatalf("signed in = %+v", s)
	}
	var d stored
	if err := json.Unmarshal([]byte(h.kr.get(keyDevice)), &d); err != nil || d.Refresh == "" || d.UserID != h.userID {
		t.Fatalf("keychain entry = %+v, %v", d, err)
	}
	if tok, err := h.auth.Token(context.Background()); err != nil || tok == "" {
		t.Fatalf("token = %q, %v", tok, err)
	}
}

func TestSignInShowsCodeAndOwnSite(t *testing.T) {
	h := newHarness(t, true)
	s, err := h.auth.SignIn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.UserCode) != 9 || !strings.HasPrefix(s.VerifyURL, h.srv.URL+"/device") || !strings.Contains(s.VerifyURL, s.UserCode) {
		t.Fatalf("status = %+v", s)
	}
	// A second press while waiting does not start a second flow.
	again, _ := h.auth.SignIn(context.Background())
	if again.UserCode != s.UserCode {
		t.Fatal("a second sign-in replaced the first code")
	}
	h.auth.CancelSignIn()
}

func TestSlowDownWaitsLonger(t *testing.T) {
	h := newHarness(t, true)
	polls := 0
	h.onWait = func() {
		polls++
		if polls == 2 {
			h.srv.SetSlowDown(false)
			h.approveLast(t)
		}
	}
	h.srv.SetSlowDown(true)
	if _, err := h.auth.SignIn(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.until(t, StateSignedIn)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.waits) < 2 || h.waits[0] != 5*time.Second || h.waits[1] != 10*time.Second {
		t.Fatalf("waits = %v, want 5s then 10s", h.waits)
	}
}

func (h *harness) approveLast(t *testing.T) {
	if err := h.srv.Approve(h.auth.Status().UserCode, h.userID); err != nil {
		t.Error(err)
	}
}

func TestDeniedAndExpired(t *testing.T) {
	for name, act := range map[string]func(*fakeapi.Server, string) error{
		ErrCodeDenied:  func(s *fakeapi.Server, code string) error { return s.Deny(code) },
		ErrCodeExpired: func(s *fakeapi.Server, code string) error { return s.Expire(code) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, true)
			s, err := h.auth.SignIn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if err := act(h.srv, s.UserCode); err != nil {
				t.Fatal(err)
			}
			got := h.until(t, StateSignedOut)
			if got.Error != name || h.kr.get(keyDevice) != "" {
				t.Fatalf("status = %+v", got)
			}
		})
	}
}

func TestCancelSignIn(t *testing.T) {
	h := newHarness(t, true)
	block := make(chan struct{})
	h.auth.cfg.wait = func(ctx context.Context, _ time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-block:
			return nil
		}
	}
	if _, err := h.auth.SignIn(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.auth.CancelSignIn()
	s := h.until(t, StateSignedOut)
	if s.Error != "" {
		t.Fatalf("cancelling is not an error: %+v", s)
	}
	h.auth.Close() // the poll goroutine has ended
	close(block)
}

func TestRestartKeepsTheSession(t *testing.T) {
	h := newHarness(t, true)
	h.signIn(t)
	first := h.kr.get(keyDevice)

	// A new start of the app: signed in without any request.
	hits := h.srv.Hits()
	h.auth = h.newAuth(true)
	if s := h.auth.Status(); s.State != StateSignedIn || h.srv.Hits() != hits {
		t.Fatalf("after restart = %+v, %d requests", s, h.srv.Hits()-hits)
	}
	// Opening the account refreshes the token and keeps the new one.
	s := h.auth.Refresh(context.Background())
	if s.Email != "a@example.com" || s.Devices != 1 {
		t.Fatalf("refresh = %+v", s)
	}
	if h.kr.get(keyDevice) == first {
		t.Fatal("the rotated refresh token was not saved")
	}
}

func TestReusedRefreshSignsOut(t *testing.T) {
	h := newHarness(t, true)
	h.signIn(t)
	stale := h.kr.get(keyDevice)

	// Another start refreshes, so the stored token rotates.
	other := h.newAuth(true)
	if _, err := other.Token(context.Background()); err != nil {
		t.Fatal(err)
	}
	// A copy of the old entry (a restored backup, a thief) is used again.
	if err := h.kr.Set(keyService, keyDevice, stale); err != nil {
		t.Fatal(err)
	}
	copyAuth := h.newAuth(true)
	if _, err := copyAuth.Token(context.Background()); !api.IsAuth(err) {
		t.Fatalf("token from a spent refresh = %v", err)
	}
	if s := copyAuth.Status(); s.State != StateSignedOut || s.Error != ErrCodeSignedOut {
		t.Fatalf("status = %+v", s)
	}
	if h.kr.get(keyDevice) != "" {
		t.Fatal("the dead session stayed in the keychain")
	}
	// The server ended the device for every holder of its tokens: the access
	// token the other start still keeps in memory is refused too.
	tok, err := other.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := api.New(h.srv.URL, api.Options{})
	if _, err := c.Account(context.Background(), tok); !api.IsAuth(err) {
		t.Fatalf("the device's access token still works: %v", err)
	}
}

func TestNoKeychain(t *testing.T) {
	h := newHarness(t, true)
	h.kr.failSet = true
	s := h.signIn(t)
	if !s.NoKeychain || s.Error != ErrCodeNoKeychain {
		t.Fatalf("status = %+v", s)
	}
	if _, err := h.auth.Token(context.Background()); err != nil {
		t.Fatalf("the session works for this run: %v", err)
	}
	h.auth = h.newAuth(true)
	if s := h.auth.Status(); s.State != StateSignedOut {
		t.Fatalf("after restart = %+v, want signed out", s)
	}
}

func TestSignOut(t *testing.T) {
	h := newHarness(t, true)
	h.signIn(t)
	tok, err := h.auth.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.kr.Set(keyService, keyVault, "cached vault key"); err != nil {
		t.Fatal(err)
	}
	// Something that is not sync's: a server password.
	if err := h.kr.Set(keyService, "0123456789abcdef:password", "server secret"); err != nil {
		t.Fatal(err)
	}

	if err := h.auth.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := h.auth.Status(); s.State != StateSignedOut || s.Error != "" {
		t.Fatalf("status = %+v", s)
	}
	if h.kr.get(keyDevice) != "" || h.kr.get(keyVault) != "" {
		t.Fatal("sync entries left in the keychain")
	}
	if h.kr.get("0123456789abcdef:password") != "server secret" {
		t.Fatal("sign-out removed a server password")
	}
	c, _ := api.New(h.srv.URL, api.Options{})
	if _, err := c.Account(context.Background(), tok); !api.IsAuth(err) {
		t.Fatalf("the server still accepts the old token: %v", err)
	}
}

func TestSignOutOffline(t *testing.T) {
	h := newHarness(t, true)
	h.signIn(t)
	h.auth = h.newAuth(true) // no access token in memory: it would need the network
	h.srv.Close()
	if err := h.auth.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.kr.get(keyDevice) != "" || h.auth.Status().State != StateSignedOut {
		t.Fatal("offline sign-out kept the session")
	}
}

func TestStatusCarriesNoSecret(t *testing.T) {
	h := newHarness(t, true)
	h.signIn(t)
	var d stored
	if err := json.Unmarshal([]byte(h.kr.get(keyDevice)), &d); err != nil {
		t.Fatal(err)
	}
	tok, _ := h.auth.Token(context.Background())
	b, _ := json.Marshal(h.auth.Status())
	if strings.Contains(string(b), d.Refresh) || strings.Contains(string(b), tok) {
		t.Fatalf("status shows a token: %s", b)
	}
}

func TestSameSite(t *testing.T) {
	for _, tc := range []struct {
		api, page string
		want      bool
	}{
		{"https://api.davish.app", "https://davish.app/device?code=X", true},
		{"https://api.davish.app", "https://api.davish.app/device", true},
		{"https://api.davish.app", "https://evil.example/device", false},
		{"https://api.davish.app", "https://davish.app.evil.example/device", false},
		{"https://api.davish.app", "https://xdavish.app/device", false},
		{"https://api.davish.app", "http://davish.app/device", false},
		{"https://api.davish.app", "https://u@davish.app/device", false},
		{"https://sync.example.org", "https://example.org/device", false},
		{"http://127.0.0.1:8080", "http://localhost:4321/device", true},
		{"http://127.0.0.1:8080", "https://davish.app/device", false},
	} {
		if got := sameSite(tc.api, tc.page); got != tc.want {
			t.Errorf("sameSite(%s, %s) = %v", tc.api, tc.page, got)
		}
	}
}
