// Package lock keeps Davish locked behind Touch ID or a password of its
// own while the user is away (.claude/docs/adr/0007-app-lock.md). It guards
// the app's own UI and bindings, and the saved server passwords: those are
// sealed under a data key that only the lock password unwraps. SSH
// sessions, log streams and transfers keep running while locked.
package lock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/events"
	"davish/internal/store"
)

// Keychain accounts under the "davish" service; server secrets use
// "<serverID>:<kind>", so these never collide with them.
const (
	keychainService = "davish"
	// keyAccount holds the data key, wrapped under the lock password.
	keyAccount = "app-lock:key"
	// hashAccount is the verifier of a lock set before keys; it is only
	// read to move that lock to a key.
	hashAccount = "app-lock:hash"
	// pendingAccount exists while saved passwords may still be plain under
	// a lock that is on: written before sealing, removed once every one is
	// sealed. A password unlock seals again while it is there.
	pendingAccount  = "app-lock:pending"
	failuresAccount = "app-lock:failures"
	// vaultIDAccount names the data key the KeyVault holds (a hash of it),
	// so a key left there by an earlier lock is never used for this one.
	vaultIDAccount = "app-lock:vault-id"
)

// MinPasswordLen is the shortest lock password accepted.
const MinPasswordLen = 6

// Wrong passwords allowed before each further one makes the next wait,
// starting at firstWait and doubling up to maxWait.
const (
	freeAttempts = 5
	firstWait    = 30 * time.Second
	maxWait      = time.Hour
)

// wakeTick is how often the clocks are compared to notice sleep.
const wakeTick = 5 * time.Second

// Keyring is where the wrapped key and the failure count live; Get
// returns store.ErrNoSecret for a missing entry.
type Keyring interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

// Biometric is the OS fingerprint check: Touch ID on macOS, none elsewhere.
type Biometric interface {
	Available() bool
	Authenticate(ctx context.Context, reason string) error
}

// KeyVault keeps the data key where only a biometric check reads it back
// (ADR 0055): the phone's Keychain or Keystore. A Biometric that is also a
// KeyVault opens the app after a relaunch, when the key is not in memory.
type KeyVault interface {
	// HasKey tells that a key is stored, without asking the person.
	HasKey() bool
	// SaveKey stores key, replacing one stored before; it asks no one.
	SaveKey(key []byte) error
	// LoadKey shows the OS's biometric sheet and returns the key once the
	// person passes. ErrVaultGone means the key is no longer there (the
	// enrolled faces or fingers changed); any other error is a cancel.
	LoadKey(ctx context.Context, reason string) ([]byte, error)
	// DeleteKey removes the stored key; none stored is no error.
	DeleteKey() error
}

// ErrVaultGone is the KeyVault's key gone or no longer readable.
var ErrVaultGone = errors.New("lock: the biometric key is gone")

// Sealer seals the saved server passwords under the data key
// (store.Secrets).
type Sealer interface {
	// UseKey sets the 32-byte data key; nil forgets it.
	UseKey(key []byte)
	// Reseal rewrites every secret of the servers under key to (nil writes
	// them plain) and then uses it. It skips a sealed value the current key
	// cannot open; on a keychain error it stops and keeps the current key.
	Reseal(serverIDs []string, to []byte) error
}

// noSealer stands in for a nil Options.Sealer: the lock then guards the UI
// only.
type noSealer struct{}

func (noSealer) UseKey([]byte)                 {}
func (noSealer) Reseal([]string, []byte) error { return nil }

// Emitter sends lock:state to the frontend.
type Emitter interface {
	Emit(name string, payload any)
}

// State is the lock:state payload and what LockState returns.
type State struct {
	// Enabled is true once a lock password is set.
	Enabled bool `json:"enabled"`
	Locked  bool `json:"locked"`
	// Biometric tells whether Touch ID can unlock: only once the password
	// has opened the data key in this run.
	Biometric bool `json:"biometric"`
	// RetryAt is when a password may be tried again, Unix ms; 0 means now.
	RetryAt int64 `json:"retryAt"`
}

