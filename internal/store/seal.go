package store

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"

	"golang.org/x/crypto/chacha20poly1305"

	"davish/internal/apperr"
)

// sealedPrefix marks a keychain value sealed under the data key.
const sealedPrefix = "davish-sealed:v1:"

// seal encrypts plain under key (XChaCha20-Poly1305, random nonce) and binds
// it to account, so a sealed value copied to another account does not open.
func seal(key []byte, account, plain string) (string, error) {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plain)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := aead.Seal(nonce, nonce, []byte(plain), []byte(account))
	return sealedPrefix + base64.RawStdEncoding.EncodeToString(out), nil
}

// open reverses seal. Any failure is the same error: it says nothing about
// the value.
func open(key []byte, account, sealed string) (string, error) {
	errOpen := errors.New("sealed value does not open")
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(sealed, sealedPrefix))
	if err != nil {
		return "", errOpen
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return "", errOpen
	}
	if len(raw) < aead.NonceSize()+aead.Overhead() {
		return "", errOpen
	}
	nonce, ct := raw[:aead.NonceSize()], raw[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ct, []byte(account))
	if err != nil {
		return "", errOpen
	}
	return string(plain), nil
}

func isSealed(v string) bool { return strings.HasPrefix(v, sealedPrefix) }

// errShut is the cause of Get's error for a sealed value the key in use
// cannot open, or that no key is in use for.
var errShut = errors.New("sealed value does not open with the key in use")

// UseKey sets the 32-byte data key that seals and opens secrets; nil forgets
// it. The key is copied and the previous one zeroed.
func (s *Secrets) UseKey(key []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.useKeyLocked(key)
}

func (s *Secrets) useKeyLocked(key []byte) {
	for i := range s.key {
		s.key[i] = 0
	}
	if key == nil {
		s.key = nil
		return
	}
	s.key = append([]byte(nil), key...)
}

// Reseal rewrites every secret of the given servers under key to (nil writes
// them plain), reading with the current key, then switches to it. A sealed
// value the current key cannot open is left as it is: it is sealed under a
// key that is gone and nobody can read it. On a keychain error it stops and
// keeps the current key.
func (s *Secrets) Reseal(serverIDs []string, to []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range serverIDs {
		for _, kind := range secretKinds {
			v, err := s.getLocked(id, kind)
			if errors.Is(err, ErrNoSecret) || errors.Is(err, errShut) {
				continue
			}
			if err != nil {
				return err
			}
			if err := s.putLocked(to, id, kind, v); err != nil {
				return err
			}
		}
	}
	s.useKeyLocked(to)
	return nil
}

func (s *Secrets) putLocked(key []byte, serverID string, kind SecretKind, value string) error {
	acc := account(serverID, kind)
	stored := value
	if key != nil {
		var err error
		if stored, err = seal(key, acc, value); err != nil {
			return apperr.Wrap(apperr.KeychainUnavailable, "cannot seal the secret", err)
		}
	}
	if err := s.kr.Set(keychainService, acc, stored); err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot save to the keychain", err)
	}
	return nil
}

func (s *Secrets) getLocked(serverID string, kind SecretKind) (string, error) {
	acc := account(serverID, kind)
	v, err := s.kr.Get(keychainService, acc)
	if errors.Is(err, ErrNoSecret) {
		return "", ErrNoSecret
	}
	if err != nil {
		return "", apperr.Wrap(apperr.KeychainUnavailable, "cannot read the keychain", err)
	}
	if !isSealed(v) {
		return v, nil
	}
	if s.key == nil {
		return "", apperr.Wrap(apperr.AppLocked, "the app is locked", errShut)
	}
	plain, err := open(s.key, acc, v)
	if err != nil {
		return "", apperr.Wrap(apperr.KeychainUnavailable, "a saved password does not open with this lock password", errShut)
	}
	return plain, nil
}
