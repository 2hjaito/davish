package keyfile

// A sealed key file (.davishkey, ADR 0058) carries one SSH private key from
// one device to another over a cable or anything else that moves files.
// The key is sealed with XChaCha20-Poly1305 under Argon2id of a six-word
// code the sending device shows on its screen and never writes anywhere:
// the file alone does not open. The header (costs, salt, the key's
// fingerprint) is bound to the ciphertext as associated data, so lowering
// the costs or swapping the fingerprint breaks it, and costs below the
// floor are refused before any work is done.

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

// SealedFormat names the format in the file; SealedExt is its extension.
const (
	SealedFormat  = "davish-sealed-key"
	SealedExt     = ".davishkey"
	sealedVersion = 1
	// MaxSealed bounds a file Davish will read: a private key and its
	// envelope are a few kilobytes.
	MaxSealed = 128 << 10
	// MaxTries is how many wrong codes one file gets in a session.
	MaxTries = 5
)

// Params are the Argon2id costs: passes, memory in KiB, lanes.
type Params struct {
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
}

var (
	// DefaultParams are what Seal uses; a phone derives them in about a
	// second.
	DefaultParams = Params{Time: 3, Memory: 64 << 10, Threads: 4}
	// minParams is the floor a file must meet to be opened.
	minParams = Params{Time: 3, Memory: 64 << 10, Threads: 1}
	// maxParams is the ceiling, so a crafted file cannot make a phone
	// spend gigabytes or minutes.
	maxParams = Params{Time: 10, Memory: 256 << 10, Threads: 16}
)

var (
	// ErrNotSealed means the bytes are not a sealed key file.
	ErrNotSealed = errors.New("keyfile: not a Davish sealed key file")
	// ErrWeakParams means the file asks for less work than the floor (or
	// more than the ceiling): refused without trying the code.
	ErrWeakParams = errors.New("keyfile: the file's key derivation costs are out of bounds")
	// ErrWrongCode means the code does not open the file, or the file was
	// changed: the two cannot be told apart.
	ErrWrongCode = errors.New("keyfile: the code does not open this file")
	// ErrTooManyTries means this file has had MaxTries wrong codes.
	ErrTooManyTries = errors.New("keyfile: too many wrong codes for this file")
)

type kdf struct {
	Name string `json:"name"`
	Params
	Salt []byte `json:"salt"`
}

// sealedFile is the file, as JSON so it survives any copy.
type sealedFile struct {
	Format      string `json:"format"`
	Version     int    `json:"version"`
	KDF         kdf    `json:"kdf"`
	Nonce       []byte `json:"nonce"`
	Fingerprint string `json:"fingerprint"`
	Sealed      []byte `json:"sealed"`
}

type sealedPayload struct {
	Name string `json:"name"`
	Key  []byte `json:"key"`
}

// Info is what the header says before the code is typed.
type Info struct {
	Fingerprint string `json:"fingerprint"`
}

// Opened is a key taken out of a sealed file.
type Opened struct {
	Name        string
	Key         []byte
	Fingerprint string
}

// Seal makes a sealed key file for the private key named name, with the
// fingerprint shown to the receiver, under code (from NewCode).
func Seal(name string, key []byte, fingerprint string, code []string, p Params) ([]byte, error) {
	if len(code) != CodeWords {
		return nil, ErrCodeLength
	}
	if !p.within() {
		return nil, ErrWeakParams
	}
	f := sealedFile{
		Format:      SealedFormat,
		Version:     sealedVersion,
		KDF:         kdf{Name: "argon2id", Params: p, Salt: make([]byte, 16)},
		Nonce:       make([]byte, chacha20poly1305.NonceSizeX),
		Fingerprint: fingerprint,
	}
	if _, err := rand.Read(f.KDF.Salt); err != nil {
		return nil, fmt.Errorf("keyfile: salt: %w", err)
	}
	if _, err := rand.Read(f.Nonce); err != nil {
		return nil, fmt.Errorf("keyfile: nonce: %w", err)
	}
	msg, err := json.Marshal(sealedPayload{Name: name, Key: key})
	if err != nil {
		return nil, fmt.Errorf("keyfile: payload: %w", err)
	}
	defer clear(msg)
	k := derive(code, f.KDF)
	defer clear(k)
	aead, err := chacha20poly1305.NewX(k)
	if err != nil {
		return nil, fmt.Errorf("keyfile: cipher: %w", err)
	}
	f.Sealed = aead.Seal(nil, f.Nonce, msg, f.aad())
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("keyfile: encode: %w", err)
	}
	return append(out, '\n'), nil
}

// Peek reads the header of a sealed key file and checks its costs.
func Peek(data []byte) (Info, error) {
	f, err := parseSealed(data)
	if err != nil {
		return Info{}, err
	}
	return Info{Fingerprint: f.Fingerprint}, nil
}

// IsSealed tells a sealed key file from anything else (a plain key) by its
// first bytes, without parsing it.
func IsSealed(data []byte) bool {
	s := strings.TrimLeft(string(data[:min(len(data), 256)]), " \t\r\n\ufeff")
	return strings.HasPrefix(s, "{") && strings.Contains(s, `"`+SealedFormat+`"`)
}

func parseSealed(data []byte) (sealedFile, error) {
	var f sealedFile
	if len(data) > MaxSealed || json.Unmarshal(data, &f) != nil ||
		f.Format != SealedFormat || f.KDF.Name != "argon2id" ||
		len(f.KDF.Salt) < 16 || len(f.Nonce) != chacha20poly1305.NonceSizeX ||
		len(f.Sealed) < chacha20poly1305.Overhead {
		return sealedFile{}, ErrNotSealed
	}
	if f.Version != sealedVersion {
		return sealedFile{}, ErrNotSealed
	}
	if !f.KDF.within() {
		return sealedFile{}, ErrWeakParams
	}
	return f, nil
}

