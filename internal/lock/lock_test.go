package lock

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/store"
)

type fakeKeyring struct {
	mu sync.Mutex
	m  map[string]string
}

func newFakeKeyring() *fakeKeyring { return &fakeKeyring{m: map[string]string{}} }

func (k *fakeKeyring) Set(service, user, secret string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[service+"/"+user] = secret
	return nil
}

func (k *fakeKeyring) Get(service, user string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[service+"/"+user]
	if !ok {
		return "", store.ErrNoSecret
	}
	return v, nil
}

func (k *fakeKeyring) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, ok := k.m[service+"/"+user]; !ok {
		return store.ErrNoSecret
	}
	delete(k.m, service+"/"+user)
	return nil
}

type fakeBio struct {
	available bool
	pass      bool
}

func (b fakeBio) Available() bool { return b.available }

func (b fakeBio) Authenticate(context.Context, string) error {
	if !b.pass {
		return errors.New("cancelled")
	}
	return nil
}

type recorder struct {
	mu     sync.Mutex
	states []State
}

func (r *recorder) Emit(_ string, payload any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, payload.(State))
}

func (r *recorder) last() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.states[len(r.states)-1]
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newService(t *testing.T, kr *fakeKeyring, bio Biometric, wipe func() error) (*Service, *recorder, *clock) {
	t.Helper()
	rec := &recorder{}
	c := &clock{t: time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)}
	if wipe == nil {
		wipe = func() error { return nil }
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(kr, bio, rec, log, wipe, Options{Now: c.now}), rec, c
}