// Options are the parts tests replace.
type Options struct {
	// Now is the clock for attempt delays; time.Now when nil.
	Now func() time.Time
	// EndSessions closes every SSH session, terminal, tunnel and Browser
	// proxy; Reset runs it before it unlocks. Nil when there is nothing to end.
	EndSessions func()
	// MarkerPath is a file that exists while a lock password is set. When
	// the keychain cannot be read at launch, it tells a lock that is on from
	// no lock at all, so a broken keychain does not open a locked Davish.
	// Empty keeps no marker.
	MarkerPath string
	// Sealer seals the saved server passwords under the data key. Nil seals
	// nothing.
	Sealer Sealer
	// ServerIDs lists the saved servers, whose secrets Sealer reseals. It
	// runs with the Service's mutex held, so it must not call back into it. An error stops sealing
	// and unsealing: nothing is skipped as if there were no servers.
	ServerIDs func() ([]string, error)
}

// Service owns the lock state.
type Service struct {
	kr  Keyring
	bio Biometric
	// vault is bio as a KeyVault, nil when it is not one (the desktop).
	vault KeyVault
	emit  Emitter
	log   *slog.Logger
	// wipe removes every server secret Davish stored; Reset runs it first.
	wipe        func() error
	endSessions func()
	marker      string
	now         func() time.Time
	sealer      Sealer
	serverIDs   func() ([]string, error)

	// mu guards the fields below.
	mu       sync.Mutex
	enabled  bool
	locked   bool
	failures int
	retryAt  time.Time
	// wrapped is the data key wrapped under the lock password, read once at
	// launch (or when the password is set) and kept here: reading the
	// keychain entry again on each attempt would let anyone who can swap it
	// open the app with a password of their own. Empty when the keychain
	// could not be read, or for a lock set before keys.
	wrapped string
	// legacy is the verifier of a lock set before keys while its keychain
	// item is there. It is checked only when there is no wrapped key, and
	// removed once every saved password is sealed.
	legacy string
	// pending is true while app-lock:pending is there: sealing the saved
	// passwords has not finished, and the next password unlock runs it again.
	pending bool
	// key is the data key. It is in memory from the first password unlock
	// of the run (or from setting the password) until the lock is turned
	// off or reset; locking keeps it.
	key []byte
	// vaulted is true while the vault holds this lock's data key.
	vaulted bool

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New reads whether a lock password is set; if so the app starts locked
// and the saved passwords stay sealed until it is given. If the keychain
// cannot be read but the marker says a password was set, it starts locked
// too, and can be opened once the keychain answers (or by Reset).
func New(kr Keyring, bio Biometric, emit Emitter, log *slog.Logger, wipe func() error, opts Options) *Service {
	s := &Service{kr: kr, bio: bio, emit: emit, log: log, wipe: wipe, now: opts.Now,
		endSessions: opts.EndSessions, marker: opts.MarkerPath, sealer: opts.Sealer, serverIDs: opts.ServerIDs}
	if s.now == nil {
		s.now = time.Now
	}
	if s.sealer == nil {
		s.sealer = noSealer{}
	}
	if s.serverIDs == nil {
		s.serverIDs = func() ([]string, error) { return nil, nil }
	}
	switch err := s.readLock(); {
	case err != nil:
		log.Warn("cannot read the lock password", "op", "lock", "err", err)
		if s.marked() {
			s.enabled, s.locked = true, true
		}
	case s.wrapped != "" || s.legacy != "":
		s.enabled, s.locked = true, true
		s.mark(true)
	case s.marked():
		// Without the key the saved passwords stay sealed, so there is
		// nothing to guard; the marker would only lock out a later launch.
		log.Warn("the lock password is gone from the keychain", "op", "lock")
		s.mark(false)
	}
	if v, err := kr.Get(keychainService, failuresAccount); err == nil {
		s.failures, s.retryAt = parseFailures(v)
	}
	if v, ok := bio.(KeyVault); ok {
		s.vault = v
		// The name of the vault's key, kept with the lock's other items,
		// says Face ID can open this lock: asking the vault itself is not
		// reliable on iOS, whose Keychain may answer an item that needs
		// Face ID with an error rather than "there". Should the key turn
		// out to be gone, LoadKey says so and the password takes over.
		// A key with no name (an earlier install, a lock since turned
		// off) is dropped.
		if _, ok, err := s.item(vaultIDAccount); s.enabled && ok && err == nil {
			s.vaulted = true
		} else if s.vault.HasKey() {
			s.dropVault()
		}
	}
	return s
}

// saveVault stores key in the vault, once per lock, when the phone has a
// biometric check. A failure only leaves Face ID to this run; mu must be
// held.
func (s *Service) saveVault(key []byte) {
	if s.vault == nil || s.vaulted || key == nil || !s.bio.Available() {
		return
	}
	err := s.vault.SaveKey(key)
	if err == nil {
		err = s.kr.Set(keychainService, vaultIDAccount, vaultID(key))
	}
	if err != nil {
		s.log.Warn("cannot keep the lock key for Face ID after a relaunch", "op", "lock", "err", err)
		s.dropVault()
		return
	}
	s.vaulted = true
}

// dropVault removes the vault's key and its name; mu must be held (or s not
// shared yet).
func (s *Service) dropVault() {
	s.vaulted = false
	if s.vault == nil {
		return
	}
	if err := s.vault.DeleteKey(); err != nil {
		s.log.Warn("cannot remove the lock key kept for Face ID", "op", "lock", "err", err)
	}
	if err := s.remove(vaultIDAccount); err != nil {
		s.log.Warn("cannot remove the name of the lock key kept for Face ID", "op", "lock", "err", err)
	}
}

// vaultID names key without revealing it.
func vaultID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:16])
}