func (p Params) within() bool {
	return p.Time >= minParams.Time && p.Time <= maxParams.Time &&
		p.Memory >= minParams.Memory && p.Memory <= maxParams.Memory &&
		p.Threads >= minParams.Threads && p.Threads <= maxParams.Threads
}

func derive(code []string, k kdf) []byte {
	pass := []byte(strings.Join(code, " "))
	defer clear(pass)
	return argon2.IDKey(pass, k.Salt, k.Time, k.Memory, k.Threads, chacha20poly1305.KeySize)
}

// aad binds everything in the header to the ciphertext.
func (f sealedFile) aad() []byte {
	return fmt.Appendf(nil, "%s/v%d\x00argon2id t=%d m=%d p=%d\x00%x\x00%s",
		f.Format, f.Version, f.KDF.Time, f.KDF.Memory, f.KDF.Threads, f.KDF.Salt, f.Fingerprint)
}

// open takes the key out of a parsed file with a parsed code.
func (f sealedFile) open(code []string) (Opened, error) {
	k := derive(code, f.KDF)
	defer clear(k)
	aead, err := chacha20poly1305.NewX(k)
	if err != nil {
		return Opened{}, fmt.Errorf("keyfile: cipher: %w", err)
	}
	msg, err := aead.Open(nil, f.Nonce, f.Sealed, f.aad())
	if err != nil {
		return Opened{}, ErrWrongCode
	}
	defer clear(msg)
	var p sealedPayload
	if json.Unmarshal(msg, &p) != nil || len(p.Key) == 0 {
		return Opened{}, ErrNotSealed
	}
	return Opened{Name: p.Name, Key: p.Key, Fingerprint: f.Fingerprint}, nil
}

// Opener opens sealed key files and counts wrong codes per file (by its
// hash) for as long as it lives: one per app session.
type Opener struct {
	mu    sync.Mutex
	tries map[[32]byte]int
}

// WrongCodeError is ErrWrongCode with the tries left for the file.
type WrongCodeError struct{ Left int }

func (e *WrongCodeError) Error() string { return ErrWrongCode.Error() }
func (e *WrongCodeError) Unwrap() error { return ErrWrongCode }

// Open checks the code's words, then the file. A code with a word not in
// the list does not count as a try; a wrong code does.
func (o *Opener) Open(data []byte, typed string) (Opened, error) {
	f, err := parseSealed(data)
	if err != nil {
		return Opened{}, err
	}
	code, err := ParseCode(typed)
	if err != nil {
		return Opened{}, err
	}
	id := sha256.Sum256(data)
	// The try is taken before the slow derivation, so tries made at the
	// same time cannot add up to more than MaxTries.
	o.mu.Lock()
	if o.tries == nil {
		o.tries = map[[32]byte]int{}
	}
	if o.tries[id] >= MaxTries {
		o.mu.Unlock()
		return Opened{}, ErrTooManyTries
	}
	o.tries[id]++
	left := MaxTries - o.tries[id]
	o.mu.Unlock()
	got, err := f.open(code)
	if errors.Is(err, ErrWrongCode) {
		if left <= 0 {
			return Opened{}, ErrTooManyTries
		}
		return Opened{}, &WrongCodeError{Left: left}
	}
	return got, err
}

// Problem names, for the screen, why a sealed file did not open: "" when
// err is not one of the sealed file's own errors. left is the tries left
// after a wrong code; word is the typed word not in the list.
func Problem(err error) (problem string, left int, word string) {
	var we *WrongCodeError
	var uw *UnknownWordError
	switch {
	case errors.As(err, &we):
		return "wrong-code", we.Left, ""
	case errors.As(err, &uw):
		return "unknown-word", 0, uw.Word
	case errors.Is(err, ErrCodeLength):
		return "length", 0, ""
	case errors.Is(err, ErrTooManyTries):
		return "too-many", 0, ""
	case errors.Is(err, ErrWeakParams):
		return "weak", 0, ""
	case errors.Is(err, ErrNotSealed):
		return "not-sealed", 0, ""
	}
	return "", 0, ""
}

// WriteFree writes data as dir/base+SealedExt, or base-2… when taken,
// never over a file, readable by the owner only; it returns the path.
func WriteFree(dir, base string, data []byte) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("keyfile: folder: %w", err)
	}
	for i := 1; i <= 50; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		p := filepath.Join(dir, name+SealedExt)
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // a name made here in Davish's own folder
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("keyfile: create: %w", err)
		}
		if _, err := f.Write(data); err != nil {
			f.Close() //nolint:errcheck,gosec // already failing
			return "", fmt.Errorf("keyfile: write: %w", err)
		}
		return p, f.Close()
	}
	return "", fmt.Errorf("keyfile: no free name for %s", base)
}

// Forget removes a sealed file WriteFree wrote in dir, once it has been
// shared: only a regular file (not a link) directly in dir whose name ends
// in SealedExt. Anything else is left alone and reported.
func Forget(dir, path string) error {
	if filepath.Dir(path) != filepath.Clean(dir) || !strings.HasSuffix(path, SealedExt) {
		return fmt.Errorf("keyfile: %s is not a sealed file of %s", filepath.Base(path), dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("keyfile: open folder: %w", err)
	}
	defer root.Close() //nolint:errcheck // only Remove matters
	name := filepath.Base(path)
	st, err := root.Lstat(name)
	if err != nil {
		return fmt.Errorf("keyfile: %w", err)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("keyfile: %s is not a regular file", name)
	}
	return root.Remove(name)
}