func code(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestStartsUnlockedWithoutPassword(t *testing.T) {
	s, _, _ := newService(t, newFakeKeyring(), fakeBio{}, nil)
	if st := s.State(); st.Enabled || st.Locked {
		t.Fatalf("state = %+v", st)
	}
	s.Lock()
	if err := s.Check(); err != nil {
		t.Errorf("lock without a password: %v", err)
	}
}

func TestPasswordLocksAndUnlocks(t *testing.T) {
	s, rec, _ := newService(t, newFakeKeyring(), fakeBio{}, nil)
	if err := s.SetPassword("", "short"); code(err) != apperr.InvalidInput {
		t.Fatalf("short password: %v", err)
	}
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if st := rec.last(); !st.Enabled || st.Locked {
		t.Fatalf("after set: %+v", st)
	}
	s.Lock()
	if err := s.Check(); code(err) != apperr.AppLocked {
		t.Fatalf("check while locked: %v", err)
	}
	if err := s.Unlock("wrong horse"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("wrong password: %v", err)
	}
	if err := s.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(); err != nil || rec.last().Locked {
		t.Fatalf("after unlock: %v %+v", err, rec.last())
	}
}

func TestStartsLockedWhenPasswordIsSet(t *testing.T) {
	kr := newFakeKeyring()
	s, _, _ := newService(t, kr, fakeBio{}, nil)
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	again, _, _ := newService(t, kr, fakeBio{}, nil)
	if st := again.State(); !st.Enabled || !st.Locked {
		t.Fatalf("restart: %+v", st)
	}
}

func TestWrongPasswordsWaitLongerEachTime(t *testing.T) {
	kr := newFakeKeyring()
	s, _, c := newService(t, kr, fakeBio{}, nil)
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	s.Lock()
	for i := range freeAttempts {
		if err := s.Unlock("nope"); code(err) != apperr.LockWrongPassword {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	st := s.State()
	if want := c.t.Add(firstWait).UnixMilli(); st.RetryAt != want {
		t.Fatalf("retryAt = %d, want %d", st.RetryAt, want)
	}
	// Even the right password waits.
	if err := s.Unlock("correct horse"); code(err) != apperr.LockTooManyAttempts {
		t.Fatalf("during the wait: %v", err)
	}

	// The count survives a restart.
	restarted, _, rc := newService(t, kr, fakeBio{}, nil)
	rc.t = c.t
	if err := restarted.Unlock("correct horse"); code(err) != apperr.LockTooManyAttempts {
		t.Fatalf("after restart: %v", err)
	}

	c.t = c.t.Add(firstWait + time.Second)
	if err := s.Unlock("nope"); code(err) != apperr.LockWrongPassword {
		t.Fatal(err)
	}
	if want := c.t.Add(2 * firstWait).UnixMilli(); s.State().RetryAt != want {
		t.Fatalf("second wait: retryAt = %d, want %d", s.State().RetryAt, want)
	}
	c.t = c.t.Add(2*firstWait + time.Second)
	if err := s.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if _, err := kr.Get(keychainService, failuresAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("failures kept after unlocking: %v", err)
	}
}

func TestWaitAfterIsCapped(t *testing.T) {
	if got := waitAfter(freeAttempts); got != firstWait {
		t.Errorf("first wait = %v", got)
	}
	if got := waitAfter(freeAttempts + 50); got != maxWait {
		t.Errorf("long run = %v", got)
	}
}

func TestChangeAndDisableNeedCurrentPassword(t *testing.T) {
	s, _, _ := newService(t, newFakeKeyring(), fakeBio{}, nil)
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword("guess", "battery staple"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("change with a wrong current: %v", err)
	}
	if err := s.SetPassword("correct horse", "battery staple"); err != nil {
		t.Fatal(err)
	}
	if err := s.Disable("correct horse"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("disable with the old password: %v", err)
	}
	if err := s.Disable("battery staple"); err != nil {
		t.Fatal(err)
	}
	if s.State().Enabled {
		t.Error("still enabled")
	}
}

func TestResetWipesSecretsFirst(t *testing.T) {
	kr := newFakeKeyring()
	failWipe := errors.New("keychain busy")
	wipeErr := failWipe
	wiped := 0
	s, _, _ := newService(t, kr, fakeBio{}, func() error { wiped++; return wipeErr })
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	s.Lock()
	if err := s.Reset(); !errors.Is(err, failWipe) {
		t.Fatalf("reset with a failing wipe: %v", err)
	}
	if st := s.State(); !st.Locked || !st.Enabled {
		t.Fatalf("a failed wipe must keep the lock: %+v", st)
	}
	wipeErr = nil
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Locked || st.Enabled || wiped != 2 {
		t.Fatalf("after reset: %+v, wiped %d", st, wiped)
	}
	if _, err := kr.Get(keychainService, keyAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("key kept: %v", err)
	}
}

func TestBiometricUnlock(t *testing.T) {
	s, _, _ := newService(t, newFakeKeyring(), fakeBio{available: true, pass: false}, nil)
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if !s.State().Biometric {
		t.Fatal("biometric not offered")
	}
	s.Lock()
	if err := s.UnlockBiometric(context.Background(), "unlock"); code(err) != apperr.LockBiometricFailed {
		t.Fatalf("failed touch id: %v", err)
	}
	s.bio = fakeBio{available: true, pass: true}
	if err := s.UnlockBiometric(context.Background(), "unlock"); err != nil {
		t.Fatal(err)
	}
	if s.State().Locked {
		t.Error("still locked")
	}
}

func TestBiometricNeedsAPassword(t *testing.T) {
	s, _, _ := newService(t, newFakeKeyring(), fakeBio{available: true, pass: true}, nil)
	if s.State().Biometric {
		t.Error("touch id offered with no lock set")
	}
}

func TestHashRoundTrip(t *testing.T) {
	h, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "argon2id$v=19$m=65536,t=3,p=2$") || strings.Contains(h, "correct") {
		t.Fatalf("hash = %q", h)
	}
	for pw, want := range map[string]bool{"correct horse": true, "correct hors": false, "": false} {
		if ok, err := verifyPassword(pw, h); err != nil || ok != want {
			t.Errorf("verify(%q) = %v, %v", pw, ok, err)
		}
	}
	if _, err := verifyPassword("x", "md5$abc"); err == nil {
		t.Error("unknown format accepted")
	}
}

func TestSlept(t *testing.T) {
	prev := time.Now()
	tick := wakeTick
	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"on time", prev.Add(tick), false},
		{"a little late", prev.Add(tick + 10*time.Second), false},
		// A tick that came minutes late: Windows, whose monotonic clock runs during sleep.
		{"tick far too late", prev.Add(tick + 2*time.Minute), true},
		// No monotonic reading: the wall clock jumped while the monotonic one stood still.
		{"wall clock jumped", time.Unix(0, prev.Add(10*time.Minute).UnixNano()), true},
	}
	for _, tc := range tests {
		if got := slept(prev, tc.now, tick); got != tc.want {
			t.Errorf("%s: slept = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// brokenKeyring is a keychain that cannot be read while down is set, as
// when it is locked, absent or its service is not running.
type brokenKeyring struct {
	*fakeKeyring
	down bool
}

func (k *brokenKeyring) Get(service, user string) (string, error) {
	if k.down {
		return "", errors.New("keychain is not available")
	}
	return k.fakeKeyring.Get(service, user)
}

func newServiceWith(kr Keyring, opts Options) *Service {
	c := &clock{t: time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)}
	opts.Now = c.now
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(kr, fakeBio{}, &recorder{}, log, func() error { return nil }, opts)
}

// "Forgot password?" used to unlock with every shell, tunnel and proxy that
// was open when the app was locked: whoever sat down at the machine got them.
func TestResetEndsSessionsBeforeItUnlocks(t *testing.T) {
	var s *Service
	var lockedWhenEnded []bool
	s = newServiceWith(newFakeKeyring(), Options{EndSessions: func() {
		lockedWhenEnded = append(lockedWhenEnded, s.State().Locked)
	}})
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	s.Lock()
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if len(lockedWhenEnded) != 1 || !lockedWhenEnded[0] {
		t.Errorf("sessions ended when locked = %v, want once and still locked", lockedWhenEnded)
	}
	if s.State().Locked {
		t.Error("still locked after reset")
	}
}

// The wrapped key is read once. A keychain entry swapped for a key wrapped
// under another password afterwards does not make that password open the app.
func TestSwappedKeychainEntryDoesNotUnlock(t *testing.T) {
	kr := newFakeKeyring()
	s := newServiceWith(kr, Options{})
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	other, err := wrapKey("attacker choice", bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	s.Lock()
	if err := kr.Set(keychainService, keyAccount, other); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlock("attacker choice"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("the swapped password: %v, want LOCK_WRONG_PASSWORD", err)
	}
	if err := s.Unlock("correct horse"); err != nil {
		t.Fatalf("the real password: %v", err)
	}
}

func TestUnreadableKeychainStartsLockedWhenALockWasSet(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := &brokenKeyring{fakeKeyring: newFakeKeyring()}
	s, sec := sealedService(kr, marker)
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("no marker after setting a password: %v", err)
	}

	kr.down = true
	s, sec = sealedService(kr, marker)
	if st := s.State(); !st.Enabled || !st.Locked {
		t.Fatalf("state with an unreadable keychain = %+v, want locked", st)
	}
	if err := s.Check(); code(err) != apperr.AppLocked {
		t.Errorf("Check = %v, want APP_LOCKED", err)
	}
	if err := s.Unlock(ownerPassword); code(err) != apperr.KeychainUnavailable {
		t.Errorf("Unlock with the keychain down = %v, want KEYCHAIN_UNAVAILABLE", err)
	}
	// Once the keychain answers, the password opens it, and the key it
	// unwraps opens the saved password.
	kr.down = false
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatalf("Unlock after the keychain is back: %v", err)
	}
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("Get after the late unlock = %q, %v", got, err)
	}
}

func TestUnreadableKeychainWithNoLockSetStartsOpen(t *testing.T) {
	// A machine without a keychain service, and no lock ever set, must not be locked out.
	kr := &brokenKeyring{fakeKeyring: newFakeKeyring(), down: true}
	s := newServiceWith(kr, Options{MarkerPath: filepath.Join(t.TempDir(), "lock.on")})
	if st := s.State(); st.Enabled || st.Locked {
		t.Fatalf("state = %+v, want open", st)
	}
}

func TestMarkerFollowsThePassword(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := newFakeKeyring()
	s := newServiceWith(kr, Options{MarkerPath: marker})
	_ = s.SetPassword("", "correct horse")
	if b, err := os.ReadFile(marker); err != nil || len(b) != 0 { //nolint:gosec // test file in TempDir
		t.Fatalf("marker with a password = %q, %v; want an empty file", b, err)
	}
	if err := s.Disable("correct horse"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("marker kept after the lock was turned off")
	}
	// A lock set before the marker existed gets it at the next launch.
	_ = s.SetPassword("", "correct horse")
	_ = os.Remove(marker)
	_ = newServiceWith(kr, Options{MarkerPath: marker})
	if _, err := os.Stat(marker); err != nil {
		t.Error("marker not made for an existing lock")
	}
}

func TestChangedPasswordOpensTheSameSecretsAfterARestart(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := newFakeKeyring()
	s, sec := sealedService(kr, marker)
	saveSecret(t, sec)
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	sealed, _ := kr.Get(keychainService, "srv1:password")
	// A change wraps the same key under the new password; the saved
	// passwords are not touched.
	if err := s.SetPassword("correct horse", "another horse"); err != nil {
		t.Fatal(err)
	}
	if again, _ := kr.Get(keychainService, "srv1:password"); again != sealed {
		t.Error("a password change rewrote the saved passwords")
	}
	s, sec = sealedService(kr, marker)
	if err := s.Unlock("correct horse"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("the old password after a restart: %v", err)
	}
	if err := s.Unlock("another horse"); err != nil {
		t.Fatalf("the new password after a restart: %v", err)
	}
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("Get = %q, %v", got, err)
	}
}

