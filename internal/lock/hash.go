package lock

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

// argon2id parameters, after the RFC 9106 second recommendation (64 MiB):
// about 50ms on a laptop, slow enough to make guessing a stolen hash costly.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

var b64 = base64.RawStdEncoding

// dataKeyLen is the length of the data key that seals saved passwords.
const dataKeyLen = 32

// keyParams is the parameter part of a wrapped key and of a verifier from
// before keys. Only these are accepted, so a changed keychain item cannot
// make a check take any time or memory it likes.
var keyParams = fmt.Sprintf("v=%d$m=%d,t=%d,p=%d", argon2.Version, argonMemory, argonTime, argonThreads)

// errWrongPassword is unwrapKey's answer for a password that does not open
// the key.
var errWrongPassword = errors.New("wrong password")

// newDataKey returns a random data key.
func newDataKey() ([]byte, error) {
	key := make([]byte, dataKeyLen)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("data key: %w", err)
	}
	return key, nil
}

// wrapKey seals dataKey under a key derived from password with argon2id and
// a fresh salt (XChaCha20-Poly1305, bound to keyAccount):
// "argon2id$v=19$m=65536,t=3,p=2$<salt>$<nonce and sealed key>".
func wrapKey(password string, dataKey []byte) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	aead, err := chacha20poly1305.NewX(argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen))
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(dataKey)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("nonce: %w", err)
	}
	sealed := aead.Seal(nonce, nonce, dataKey, []byte(keyAccount))
	return "argon2id$" + keyParams + "$" + b64.EncodeToString(salt) + "$" + b64.EncodeToString(sealed), nil
}

// unwrapKey returns the data key wrapped under password, or
// errWrongPassword. A wrong password costs the same work as the right one;
// any other error is an item wrapKey did not write.
func unwrapKey(password, wrapped string) ([]byte, error) {
	rest, ok := strings.CutPrefix(wrapped, "argon2id$"+keyParams+"$")
	if !ok {
		return nil, errors.New("unknown key format or parameters")
	}
	s, k, ok := strings.Cut(rest, "$")
	if !ok {
		return nil, errors.New("unknown key format")
	}
	salt, err := b64.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("key salt: %w", err)
	}
	sealed, err := b64.DecodeString(k)
	if err != nil {
		return nil, fmt.Errorf("sealed key: %w", err)
	}
	if len(sealed) < chacha20poly1305.NonceSizeX+chacha20poly1305.Overhead {
		return nil, errors.New("sealed key too short")
	}
	aead, err := chacha20poly1305.NewX(argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen))
	if err != nil {
		return nil, err
	}
	nonce, ct := sealed[:chacha20poly1305.NonceSizeX], sealed[chacha20poly1305.NonceSizeX:]
	key, err := aead.Open(nil, nonce, ct, []byte(keyAccount))
	if err != nil {
		return nil, errWrongPassword
	}
	if len(key) != dataKeyLen {
		return nil, fmt.Errorf("data key of %d bytes", len(key))
	}
	return key, nil
}

// hashPassword returns a self-describing argon2id hash with a fresh salt.
// Since keys replaced verifiers it is only used by tests, to write a lock
// from before.
func hashPassword(password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// verifyPassword reports whether password matches a verifier left by a
// lock set before keys, to move that lock to a key. Those were always
// written with keyParams and a 32-byte hash; anything else is refused before
// argon2 runs, so a changed keychain item cannot make it panic or take any
// time or memory it likes.
func verifyPassword(password, hash string) (bool, error) {
	rest, ok := strings.CutPrefix(hash, "argon2id$"+keyParams+"$")
	if !ok {
		return false, errors.New("unknown hash format or parameters")
	}
	s, h, ok := strings.Cut(rest, "$")
	if !ok {
		return false, errors.New("unknown hash format")
	}
	salt, err := b64.DecodeString(s)
	if err != nil {
		return false, fmt.Errorf("hash salt: %w", err)
	}
	want, err := b64.DecodeString(h)
	if err != nil {
		return false, fmt.Errorf("hash key: %w", err)
	}
	if len(want) != argonKeyLen {
		return false, fmt.Errorf("hash of %d bytes", len(want))
	}
	got := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