// readLock reads the wrapped key, a verifier left from before keys and
// whether sealing is still pending.
func (s *Service) readLock() error {
	wrapped, _, err := s.item(keyAccount)
	if err != nil {
		return err
	}
	legacy, _, err := s.item(hashAccount)
	if err != nil {
		return err
	}
	_, pending, err := s.item(pendingAccount)
	if err != nil {
		return err
	}
	s.wrapped, s.legacy, s.pending = wrapped, legacy, pending
	return nil
}

// item reads a lock item from the keychain; ok is false for a missing one.
func (s *Service) item(account string) (v string, ok bool, err error) {
	v, err = s.kr.Get(keychainService, account)
	if errors.Is(err, store.ErrNoSecret) {
		return "", false, nil
	}
	return v, err == nil, err
}

// remove deletes a lock item from the keychain; a missing one is fine.
func (s *Service) remove(account string) error {
	if err := s.kr.Delete(keychainService, account); err != nil && !errors.Is(err, store.ErrNoSecret) {
		return err
	}
	return nil
}

// markPending writes app-lock:pending before sealing starts; mu must be
// held.
func (s *Service) markPending() error {
	if err := s.kr.Set(keychainService, pendingAccount, "1"); err != nil {
		return err
	}
	s.pending = true
	return nil
}

// marked tells whether the marker file exists.
func (s *Service) marked() bool {
	if s.marker == "" {
		return false
	}
	_, err := os.Stat(s.marker)
	return err == nil
}

// mark creates (empty) or removes the marker file.
func (s *Service) mark(on bool) {
	if s.marker == "" {
		return
	}
	var err error
	if on {
		err = os.WriteFile(s.marker, nil, 0o600)
	} else if err = os.Remove(s.marker); errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		s.log.Warn("cannot update the lock marker", "op", "lock", "err", err)
	}
}

// Watch locks the app whenever the machine wakes from sleep, until ctx
// ends or Close.
func (s *Service) Watch(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		watchSleep(ctx, wakeTick, s.Lock)
	}()
}

// Close stops Watch.
func (s *Service) Close() {
	if s.cancel != nil {
		s.cancel()
	}
	s.wg.Wait()
}

// State returns the current state.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

func (s *Service) stateLocked() State {
	st := State{Enabled: s.enabled, Locked: s.locked, Biometric: s.enabled && (s.key != nil || s.vaulted) && s.bio.Available()}
	if s.retryAt.After(s.now()) {
		st.RetryAt = s.retryAt.UnixMilli()
	}
	return st
}

// Check is the gate in front of every binding that reaches a server or a
// secret: it fails with APP_LOCKED while locked.
func (s *Service) Check() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return apperr.New(apperr.AppLocked, "Davish is locked")
	}
	return nil
}

// Lock locks the app if a password is set. The data key stays in memory:
// sessions keep running, and Touch ID can open the app again.
func (s *Service) Lock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled || s.locked {
		return
	}
	s.locked = true
	s.publish()
}