// The lock password must be at least MinPasswordLen long.
const ownerPassword = "owner-secret"

// serverSecret is long and distinctive so that a sealed value never
// contains it by chance.
const serverSecret = "server-password-7f3a9c2e"

// sealedService is a Service whose Sealer is a real store.Secrets over the
// same keychain, for the servers srv1 and srv2.
func sealedService(kr Keyring, marker string) (*Service, *store.Secrets) {
	sec := store.NewSecrets(kr)
	s := newServiceWith(kr, Options{
		MarkerPath: marker,
		Sealer:     sec,
		ServerIDs:  func() ([]string, error) { return []string{"srv1", "srv2"}, nil },
	})
	return s, sec
}

// saveSecret saves serverSecret as srv1's password.
func saveSecret(t *testing.T, sec *store.Secrets) {
	t.Helper()
	if err := sec.Set("srv1", store.SecretPassword, serverSecret); err != nil {
		t.Fatal(err)
	}
}

// secretHidden fails the test if srv1's password can be read, through
// Secrets or straight from the keychain.
func secretHidden(t *testing.T, kr Keyring, sec *store.Secrets) {
	t.Helper()
	if got, err := sec.Get("srv1", store.SecretPassword); err == nil || got == serverSecret {
		t.Errorf("Get = %q, %v; want an error", got, err)
	}
	if raw, _ := kr.Get(keychainService, "srv1:password"); strings.Contains(raw, serverSecret) {
		t.Error("the keychain holds the saved password in the clear")
	}
}

func TestSavedPasswordsAreSealedWhileTheLockIsOn(t *testing.T) {
	kr := newFakeKeyring()
	s, sec := sealedService(kr, "")
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	raw, err := kr.Get(keychainService, "srv1:password")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "davish-sealed:v1:") || strings.Contains(raw, serverSecret) {
		t.Errorf("keychain value = %q, want it sealed", raw)
	}
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("Get while the key is in use = %q, %v", got, err)
	}
	// A password saved later is sealed as well.
	if err := sec.Set("srv2", store.SecretPassword, serverSecret); err != nil {
		t.Fatal(err)
	}
	if raw, _ := kr.Get(keychainService, "srv2:password"); !strings.HasPrefix(raw, "davish-sealed:v1:") {
		t.Errorf("a password saved after the lock was set is %q, want it sealed", raw)
	}
	if _, err := kr.Get(keychainService, hashAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("a new lock also wrote a verifier: %v", err)
	}
	pendingIs(t, kr, false)
}

func TestRelaunchNeedsThePasswordBeforeSecretsOpen(t *testing.T) {
	kr := newFakeKeyring()
	s, sec := sealedService(kr, "")
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	s, sec = sealedService(kr, "")
	if _, err := sec.Get("srv1", store.SecretPassword); code(err) != apperr.AppLocked {
		t.Fatalf("Get before the unlock = %v, want APP_LOCKED", err)
	}
	if err := s.Unlock("wrong password"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := sec.Get("srv1", store.SecretPassword); code(err) != apperr.AppLocked {
		t.Fatalf("Get after a wrong password = %v, want APP_LOCKED", err)
	}
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("Get after the unlock = %q, %v", got, err)
	}
	// Locking again keeps the key: sessions and saved passwords keep working.
	s.Lock()
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("Get while locked again = %q, %v", got, err)
	}
}

// Restart probe: the key item and the marker file are both deleted while
// Davish is closed. Nothing then says a lock was set, and nothing opens the
// saved passwords.
func TestDeletedKeyAndMarkerGiveNoSecrets(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := newFakeKeyring()
	s, sec := sealedService(kr, marker)
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if err := kr.Delete(keychainService, keyAccount); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	s, sec = sealedService(kr, marker)
	if _, err := sec.Get("srv1", store.SecretPassword); code(err) != apperr.AppLocked {
		t.Errorf("Get = %v, want APP_LOCKED", err)
	}
	_ = s.Unlock(ownerPassword)
	secretHidden(t, kr, sec)
}

// Restart probe: the key item is deleted while the marker stays.
func TestDeletedKeyWithMarkerGivesNoSecrets(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := newFakeKeyring()
	s, sec := sealedService(kr, marker)
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if err := kr.Delete(keychainService, keyAccount); err != nil {
		t.Fatal(err)
	}
	s, sec = sealedService(kr, marker)
	secretHidden(t, kr, sec)
	_ = s.Unlock(ownerPassword)
	secretHidden(t, kr, sec)
	// Forgot password still clears it all up.
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); st.Locked || st.Enabled {
		t.Errorf("state after Reset = %+v, want open and off", st)
	}
}

