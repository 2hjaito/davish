package store

import (
	"errors"
	"fmt"
	"sync"

	"github.com/zalando/go-keyring"

	"davish/internal/apperr"
	"davish/internal/profile"
)

// SecretKind names what a secret unlocks.
type SecretKind string

// Secrets a server can have.
const (
	SecretPassword   SecretKind = "password"
	SecretPassphrase SecretKind = "passphrase"
	// SecretMongo is the connection string of the server's MongoDB, when it
	// needs a login (ADR 0017).
	SecretMongo SecretKind = "mongo"
	// SecretAccessKey is the private key this device made for a Davish
	// Access login, and SecretAccessCert the certificate the server's owner
	// signed for it (ADR 0051). The key never leaves this device.
	SecretAccessKey  SecretKind = "access-key"
	SecretAccessCert SecretKind = "access-cert"
)

var secretKinds = []SecretKind{SecretPassword, SecretPassphrase, SecretMongo, SecretAccessKey, SecretAccessCert}

// keychainService groups every Davish entry in the OS keychain.
const keychainService = "davish"

// ErrNoSecret means the keychain holds no secret of that kind for the server.
var ErrNoSecret = errors.New("secret not found")

// Keyring is the OS keychain. OSKeyring is the real one; tests use a fake so
// they never touch the developer's keychain.
type Keyring interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

// OSKeyring stores secrets in the macOS Keychain, Windows Credential
// Manager or the Secret Service on Linux. Under DAVISH_PROFILE every service
// name gets the profile's suffix, so a second copy of Davish keeps its own
// entries (internal/profile).
type OSKeyring struct{}

// Set stores secret.
func (OSKeyring) Set(service, user, secret string) error {
	return keyring.Set(profile.Suffix(service), user, secret)
}

// Get returns the stored secret or ErrNoSecret.
func (OSKeyring) Get(service, user string) (string, error) {
	s, err := keyring.Get(profile.Suffix(service), user)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoSecret
	}
	return s, err
}

// Delete removes the secret; a missing one is ErrNoSecret.
func (OSKeyring) Delete(service, user string) error {
	err := keyring.Delete(profile.Suffix(service), user)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrNoSecret
	}
	return err
}

// Secrets keeps server passwords and key passphrases in a Keyring under the
// key "davish:<serverID>:<kind>". Secret values never appear in errors.
type Secrets struct {
	kr Keyring

	mu  sync.RWMutex
	key []byte // data key that seals secrets; nil while none is set
}

// NewSecrets wraps kr.
func NewSecrets(kr Keyring) *Secrets {
	return &Secrets{kr: kr}
}

func account(serverID string, kind SecretKind) string {
	return serverID + ":" + string(kind)
}

func checkKind(kind SecretKind) error {
	for _, k := range secretKinds {
		if k == kind {
			return nil
		}
	}
	return apperr.New(apperr.InvalidInput, "unknown secret kind")
}

// Set stores the secret, replacing any previous one.
func (s *Secrets) Set(serverID string, kind SecretKind, value string) error {
	if err := checkKind(kind); err != nil {
		return err
	}
	if value == "" {
		return apperr.New(apperr.InvalidInput, "secret must not be empty")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.putLocked(s.key, serverID, kind, value)
}

// Get returns the secret, or ErrNoSecret.
func (s *Secrets) Get(serverID string, kind SecretKind) (string, error) {
	if err := checkKind(kind); err != nil {
		return "", err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getLocked(serverID, kind)
}

// Has reports whether a secret is stored, for the UI's hasSecret flag.
func (s *Secrets) Has(serverID string, kind SecretKind) (bool, error) {
	if err := checkKind(kind); err != nil {
		return false, err
	}
	// A sealed value counts as present without being opened, so the server
	// list works while the app is locked.
	_, err := s.kr.Get(keychainService, account(serverID, kind))
	if errors.Is(err, ErrNoSecret) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Wrap(apperr.KeychainUnavailable, "cannot read the keychain", err)
	}
	return true, nil
}

// Saved reports whether a password and a passphrase are stored for the
// server, for the server list. A keychain that cannot be read (a Linux
// desktop without a Secret Service) counts as holding neither, so the list
// still loads and key or agent logins still connect; err (from Get, so
// KEYCHAIN_UNAVAILABLE) says why, for the log. Only a login that needs the
// secret then fails, on Get.
func (s *Secrets) Saved(serverID string) (password, passphrase bool, err error) {
	password, err = s.Has(serverID, SecretPassword)
	if err != nil {
		return false, false, err
	}
	passphrase, err = s.Has(serverID, SecretPassphrase)
	if err != nil {
		return false, false, err
	}
	return password, passphrase, nil
}

// Delete removes one kind of secret; a missing one is not an error.
func (s *Secrets) Delete(serverID string, kind SecretKind) error {
	if err := checkKind(kind); err != nil {
		return err
	}
	err := s.kr.Delete(keychainService, account(serverID, kind))
	if err != nil && !errors.Is(err, ErrNoSecret) {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot remove the secret from the keychain", err)
	}
	return nil
}

// Reachable reports whether the keychain answers at all. On a Linux desktop
// without a Secret Service (i3, sway, a headless box) it does not: nothing
// was ever saved there, so there is nothing to remove either (#376).
func (s *Secrets) Reachable() bool {
	_, err := s.kr.Get(keychainService, "davish-reachable")
	return err == nil || errors.Is(err, ErrNoSecret)
}

// Forget removes every saved secret of a server that is gone. A keychain
// that does not answer at all held none of them, so that is no error; one
// that answers and fails to remove one is.
func (s *Secrets) Forget(serverID string) error {
	err := s.DeleteAll(serverID)
	if err != nil && !s.Reachable() {
		return nil
	}
	return err
}

// DeleteAll removes every kind of secret stored for the server.
func (s *Secrets) DeleteAll(serverID string) error {
	var errs []error
	for _, kind := range secretKinds {
		err := s.kr.Delete(keychainService, account(serverID, kind))
		if err != nil && !errors.Is(err, ErrNoSecret) {
			errs = append(errs, fmt.Errorf("delete %s: %w", kind, err))
		}
	}
	if len(errs) > 0 {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot remove secrets from the keychain", errors.Join(errs...))
	}
	return nil
}
