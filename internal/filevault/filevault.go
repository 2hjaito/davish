// Package filevault keeps Davish's secrets in one encrypted file, for a
// place with no OS keychain: the container of ADR 0061. A random key seals
// the secrets, and the password's Argon2id key seals that one, so changing
// the password does not touch the secrets. The password is written nowhere;
// without it the file does not open, and nothing can bring it back.
package filevault

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"

	"davish/internal/store"
)

const (
	// FileName is the vault in the data folder.
	FileName = "vault.json"
	format   = "davish-vault"
	version  = 1
	// MinPasswordLen is the shortest password accepted, in characters.
	MinPasswordLen = 8
	maxFile        = 16 << 20

	// The costs of internal/lock. They are not read from the file, so a
	// changed file cannot ask for any time or memory it likes; other costs
	// need another version.
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	saltLen      = 16
)

var (
	// ErrWrongPassword means the password does not open the vault.
	ErrWrongPassword = errors.New("filevault: wrong password")
	// ErrShortPassword means a new password is under MinPasswordLen.
	ErrShortPassword = errors.New("filevault: the password is too short")
	// ErrExists means a password is already set.
	ErrExists = errors.New("filevault: a password is already set")
	// ErrDamaged means the file is not one this version can read.
	ErrDamaged = errors.New("filevault: the vault file is damaged or from another version")
	// ErrShut means a secret was asked for before the password was given.
	ErrShut = errors.New("filevault: the vault is not open")
)

// file is the vault on disk. Key and Data start with their nonce.
type file struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Salt    []byte `json:"salt"`
	Key     []byte `json:"key"`
	Data    []byte `json:"data"`
}

// Vault is a store.Keyring whose secrets are in the file once it is open.
type Vault struct {
	dir string

	mu   sync.Mutex
	key  []byte // nil until open
	head file   // Salt and Key, as on disk
	m    map[string]map[string]string
}

// New is the vault in dir; nothing is read yet.
func New(dir string) *Vault { return &Vault{dir: dir} }

// Exists reports whether a password is set.
func (v *Vault) Exists() (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.exists()
}

func (v *Vault) exists() (bool, error) {
	if v.key != nil {
		return true, nil
	}
	_, err := os.Lstat(filepath.Join(v.dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Create sets the first password and opens the empty vault.
func (v *Vault) Create(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if ok, err := v.exists(); err != nil {
		return err
	} else if ok {
		return ErrExists
	}
	key := make([]byte, chacha20poly1305.KeySize)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	head, err := wrap(password, key)
	if err != nil {
		return err
	}
	m := map[string]map[string]string{}
	if err := v.write(head, key, m); err != nil {
		return err
	}
	v.head, v.key, v.m = head, key, m
	return nil
}

// Open checks the password, and reads the secrets the first time.
func (v *Vault) Open(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key != nil {
		_, err := unwrap(password, v.head)
		return err
	}
	f, err := read(filepath.Join(v.dir, FileName))
	if err != nil {
		return err
	}
	key, err := unwrap(password, f)
	if err != nil {
		return err
	}
	plain, err := open(key, f.Data, "data")
	if err != nil {
		return ErrDamaged
	}
	defer clear(plain)
	m := map[string]map[string]string{}
	if json.Unmarshal(plain, &m) != nil || m == nil {
		return ErrDamaged
	}
	f.Data = nil
	v.head, v.key, v.m = f, key, m
	return nil
}

// Change replaces the password of an open vault.
func (v *Vault) Change(old, next string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrShut
	}
	if _, err := unwrap(old, v.head); err != nil {
		return err
	}
	head, err := wrap(next, v.key)
	if err != nil {
		return err
	}
	if err := v.write(head, v.key, v.m); err != nil {
		return err
	}
	v.head = head
	return nil
}

// Forget moves the vault in dir aside, so a new password can be set, and
// returns the file's new name. It removes nothing: with the old password,
// the file still opens once it has its name back.
func Forget(dir string, now time.Time) (string, error) {
	from := filepath.Join(dir, FileName)
	if _, err := os.Lstat(from); err != nil {
		return "", err
	}
	to := from + ".forgotten-" + now.UTC().Format("20060102-150405")
	if _, err := os.Lstat(to); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s is already there", to)
	}
	return to, os.Rename(from, to)
}

// Set stores secret, on disk before it returns.
func (v *Vault) Set(service, user, secret string) error {
	return v.edit(service, func(m map[string]string) error {
		m[user] = secret
		return nil
	})
}

// Delete removes a secret.
func (v *Vault) Delete(service, user string) error {
	return v.edit(service, func(m map[string]string) error {
		if _, ok := m[user]; !ok {
			return store.ErrNoSecret
		}
		delete(m, user)
		return nil
	})
}

// Get returns a secret or store.ErrNoSecret.
func (v *Vault) Get(service, user string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return "", ErrShut
	}
	s, ok := v.m[service][user]
	if !ok {
		return "", store.ErrNoSecret
	}
	return s, nil
}