// Restart probe: the key item is replaced by a key wrapped under another
// password, and the marker is written again, while Davish is closed. That
// password may open the window, but not the saved passwords.
func TestSwappedKeyGivesNoSecrets(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := newFakeKeyring()
	s, sec := sealedService(kr, marker)
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	own := make([]byte, 32)
	if _, err := rand.Read(own); err != nil {
		t.Fatal(err)
	}
	other, err := wrapKey("attacker1", own)
	if err != nil {
		t.Fatal(err)
	}
	if err := kr.Set(keychainService, keyAccount, other); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, sec = sealedService(kr, marker)
	// Whether it opens the window or not, it opens no saved password.
	_ = s.Unlock("attacker1")
	secretHidden(t, kr, sec)
}

// Restart probe: a verifier from before keys is written in, with or without
// the key item. Its password never opens the saved passwords.
func TestSwappedLegacyHashGivesNoSecrets(t *testing.T) {
	for _, keepKey := range []bool{true, false} {
		t.Run(map[bool]string{true: "beside the key", false: "in place of the key"}[keepKey], func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "lock.on")
			kr := newFakeKeyring()
			s, sec := sealedService(kr, marker)
			saveSecret(t, sec)
			if err := s.SetPassword("", ownerPassword); err != nil {
				t.Fatal(err)
			}
			if !keepKey {
				if err := kr.Delete(keychainService, keyAccount); err != nil {
					t.Fatal(err)
				}
			}
			h, err := hashPassword("attacker1")
			if err != nil {
				t.Fatal(err)
			}
			if err := kr.Set(keychainService, hashAccount, h); err != nil {
				t.Fatal(err)
			}
			s, sec = sealedService(kr, marker)
			err = s.Unlock("attacker1")
			if keepKey && code(err) != apperr.LockWrongPassword {
				t.Errorf("Unlock with the verifier's password while the key is there = %v, want LOCK_WRONG_PASSWORD", err)
			}
			secretHidden(t, kr, sec)
		})
	}
}

// legacyLock stores a verifier as Davish did before keys, and srv1's
// password, srv1's passphrase and srv2's password in the clear.
func legacyLock(t *testing.T, kr *fakeKeyring) {
	t.Helper()
	h, err := hashPassword(ownerPassword)
	if err != nil {
		t.Fatal(err)
	}
	for acc, v := range map[string]string{
		hashAccount:       h,
		"srv1:password":   serverSecret,
		"srv1:passphrase": serverSecret + "-pp",
		"srv2:password":   serverSecret + "-2",
	} {
		if err := kr.Set(keychainService, acc, v); err != nil {
			t.Fatal(err)
		}
	}
}

// allSecretsOpen fails the test unless every secret legacyLock stored opens.
func allSecretsOpen(t *testing.T, sec *store.Secrets) {
	t.Helper()
	for _, c := range []struct {
		id   string
		kind store.SecretKind
		want string
	}{
		{"srv1", store.SecretPassword, serverSecret},
		{"srv1", store.SecretPassphrase, serverSecret + "-pp"},
		{"srv2", store.SecretPassword, serverSecret + "-2"},
	} {
		if got, err := sec.Get(c.id, c.kind); err != nil || got != c.want {
			t.Errorf("Get(%s, %s) = %q, %v", c.id, c.kind, got, err)
		}
	}
}

// allSecretsSealed fails the test unless every secret legacyLock stored is
// sealed in the keychain.
func allSecretsSealed(t *testing.T, kr Keyring) {
	t.Helper()
	for _, acc := range []string{"srv1:password", "srv1:passphrase", "srv2:password"} {
		if raw, _ := kr.Get(keychainService, acc); !strings.HasPrefix(raw, "davish-sealed:v1:") {
			t.Errorf("%s = %q, want it sealed", acc, raw)
		}
	}
}

func TestLegacyHashMigratesOnUnlock(t *testing.T) {
	kr := newFakeKeyring()
	legacyLock(t, kr)
	s, sec := sealedService(kr, "")
	if st := s.State(); !st.Enabled || !st.Locked {
		t.Fatalf("a lock from before keys = %+v, want locked", st)
	}
	if err := s.Unlock("wrong password"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("wrong password: %v", err)
	}
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := kr.Get(keychainService, keyAccount); err != nil {
		t.Errorf("no key item after the migration: %v", err)
	}
	if _, err := kr.Get(keychainService, hashAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("verifier kept after the migration: %v", err)
	}
	allSecretsSealed(t, kr)
	allSecretsOpen(t, sec)

	// After a restart the same password opens the key.
	s, sec = sealedService(kr, "")
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	allSecretsOpen(t, sec)
}

// failingKeyring is a keychain whose writes of server secrets start to fail
// once okWrites more have gone through; a negative okWrites never fails.
type failingKeyring struct {
	*fakeKeyring
	okWrites int
}

func (k *failingKeyring) Set(service, user, secret string) error {
	if !strings.HasPrefix(user, "app-lock:") {
		if k.okWrites == 0 {
			return errors.New("keychain write failed")
		}
		if k.okWrites > 0 {
			k.okWrites--
		}
	}
	return k.fakeKeyring.Set(service, user, secret)
}