// Unlock opens the app with the lock password and hands the data key it
// unwraps to the Sealer. A lock set before keys is moved to a key here; if
// sealing the saved passwords fails part way, the app still opens with the
// key in use and the next unlock finishes the job.
func (s *Service) Unlock(password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.locked {
		return nil
	}
	key, err := s.checkPassword(password)
	if err != nil {
		return err
	}
	if key == nil {
		key = s.migrate(password)
	}
	if key != nil && (s.legacy != "" || s.pending) {
		if err := s.sealAll(key); err != nil {
			s.log.Warn("cannot seal every saved password yet, the next unlock tries again", "op", "lock", "err", err)
		}
	}
	s.useKey(key)
	s.saveVault(key)
	s.locked = false
	s.publish()
	return nil
}

// migrate moves a lock set before keys to a key: a new data key, wrapped
// under password, is stored. It returns nil if that fails; the app then
// opens as it did before keys, and the next unlock tries again. A key
// already in the keychain, which another Davish moved the lock to, is kept:
// the saved passwords are sealed under it, and the next launch reads it. mu
// must be held.
func (s *Service) migrate(password string) []byte {
	if _, ok, err := s.item(keyAccount); err != nil || ok {
		s.log.Warn("the lock password already has a key or the keychain cannot be read, not moving it", "op", "lock", "err", err)
		return nil
	}
	key, err := newDataKey()
	var wrapped string
	if err == nil {
		wrapped, err = wrapKey(password, key)
	}
	if err == nil {
		err = s.markPending()
	}
	if err == nil {
		err = s.kr.Set(keychainService, keyAccount, wrapped)
	}
	if err != nil {
		s.log.Warn("cannot move the lock password to a key, the next unlock tries again", "op", "lock", "err", err)
		return nil
	}
	s.wrapped = wrapped
	return key
}

// sealAll seals every saved password under key, then removes what says
// sealing is still due: app-lock:pending and a verifier left from before
// keys. Plain values read plain, values already sealed under key open and
// values under a lost key are skipped, so running it again after a failure
// finishes the job. The caller then calls useKey(key) whatever the result,
// so every value written so far opens. mu must be held.
func (s *Service) sealAll(key []byte) error {
	s.sealer.UseKey(key)
	ids, err := s.serverIDs()
	if err != nil {
		return err
	}
	if err := s.sealer.Reseal(ids, key); err != nil {
		return err
	}
	// Every password is sealed. An item that cannot be removed only makes
	// the next unlock seal again.
	if s.pending {
		if err := s.remove(pendingAccount); err != nil {
			s.log.Warn("cannot remove a lock item, the next unlock tries again", "op", "lock", "err", err)
			return nil
		}
		s.pending = false
	}
	if s.legacy != "" {
		if err := s.remove(hashAccount); err != nil {
			s.log.Warn("cannot remove the old lock password, the next unlock tries again", "op", "lock", "err", err)
			return nil
		}
		s.legacy = ""
	}
	return nil
}

// useKey keeps key in memory and hands it to the Sealer; nil forgets it.
// mu must be held.
func (s *Service) useKey(key []byte) {
	if key == nil {
		clear(s.key)
	}
	s.key = key
	s.sealer.UseKey(key)
}

