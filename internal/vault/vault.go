// Package vault seals a blob under a passphrase: Argon2id turns the
// passphrase into a key, XChaCha20-Poly1305 encrypts and authenticates the
// data (ADR 0041). It knows nothing about servers or settings; it only
// turns bytes into a file anyone can carry and nobody can read or alter
// without the passphrase.
//
// The envelope is JSON so that it stays readable by other tools later. The
// header (format, version, KDF parameters, salt) is bound to the ciphertext
// as additional data, so changing any of it makes opening fail.
package vault

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const (
	// Format names the envelope; a JSON file with another value is not ours.
	Format = "davish-vault"
	// Version is the envelope version this code writes and reads.
	Version = 1

	// MinPassphrase is the shortest passphrase Seal accepts, in bytes.
	MinPassphrase = 8
	// MaxSize bounds what Open will read, so a hostile file cannot make the
	// app allocate without limit.
	MaxSize = 32 << 20

	algArgon2id = "argon2id"
	keyLen      = chacha20poly1305.KeySize
	saltLen     = 16
)

// Errors Open and Seal return. Wrong passphrase and altered data are one
// error on purpose: telling them apart would help an attacker.
var (
	// ErrNotVault: the data is not a Davish vault file.
	ErrNotVault = errors.New("vault: not a davish vault file")
	// ErrUnsupported: the file was written by a newer version.
	ErrUnsupported = errors.New("vault: unsupported version")
	// ErrDecrypt: wrong passphrase, or the file was changed or damaged.
	ErrDecrypt = errors.New("vault: wrong passphrase or damaged file")
	// ErrWeakPassphrase: the passphrase is too short.
	ErrWeakPassphrase = errors.New("vault: passphrase too short")
	// ErrTooLarge: the data is over MaxSize.
	ErrTooLarge = errors.New("vault: data too large")
)

// Params are the Argon2id costs. They are stored in the file, so a later
// version can raise the defaults and still open old files.
type Params struct {
	Time    uint32 `json:"t"`
	Memory  uint32 `json:"m"` // KiB
	Threads uint8  `json:"p"`
}

// DefaultParams is 64 MiB and three passes: about a quarter of a second on a
// laptop, and slow enough to hurt a guessing attack.
var DefaultParams = Params{Time: 3, Memory: 64 << 10, Threads: 4}

// Bounds Open enforces on a file's own parameters: a file must not be able
// to ask for gigabytes or hours.
const (
	maxTime    = 10
	maxMemory  = 512 << 10
	maxThreads = 16
)

type kdf struct {
	Alg  string `json:"alg"`
	Salt []byte `json:"salt"`
	Params
}

type envelope struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	KDF     kdf    `json:"kdf"`
	Nonce   []byte `json:"nonce"`
	Data    []byte `json:"data"`
}

// Seal encrypts plain under passphrase with DefaultParams.
func Seal(plain, passphrase []byte) ([]byte, error) {
	return SealWith(plain, passphrase, DefaultParams)
}

// SealWith is Seal with explicit costs; tests use small ones.
func SealWith(plain, passphrase []byte, p Params) ([]byte, error) {
	if len(passphrase) < MinPassphrase {
		return nil, ErrWeakPassphrase
	}
	if len(plain) > MaxSize {
		return nil, ErrTooLarge
	}
	if err := checkParams(p); err != nil {
		return nil, err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("vault: random salt: %w", err)
	}
	env := envelope{
		Format:  Format,
		Version: Version,
		KDF:     kdf{Alg: algArgon2id, Salt: salt, Params: p},
	}
	aead, err := newAEAD(passphrase, env.KDF)
	if err != nil {
		return nil, err
	}
	env.Nonce = make([]byte, aead.NonceSize())
	if _, err := rand.Read(env.Nonce); err != nil {
		return nil, fmt.Errorf("vault: random nonce: %w", err)
	}
	env.Data = aead.Seal(nil, env.Nonce, plain, env.aad())
	out, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("vault: encode: %w", err)
	}
	return out, nil
}

// Open decrypts a file made by Seal. Nothing in the file is trusted before
// it is authenticated: sizes and costs are checked first, and the plaintext
// is returned only when the authentication tag verifies.
func Open(file, passphrase []byte) ([]byte, error) {
	if len(file) > MaxSize+MaxSize/2 {
		return nil, ErrTooLarge
	}
	var env envelope
	if err := json.Unmarshal(file, &env); err != nil || env.Format != Format {
		return nil, ErrNotVault
	}
	if env.Version > Version {
		return nil, ErrUnsupported
	}
	if env.Version != Version || env.KDF.Alg != algArgon2id {
		return nil, ErrNotVault
	}
	if err := checkParams(env.KDF.Params); err != nil {
		return nil, ErrNotVault
	}
	if len(env.KDF.Salt) < saltLen || len(env.KDF.Salt) > 64 ||
		len(env.Nonce) != chacha20poly1305.NonceSizeX ||
		len(env.Data) < chacha20poly1305.Overhead || len(env.Data) > MaxSize+chacha20poly1305.Overhead {
		return nil, ErrNotVault
	}
	aead, err := newAEAD(passphrase, env.KDF)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, env.Nonce, env.Data, env.aad())
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

func checkParams(p Params) error {
	if p.Time < 1 || p.Time > maxTime || p.Memory < 8 || p.Memory > maxMemory ||
		p.Threads < 1 || p.Threads > maxThreads {
		return fmt.Errorf("vault: KDF parameters out of range")
	}
	return nil
}

func newAEAD(passphrase []byte, k kdf) (aeadCipher, error) {
	key := argon2.IDKey(passphrase, k.Salt, k.Time, k.Memory, k.Threads, keyLen)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, fmt.Errorf("vault: cipher: %w", err)
	}
	return aead, nil
}

// aeadCipher is the part of cipher.AEAD that is used here.
type aeadCipher interface {
	NonceSize() int
	Seal(dst, nonce, plaintext, additionalData []byte) []byte
	Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
}

// aad is everything in the header that must not change: it is rebuilt from
// the parsed fields rather than taken as raw bytes, so a reordered or
// re-spaced header still opens and a changed value does not.
func (e envelope) aad() []byte {
	b := fmt.Appendf(nil, "%s|%d|%s|%d|%d|%d|", e.Format, e.Version, e.KDF.Alg,
		e.KDF.Time, e.KDF.Memory, e.KDF.Threads)
	return append(b, e.KDF.Salt...)
}