func TestMigrationSurvivesAFailedWrite(t *testing.T) {
	base := newFakeKeyring()
	legacyLock(t, base)
	kr := &failingKeyring{fakeKeyring: base, okWrites: 1}
	var logs bytes.Buffer
	sec := store.NewSecrets(kr)
	s := New(kr, fakeBio{}, &recorder{}, slog.New(slog.NewTextHandler(&logs, nil)), func() error { return nil },
		Options{Sealer: sec, ServerIDs: func() ([]string, error) { return []string{"srv1", "srv2"}, nil }})

	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatalf("Unlock with a failing keychain write: %v", err)
	}
	if s.State().Locked {
		t.Fatal("still locked")
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Errorf("the failed migration was not logged: %q", logs.String())
	}
	allSecretsOpen(t, sec)
	if _, err := kr.Get(keychainService, hashAccount); err != nil {
		t.Errorf("verifier removed before every secret was sealed: %v", err)
	}
	pendingIs(t, kr, true)

	// The keychain recovers; the next unlock, after a restart, finishes.
	kr.okWrites = -1
	s, sec = sealedService(kr, "")
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	allSecretsSealed(t, kr)
	allSecretsOpen(t, sec)
	if _, err := kr.Get(keychainService, hashAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("verifier kept after the migration finished: %v", err)
	}
	pendingIs(t, kr, false)
}

func TestFailedSealOnFirstSetKeepsEveryPasswordOpen(t *testing.T) {
	base := newFakeKeyring()
	legacyLock(t, base)
	_ = base.Delete(keychainService, hashAccount) // secrets saved with no lock
	kr := &failingKeyring{fakeKeyring: base, okWrites: 1}
	s, sec := sealedService(kr, "")
	if err := s.SetPassword("", ownerPassword); code(err) != apperr.KeychainUnavailable {
		t.Fatalf("SetPassword with a failing keychain write = %v, want KEYCHAIN_UNAVAILABLE", err)
	}
	// The key is stored, so the lock is on; every password still opens.
	if st := s.State(); !st.Enabled {
		t.Fatalf("state = %+v, want the lock on", st)
	}
	allSecretsOpen(t, sec)
	pendingIs(t, kr, true)

	// After a restart the keychain still fails: the unlock tries again,
	// still opens, and every password still opens.
	s, sec = sealedService(kr, "")
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	allSecretsOpen(t, sec)
	pendingIs(t, kr, true)

	// The keychain recovers; the next unlock in the same run finishes.
	kr.okWrites = -1
	s.Lock()
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	allSecretsSealed(t, kr)
	allSecretsOpen(t, sec)
	pendingIs(t, kr, false)
}

// pendingIs fails the test unless app-lock:pending is there exactly when
// want says so.
func pendingIs(t *testing.T, kr Keyring, want bool) {
	t.Helper()
	_, err := kr.Get(keychainService, pendingAccount)
	if got := err == nil; got != want {
		t.Errorf("app-lock:pending there = %v (%v), want %v", got, err, want)
	}
}