// UnlockBiometric opens the app with Touch ID. The prompt is shown by the
// OS and may take as long as the user does, so mu is not held meanwhile.
// Without the data key in memory (a phone app opened again), the key comes
// from the vault, which shows the prompt itself.
func (s *Service) UnlockBiometric(ctx context.Context, reason string) error {
	if !s.State().Biometric {
		return apperr.New(apperr.InvalidInput, "no biometric unlock on this machine")
	}
	s.mu.Lock()
	cold := s.key == nil
	s.mu.Unlock()
	if cold {
		return s.unlockFromVault(ctx, reason)
	}
	if err := s.bio.Authenticate(ctx, reason); err != nil {
		return apperr.Wrap(apperr.LockBiometricFailed, "biometric check did not pass", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearFailures()
	if s.locked {
		s.locked = false
		s.publish()
	}
	return nil
}

// unlockFromVault reads the data key back from the vault and opens the app
// with it, as a password unlock would.
func (s *Service) unlockFromVault(ctx context.Context, reason string) error {
	key, err := s.vault.LoadKey(ctx, reason)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && len(key) != dataKeyLen {
		err = ErrVaultGone
	}
	if err == nil {
		if id, ok, rerr := s.item(vaultIDAccount); rerr != nil || !ok || id != vaultID(key) {
			err = ErrVaultGone
		}
	}
	if err != nil {
		clear(key)
		if errors.Is(err, ErrVaultGone) {
			s.dropVault()
			s.publish()
		}
		return apperr.Wrap(apperr.LockBiometricFailed, "biometric check did not pass", err)
	}
	if s.key == nil {
		s.useKey(key)
	} else {
		clear(key)
	}
	s.clearFailures()
	if s.locked {
		s.locked = false
		s.publish()
	}
	return nil
}

// SetPassword sets the lock password, or changes it given the current one.
// It turns the lock on but does not lock right away. The first password
// makes a new data key, stores it wrapped and seals the saved passwords
// under it; if sealing fails part way the lock is still on, every password
// still opens, the error is returned and the next unlock finishes the job.
// A change only wraps the same key under the new password.
func (s *Service) SetPassword(current, next string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return apperr.New(apperr.AppLocked, "Davish is locked")
	}
	if len([]rune(next)) < MinPasswordLen {
		return apperr.New(apperr.InvalidInput, "lock password too short")
	}
	var key []byte
	if s.enabled {
		var err error
		if key, err = s.checkPassword(current); err != nil {
			return err
		}
	}
	// No key yet: no lock, or one from before keys that could not move.
	first := key == nil
	if first {
		if err := s.noKeyStored(); err != nil {
			return err
		}
		var err error
		if key, err = newDataKey(); err != nil {
			return apperr.Wrap(apperr.Internal, "cannot make the lock key", err)
		}
	}
	wrapped, err := wrapKey(next, key)
	if err != nil {
		return apperr.Wrap(apperr.Internal, "cannot wrap the lock key", err)
	}
	if first {
		// Before the key, so a lock that is on keeps this signal until
		// every saved password is sealed.
		if err := s.markPending(); err != nil {
			return apperr.Wrap(apperr.KeychainUnavailable, "cannot save the lock password", err)
		}
	}
	if err := s.kr.Set(keychainService, keyAccount, wrapped); err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot save the lock password", err)
	}
	s.wrapped, s.enabled = wrapped, true
	s.mark(true)
	var sealErr error
	if first {
		sealErr = s.sealAll(key)
		s.dropVault()
	}
	s.useKey(key)
	s.saveVault(key)
	s.publish()
	if sealErr != nil {
		s.log.Warn("cannot seal every saved password", "op", "lock", "err", sealErr)
		return sealErr
	}
	return nil
}

// noKeyStored checks that the keychain holds no key before a first one is
// written. Another Davish, or a launch that could not read the keychain, may
// have set a lock password this run does not know of, and the saved
// passwords are sealed under its key. If one is there, the lock is read back
// so it shows as on, and the new password is refused. mu must be held.
func (s *Service) noKeyStored() error {
	_, ok, err := s.item(keyAccount)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot read the lock password", err)
	}
	if !ok {
		return nil
	}
	if err := s.readLock(); err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot read the lock password", err)
	}
	if s.wrapped != "" || s.legacy != "" {
		s.enabled = true
		s.mark(true)
		s.publish()
	}
	return apperr.New(apperr.LockWrongPassword, "a lock password is already set")
}

// Disable turns the lock off given the current password: the saved
// passwords are written back plain, then the key is removed. If either
// fails the lock stays on with its key in use, so every password still
// opens, and the next password unlock seals them again.
func (s *Service) Disable(current string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return apperr.New(apperr.AppLocked, "Davish is locked")
	}
	if !s.enabled {
		return nil
	}
	key, err := s.checkPassword(current)
	if err != nil {
		return err
	}
	s.sealer.UseKey(key)
	ids, err := s.serverIDs()
	if err != nil {
		s.useKey(key)
		return err
	}
	// Before any password is written back plain, so a failure part way
	// leaves the signal for the next unlock to seal them again; forget
	// removes it.
	if err := s.markPending(); err != nil {
		s.useKey(key)
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot turn the lock off", err)
	}
	if err := s.sealer.Reseal(ids, nil); err != nil {
		s.useKey(key)
		return err
	}
	if err := s.forget(); err != nil {
		s.useKey(key)
		return err
	}
	s.publish()
	return nil
}