// edit changes a copy of one service's secrets, and keeps it only when it
// reached the disk.
func (v *Vault) edit(service string, change func(map[string]string) error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrShut
	}
	one := map[string]string{}
	for k, s := range v.m[service] {
		one[k] = s
	}
	if err := change(one); err != nil {
		return err
	}
	next := map[string]map[string]string{}
	for k, s := range v.m {
		next[k] = s
	}
	next[service] = one
	if err := v.write(v.head, v.key, next); err != nil {
		return err
	}
	v.m = next
	return nil
}

func (v *Vault) write(head file, key []byte, m map[string]map[string]string) error {
	plain, err := json.Marshal(m)
	if err != nil {
		return err
	}
	defer clear(plain)
	if head.Data, err = seal(key, plain, "data"); err != nil {
		return err
	}
	b, err := json.Marshal(head)
	if err != nil {
		return err
	}
	return writeAtomic(v.dir, b)
}

// wrap makes a file without Data: key sealed under password.
func wrap(password string, key []byte) (file, error) {
	if len([]rune(password)) < MinPasswordLen {
		return file{}, ErrShortPassword
	}
	f := file{Format: format, Version: version, Salt: make([]byte, saltLen)}
	if _, err := rand.Read(f.Salt); err != nil {
		return file{}, err
	}
	k := derive(password, f.Salt)
	defer clear(k)
	var err error
	f.Key, err = seal(k, key, "key")
	return f, err
}

func unwrap(password string, f file) ([]byte, error) {
	k := derive(password, f.Salt)
	defer clear(k)
	key, err := open(k, f.Key, "key")
	if err != nil {
		return nil, ErrWrongPassword
	}
	if len(key) != chacha20poly1305.KeySize {
		return nil, ErrDamaged
	}
	return key, nil
}

func derive(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, chacha20poly1305.KeySize)
}

// bound ties a sealed value to the format and its place in the file.
func bound(part string) []byte { return fmt.Appendf(nil, "%s/v%d/%s", format, version, part) }

func seal(key, plain []byte, part string) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plain)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, bound(part)), nil
}

func open(key, sealed []byte, part string) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrDamaged
	}
	return aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], bound(part))
}

func read(path string) (file, error) {
	r, err := os.Open(path) //nolint:gosec // the vault in Davish's own data folder
	if err != nil {
		return file{}, err
	}
	defer r.Close() //nolint:errcheck // only read
	b, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil {
		return file{}, err
	}
	var f file
	if len(b) > maxFile || json.Unmarshal(b, &f) != nil ||
		f.Format != format || f.Version != version || len(f.Salt) != saltLen {
		return file{}, ErrDamaged
	}
	return f, nil
}

// writeAtomic replaces the file: a crash leaves the old one or the new one.
// os.CreateTemp makes it readable by its owner only.
func writeAtomic(dir string, b []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+FileName+".*.davish-tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if cErr := tmp.Close(); err == nil {
		err = cErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, FileName))
}