// The key item and the marker are deleted, Davish starts open and the user
// saves a password, then turns the lock on again. The value under the lost
// key must not stop the new key from sealing the plain one after it, so a
// second deletion again yields nothing.
func TestReenableAfterLostKeySealsEveryPlainItem(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lock.on")
	kr := newFakeKeyring()
	s, sec := sealedService(kr, marker)
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	lose := func() {
		t.Helper()
		if err := kr.Delete(keychainService, keyAccount); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	lose()
	s, sec = sealedService(kr, marker)
	const second = serverSecret + "-2"
	if err := sec.Set("srv2", store.SecretPassword, second); err != nil {
		t.Fatal(err)
	}
	if raw, _ := kr.Get(keychainService, "srv2:password"); raw != second {
		t.Fatalf("a password saved with no lock = %q, want it plain", raw)
	}
	if err := s.SetPassword("", "another-owner"); err != nil {
		t.Fatalf("turning the lock on again: %v", err)
	}
	if raw, _ := kr.Get(keychainService, "srv2:password"); !strings.HasPrefix(raw, "davish-sealed:v1:") {
		t.Errorf("srv2 = %q, want it sealed", raw)
	}
	if got, err := sec.Get("srv2", store.SecretPassword); err != nil || got != second {
		t.Errorf("Get srv2 = %q, %v", got, err)
	}
	secretHidden(t, kr, sec)
	pendingIs(t, kr, false)

	lose()
	_, sec = sealedService(kr, marker)
	secretHidden(t, kr, sec)
	if got, err := sec.Get("srv2", store.SecretPassword); err == nil || got == second {
		t.Errorf("Get srv2 = %q, %v; want an error", got, err)
	}
	if raw, _ := kr.Get(keychainService, "srv2:password"); strings.Contains(raw, second) {
		t.Error("the keychain holds srv2's password in the clear")
	}
}

func TestDisableLeavesSecretsPlain(t *testing.T) {
	kr := newFakeKeyring()
	s, sec := sealedService(kr, "")
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if err := s.Disable(ownerPassword); err != nil {
		t.Fatal(err)
	}
	if raw, _ := kr.Get(keychainService, "srv1:password"); raw != serverSecret {
		t.Errorf("keychain value after Disable = %q, want it plain", raw)
	}
	if _, err := kr.Get(keychainService, keyAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("key item kept: %v", err)
	}
	// The key is forgotten: what is saved now is plain too.
	if err := sec.Set("srv2", store.SecretPassword, serverSecret); err != nil {
		t.Fatal(err)
	}
	if raw, _ := kr.Get(keychainService, "srv2:password"); raw != serverSecret {
		t.Errorf("a password saved after Disable is %q, want it plain", raw)
	}
}

func TestFailedDisableKeepsTheLock(t *testing.T) {
	base := newFakeKeyring()
	legacyLock(t, base)
	_ = base.Delete(keychainService, hashAccount)
	kr := &failingKeyring{fakeKeyring: base, okWrites: -1}
	s, sec := sealedService(kr, "")
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	pendingIs(t, kr, false)
	kr.okWrites = 1
	if err := s.Disable(ownerPassword); code(err) != apperr.KeychainUnavailable {
		t.Fatalf("Disable with a failing keychain write = %v, want KEYCHAIN_UNAVAILABLE", err)
	}
	if !s.State().Enabled {
		t.Error("the lock went off although not every password could be unsealed")
	}
	if _, err := kr.Get(keychainService, keyAccount); err != nil {
		t.Errorf("key item removed after a failed Disable: %v", err)
	}
	allSecretsOpen(t, sec)
	// Some passwords are plain again under a lock that is on: the next
	// password unlock seals them.
	pendingIs(t, kr, true)

	kr.okWrites = -1
	s, sec = sealedService(kr, "")
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	allSecretsSealed(t, kr)
	allSecretsOpen(t, sec)
	pendingIs(t, kr, false)

	if err := s.Disable(ownerPassword); err != nil {
		t.Fatal(err)
	}
	for _, acc := range []string{"srv1:password", "srv1:passphrase", "srv2:password"} {
		if raw, _ := kr.Get(keychainService, acc); strings.HasPrefix(raw, "davish-sealed:") {
			t.Errorf("%s still sealed after Disable", acc)
		}
	}
	allSecretsOpen(t, sec)
	pendingIs(t, kr, false)
}

func TestResetForgetsTheKey(t *testing.T) {
	kr := newFakeKeyring()
	s, sec := sealedService(kr, "")
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	_ = kr.Set(keychainService, hashAccount, "left from before keys")
	_ = kr.Set(keychainService, pendingAccount, "1")
	s.Lock()
	// The wipe in this fixture removes nothing, so the sealed value stays
	// and shows whether the key is still in use.
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := sec.Get("srv1", store.SecretPassword); code(err) != apperr.AppLocked {
		t.Errorf("Get after Reset = %v, want APP_LOCKED (key forgotten)", err)
	}
	for _, acc := range []string{keyAccount, hashAccount, pendingAccount} {
		if _, err := kr.Get(keychainService, acc); !errors.Is(err, store.ErrNoSecret) {
			t.Errorf("%s kept after Reset: %v", acc, err)
		}
	}
}

func TestBiometricNeedsOnePasswordUnlockPerRun(t *testing.T) {
	kr := newFakeKeyring()
	bio := fakeBio{available: true, pass: true}
	opts := func() Options {
		return Options{Sealer: store.NewSecrets(kr), ServerIDs: func() ([]string, error) { return nil, nil }}
	}
	s := New(kr, bio, &recorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() error { return nil }, opts())
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	s = New(kr, bio, &recorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() error { return nil }, opts())
	if s.State().Biometric {
		t.Fatal("Touch ID offered before the password was given in this run")
	}
	if err := s.UnlockBiometric(context.Background(), "unlock"); code(err) != apperr.InvalidInput {
		t.Fatalf("Touch ID before the password: %v", err)
	}
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	s.Lock()
	if !s.State().Biometric {
		t.Fatal("Touch ID not offered after a password unlock in this run")
	}
	if err := s.UnlockBiometric(context.Background(), "unlock"); err != nil {
		t.Fatal(err)
	}
}

func TestWrapKeyRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	w, err := wrapKey("correct horse", key)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(w, "argon2id$v=19$m=65536,t=3,p=2$") || strings.Contains(w, "correct") {
		t.Fatalf("wrapped = %q", w)
	}
	if got, err := unwrapKey("correct horse", w); err != nil || !bytes.Equal(got, key) {
		t.Fatalf("unwrap = %x, %v", got, err)
	}
	if _, err := unwrapKey("correct hors", w); !errors.Is(err, errWrongPassword) {
		t.Errorf("wrong password: %v, want errWrongPassword", err)
	}
	if again, _ := wrapKey("correct horse", key); again == w {
		t.Error("two wraps of the same key are equal: no fresh salt or nonce")
	}
	for name, bad := range map[string]string{
		"unknown format": "md5$abc",
		// Parameters are fixed, so a changed item cannot make a check use
		// any memory it likes.
		"other parameters": strings.Replace(w, "m=65536", "m=4194304", 1),
		"bad salt":         strings.Join(append(strings.Split(w, "$")[:3], "!!", strings.Split(w, "$")[4]), "$"),
		"short":            strings.Join(append(strings.Split(w, "$")[:4], "AAAA"), "$"),
	} {
		if _, err := unwrapKey("correct horse", bad); err == nil || errors.Is(err, errWrongPassword) {
			t.Errorf("%s: %v, want a format error", name, err)
		}
	}
}

// A key item holding anything but a 32-byte key is refused: an empty key
// would turn sealing off.
func TestUnwrapRefusesAKeyOfTheWrongLength(t *testing.T) {
	for _, n := range []int{0, 16, 33} {
		w, err := wrapKey("attacker1", make([]byte, n))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := unwrapKey("attacker1", w); err == nil || errors.Is(err, errWrongPassword) {
			t.Errorf("%d-byte key: %v, want a format error", n, err)
		}
	}
}

// failingIDs is a ServerIDs that fails while *fail is true.
func failingIDs(fail *bool) func() ([]string, error) {
	return func() ([]string, error) {
		if *fail {
			return nil, errors.New("server list unreadable")
		}
		return []string{"srv1", "srv2"}, nil
	}
}

func TestUnreadableServerListKeepsSealingPending(t *testing.T) {
	kr := newFakeKeyring()
	legacyLock(t, kr)
	fail := true
	sec := store.NewSecrets(kr)
	s := newServiceWith(kr, Options{Sealer: sec, ServerIDs: failingIDs(&fail)})
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	pendingIs(t, kr, true)
	if _, err := kr.Get(keychainService, hashAccount); err != nil {
		t.Errorf("verifier removed though nothing was sealed: %v", err)
	}

	// The list reads again; the next unlock finishes the job.
	fail = false
	s = newServiceWith(kr, Options{Sealer: store.NewSecrets(kr), ServerIDs: failingIDs(&fail)})
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	pendingIs(t, kr, false)
}

func TestUnreadableServerListStopsDisable(t *testing.T) {
	kr := newFakeKeyring()
	fail := false
	sec := store.NewSecrets(kr)
	s := newServiceWith(kr, Options{Sealer: sec, ServerIDs: failingIDs(&fail)})
	saveSecret(t, sec)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	fail = true
	if err := s.Disable(ownerPassword); err == nil {
		t.Fatal("Disable succeeded with an unreadable server list")
	}
	if !s.State().Enabled {
		t.Error("the lock was turned off")
	}
	if _, err := kr.Get(keychainService, keyAccount); err != nil {
		t.Errorf("the key item is gone: %v", err)
	}
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("password after the failed Disable = %q, %v", got, err)
	}
}