// Reset is "forgot the password": it ends every session, removes every
// server secret Davish stored, then the lock password and its key (also
// from memory), and unlocks. Whoever resets gets into Davish but not into a
// server without its password, and not into a shell, tunnel or Browser
// proxy that was open when it was locked: those are closed first.
func (s *Service) Reset() error {
	// Without mu: closing sessions publishes events, and a listener may ask
	// the lock for its state.
	if s.endSessions != nil {
		s.endSessions()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.wipe(); err != nil {
		return err
	}
	if err := s.forget(); err != nil {
		return err
	}
	s.locked = false
	s.publish()
	s.log.Info("lock reset, sessions ended and server secrets removed", "op", "lock")
	return nil
}

// forget removes the lock password, its key (from the keychain and from
// memory), the pending signal and the failure count; mu must be held. The
// key goes last, so the lock stays on if anything fails.
func (s *Service) forget() error {
	for _, account := range []string{hashAccount, pendingAccount, keyAccount} {
		if err := s.remove(account); err != nil {
			return apperr.Wrap(apperr.KeychainUnavailable, "cannot remove the lock password", err)
		}
	}
	s.wrapped, s.legacy, s.pending, s.enabled = "", "", false, false
	s.dropVault()
	s.useKey(nil)
	s.mark(false)
	s.clearFailures()
	return nil
}

// checkPassword verifies password and returns the data key it unwraps, or
// nil for a lock set before keys, counting failures and making them wait
// after freeAttempts; mu must be held.
func (s *Service) checkPassword(password string) ([]byte, error) {
	now := s.now()
	if s.retryAt.After(now) {
		return nil, apperr.New(apperr.LockTooManyAttempts, "too many wrong passwords, wait before trying again")
	}
	if s.wrapped == "" && s.legacy == "" {
		// The keychain could not be read at launch; read it now.
		if err := s.readLock(); err != nil {
			return nil, apperr.Wrap(apperr.KeychainUnavailable, "cannot read the lock password", err)
		}
		if s.wrapped == "" && s.legacy == "" {
			return nil, apperr.New(apperr.KeychainUnavailable, "the lock password is gone from the keychain: use Forgot password")
		}
	}
	key, err := s.open(password)
	if err == nil {
		s.clearFailures()
		return key, nil
	}
	if !errors.Is(err, errWrongPassword) {
		return nil, apperr.Wrap(apperr.Internal, "cannot check the lock password", err)
	}
	s.failures++
	if s.failures >= freeAttempts {
		s.retryAt = now.Add(waitAfter(s.failures))
	}
	s.saveFailures()
	s.publish()
	s.log.Info("wrong lock password", "op", "lock", "failures", s.failures)
	return nil, apperr.New(apperr.LockWrongPassword, "wrong lock password")
}

// open unwraps the data key with password. For a lock set before keys it
// checks password against the verifier instead and returns no key.
func (s *Service) open(password string) ([]byte, error) {
	if s.wrapped != "" {
		return unwrapKey(password, s.wrapped)
	}
	ok, err := verifyPassword(password, s.legacy)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errWrongPassword
	}
	return nil, nil
}

// waitAfter is the delay after the given number of wrong passwords.
func waitAfter(failures int) time.Duration {
	d := firstWait
	for i := freeAttempts; i < failures && d < maxWait; i++ {
		d *= 2
	}
	return min(d, maxWait)
}

func (s *Service) clearFailures() {
	if s.failures == 0 && s.retryAt.IsZero() {
		return
	}
	s.failures, s.retryAt = 0, time.Time{}
	if err := s.kr.Delete(keychainService, failuresAccount); err != nil && !errors.Is(err, store.ErrNoSecret) {
		s.log.Warn("cannot clear lock failures", "op", "lock", "err", err)
	}
}

// saveFailures keeps the count across restarts, so quitting does not
// reset the wait.
func (s *Service) saveFailures() {
	v := fmt.Sprintf("%d:%d", s.failures, s.retryAt.UnixMilli())
	if err := s.kr.Set(keychainService, failuresAccount, v); err != nil {
		s.log.Warn("cannot save lock failures", "op", "lock", "err", err)
	}
}

func parseFailures(v string) (int, time.Time) {
	n, at, ok := strings.Cut(v, ":")
	if !ok {
		return 0, time.Time{}
	}
	count, err1 := strconv.Atoi(n)
	ms, err2 := strconv.ParseInt(at, 10, 64)
	if err1 != nil || err2 != nil || count < 0 {
		return 0, time.Time{}
	}
	var retry time.Time
	if ms > 0 {
		retry = time.UnixMilli(ms)
	}
	return count, retry
}

// publish sends the state; mu must be held.
func (s *Service) publish() {
	s.emit.Emit(events.LockState, s.stateLocked())
}