// Two Davish instances over one keychain: B started before A set a lock
// password, so B shows the lock as off. B setting a password must not
// replace the key A sealed the saved passwords under.
func TestFirstSetDoesNotOverwriteAnExistingKey(t *testing.T) {
	kr := newFakeKeyring()
	b, _ := sealedService(kr, "")
	a, secA := sealedService(kr, "")
	saveSecret(t, secA)
	if err := a.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	stored, err := kr.Get(keychainService, keyAccount)
	if err != nil {
		t.Fatal(err)
	}

	if err := b.SetPassword("", "another-owner"); code(err) != apperr.LockWrongPassword {
		t.Fatalf("B's first SetPassword over A's key = %v, want LOCK_WRONG_PASSWORD", err)
	}
	if now, _ := kr.Get(keychainService, keyAccount); now != stored {
		t.Error("B replaced the key item")
	}
	if st := b.State(); !st.Enabled || st.Locked {
		t.Errorf("B's state = %+v, want the lock on and open", st)
	}

	// After a relaunch A's password still opens the saved password.
	s, sec := sealedService(kr, "")
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	if got, err := sec.Get("srv1", store.SecretPassword); err != nil || got != serverSecret {
		t.Errorf("Get after the relaunch = %q, %v", got, err)
	}
	// B read the key back, so A's password now changes it there.
	if err := b.SetPassword(ownerPassword, "another-owner"); err != nil {
		t.Errorf("B changing the password with A's: %v", err)
	}
}

// When the key item cannot be read, a first password is refused rather than
// written over whatever is there.
func TestFirstSetRefusesWhenTheKeyCannotBeRead(t *testing.T) {
	kr := &brokenKeyring{fakeKeyring: newFakeKeyring()}
	s := newServiceWith(kr, Options{})
	kr.down = true
	if err := s.SetPassword("", ownerPassword); code(err) != apperr.KeychainUnavailable {
		t.Fatalf("SetPassword with an unreadable keychain = %v, want KEYCHAIN_UNAVAILABLE", err)
	}
	kr.down = false
	if _, err := kr.Get(keychainService, keyAccount); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("key item written: %v", err)
	}
	pendingIs(t, kr, false)
}

// Two instances both launched with a lock from before keys: once A has moved
// it to a key, B's unlock must not replace that key with one of its own.
func TestMigrationDoesNotOverwriteAnExistingKey(t *testing.T) {
	kr := newFakeKeyring()
	legacyLock(t, kr)
	a, _ := sealedService(kr, "")
	b, _ := sealedService(kr, "")
	if err := a.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	stored, err := kr.Get(keychainService, keyAccount)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Unlock(ownerPassword); err != nil {
		t.Fatalf("B's unlock: %v", err)
	}
	if now, _ := kr.Get(keychainService, keyAccount); now != stored {
		t.Error("B replaced the key item")
	}
	s, sec := sealedService(kr, "")
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	allSecretsSealed(t, kr)
	allSecretsOpen(t, sec)
}

// legacyHash builds a verifier in the format of a lock from before keys,
// with the given parameter part and hash length.
func legacyHash(params string, hashLen int) string {
	salt := bytes.Repeat([]byte{1}, saltLen)
	return "argon2id$" + params + "$" + b64.EncodeToString(salt) + "$" + b64.EncodeToString(make([]byte, hashLen))
}

// noPanic runs f and fails the test if it panics.
func noPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s panicked: %v", name, r)
		}
	}()
	f()
}

// A verifier from before keys was always written with the same parameters;
// any other is refused before argon2 runs.
func TestLegacyVerifierNeedsTheFixedParameters(t *testing.T) {
	for name, h := range map[string]string{
		"no rounds":    legacyHash("v=19$m=65536,t=0,p=2", argonKeyLen),
		"no threads":   legacyHash("v=19$m=65536,t=3,p=0", argonKeyLen),
		"other memory": legacyHash("v=19$m=65537,t=3,p=2", argonKeyLen),
		"other rounds": legacyHash("v=19$m=65536,t=1,p=2", argonKeyLen),
		"short hash":   legacyHash("v=19$m=65536,t=3,p=2", 16),
		"long hash":    legacyHash("v=19$m=65536,t=3,p=2", 64),
	} {
		noPanic(t, name, func() {
			if ok, err := verifyPassword(ownerPassword, h); err == nil || ok {
				t.Errorf("%s: verify = %v, %v; want an error", name, ok, err)
			}
		})
	}
}

func TestLegacyVerifierWithNoRoundsDoesNotOpen(t *testing.T) {
	kr := newFakeKeyring()
	if err := kr.Set(keychainService, hashAccount, legacyHash("v=19$m=65536,t=0,p=2", argonKeyLen)); err != nil {
		t.Fatal(err)
	}
	s, sec := sealedService(kr, "")
	noPanic(t, "Unlock", func() {
		if err := s.Unlock(ownerPassword); err == nil {
			t.Error("Unlock with a verifier of no rounds succeeded")
		}
	})
	if st := s.State(); !st.Locked {
		t.Errorf("state = %+v, want locked", st)
	}
	if _, err := sec.Get("srv1", store.SecretPassword); err == nil {
		t.Error("Get succeeded while locked")
	}
}

// fakeVault is a phone's biometric Keychain: Load hands the key back when
// the face passes.
type fakeVault struct {
	fakeBio
	key   []byte
	gone  bool
	saves int
}

func (v *fakeVault) HasKey() bool { return v.key != nil }

func (v *fakeVault) SaveKey(key []byte) error {
	v.key = bytes.Clone(key)
	v.saves++
	return nil
}

func (v *fakeVault) LoadKey(context.Context, string) ([]byte, error) {
	if v.gone || v.key == nil {
		return nil, ErrVaultGone
	}
	if !v.pass {
		return nil, errors.New("cancelled")
	}
	return bytes.Clone(v.key), nil
}

func (v *fakeVault) DeleteKey() error {
	v.key = nil
	return nil
}

func newVaultService(kr *fakeKeyring, v *fakeVault) *Service {
	return New(kr, v, &recorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() error { return nil },
		Options{Sealer: store.NewSecrets(kr), ServerIDs: func() ([]string, error) { return nil, nil }})
}

func TestVaultOpensAfterARelaunch(t *testing.T) {
	kr := newFakeKeyring()
	v := &fakeVault{fakeBio: fakeBio{available: true, pass: true}}
	s := newVaultService(kr, v)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if v.key == nil || len(v.key) != dataKeyLen {
		t.Fatalf("key not kept for Face ID: %d bytes", len(v.key))
	}
	// A relaunch: the key is no longer in memory, the vault still has it.
	s = newVaultService(kr, v)
	if st := s.State(); !st.Locked || !st.Biometric {
		t.Fatalf("Face ID not offered after a relaunch: %+v", st)
	}
	v.pass = false
	if err := s.UnlockBiometric(context.Background(), "unlock"); code(err) != apperr.LockBiometricFailed {
		t.Fatalf("cancelled Face ID: %v", err)
	}
	if !s.State().Locked || v.key == nil {
		t.Fatal("a cancel opened the app or dropped the key")
	}
	v.pass = true
	if err := s.UnlockBiometric(context.Background(), "unlock"); err != nil {
		t.Fatal(err)
	}
	if s.State().Locked {
		t.Fatal("still locked")
	}
	// The key from the vault is the data key: it opens what the password does.
	want, err := s.checkPassword(ownerPassword)
	if err != nil || !bytes.Equal(want, s.key) {
		t.Fatalf("vault key differs from the password's: %v", err)
	}
}

func TestVaultGoneFallsBackToThePassword(t *testing.T) {
	kr := newFakeKeyring()
	v := &fakeVault{fakeBio: fakeBio{available: true, pass: true}}
	s := newVaultService(kr, v)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	s = newVaultService(kr, v)
	v.gone = true // a new face was enrolled
	if err := s.UnlockBiometric(context.Background(), "unlock"); code(err) != apperr.LockBiometricFailed {
		t.Fatalf("gone key: %v", err)
	}
	if st := s.State(); !st.Locked || st.Biometric {
		t.Fatalf("after the key went: %+v", st)
	}
	v.gone = false
	if err := s.Unlock(ownerPassword); err != nil {
		t.Fatal(err)
	}
	if v.key == nil {
		t.Fatal("a password unlock did not keep the key again")
	}
}

func TestVaultKeyOfAnotherLockIsRefused(t *testing.T) {
	kr := newFakeKeyring()
	v := &fakeVault{fakeBio: fakeBio{available: true, pass: true}}
	s := newVaultService(kr, v)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	v.key = bytes.Repeat([]byte{9}, dataKeyLen) // swapped in the Keychain
	s = newVaultService(kr, v)
	if err := s.UnlockBiometric(context.Background(), "unlock"); code(err) != apperr.LockBiometricFailed {
		t.Fatalf("foreign key: %v", err)
	}
	if !s.State().Locked || v.key != nil {
		t.Fatal("a foreign key opened the app or stayed")
	}
}

func TestVaultClearedWhenTheLockGoes(t *testing.T) {
	kr := newFakeKeyring()
	v := &fakeVault{fakeBio: fakeBio{available: true, pass: true}}
	s := newVaultService(kr, v)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if err := s.Disable(ownerPassword); err != nil {
		t.Fatal(err)
	}
	if v.key != nil {
		t.Fatal("Disable left the key in the vault")
	}
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset(); err != nil {
		t.Fatal(err)
	}
	if v.key != nil {
		t.Fatal("Reset left the key in the vault")
	}
	// A key left by an earlier install, with no lock set, is dropped at launch.
	v.key = bytes.Repeat([]byte{3}, dataKeyLen)
	s = newVaultService(newFakeKeyring(), v)
	if v.key != nil || s.State().Biometric {
		t.Fatal("a stale key survived a launch with no lock")
	}
}

func TestVaultChangeKeepsTheKey(t *testing.T) {
	kr := newFakeKeyring()
	v := &fakeVault{fakeBio: fakeBio{available: true, pass: true}}
	s := newVaultService(kr, v)
	if err := s.SetPassword("", ownerPassword); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPassword(ownerPassword, "another password"); err != nil {
		t.Fatal(err)
	}
	s = newVaultService(kr, v)
	if err := s.UnlockBiometric(context.Background(), "unlock"); err != nil {
		t.Fatalf("Face ID after a password change: %v", err)
	}
}

// fakeShyVault is iOS's Keychain answering HasKey with "no" for an item that
// needs Face ID: the key is still there and LoadKey reads it.
type fakeShyVault struct{ fakeVault }

func (v *fakeShyVault) HasKey() bool { return false }

func TestVaultOpensAfterARelaunchWhenHasKeyIsUnsure(t *testing.T) {
	kr := newFakeKeyring()
	v := &fakeShyVault{fakeVault{fakeBio: fakeBio{available: true, pass: true}}}
	s := New(kr, v, &recorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() error { return nil },
		Options{Sealer: store.NewSecrets(kr), ServerIDs: func() ([]string, error) { return nil, nil }})
	if err := s.SetPassword("", "correct horse"); err != nil {
		t.Fatal(err)
	}
	if v.saves != 1 {
		t.Fatalf("saves = %d, want 1", v.saves)
	}
	// The phone closed the app: a new service, nothing in memory.
	s2 := New(kr, v, &recorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), func() error { return nil },
		Options{Sealer: store.NewSecrets(kr), ServerIDs: func() ([]string, error) { return nil, nil }})
	if st := s2.State(); !st.Locked || !st.Biometric {
		t.Fatalf("state after relaunch = %+v, want locked with Face ID", st)
	}
	if err := s2.UnlockBiometric(context.Background(), "unlock"); err != nil {
		t.Fatalf("UnlockBiometric: %v", err)
	}
	if st := s2.State(); st.Locked {
		t.Fatalf("still locked after Face ID: %+v", st)
	}
}
