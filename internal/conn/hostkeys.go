package conn

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // OpenSSH's hashed host names are HMAC-SHA1
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
)

// HostKeys is the app's own known_hosts file. The user's ~/.ssh/known_hosts
// is never written.
type HostKeys struct {
	path string

	// mu serializes appends so concurrent approvals do not interleave lines.
	mu sync.Mutex
}

// NewHostKeys uses the known_hosts file at path, creating it on first write.
func NewHostKeys(path string) *HostKeys {
	return &HostKeys{path: path}
}

// hostKeyResult is what the callback saw, read back after the handshake
// because the ssh package may not wrap the callback's error.
type hostKeyResult struct {
	unknown ssh.PublicKey // set when the host is not in the file
	changed bool          // set when the host is known with a different key
	// presented is the key the server showed when it changed, so the person
	// can compare it before replacing the old one.
	presented ssh.PublicKey
}

// callback checks the presented key against the file. An unknown host and a
// changed key both fail the handshake; the caller decides what to tell the
// user from res.
func (h *HostKeys) callback(res *hostKeyResult) (ssh.HostKeyCallback, error) {
	if err := h.ensureFile(); err != nil {
		return nil, err
	}
	check, err := knownhosts.New(h.path)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot read Davish's known_hosts", fmt.Errorf("load known_hosts: %w", err))
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := check(hostname, remote, key)
		var ke *knownhosts.KeyError
		switch {
		case errors.As(err, &ke) && len(ke.Want) == 0:
			res.unknown = key
			return errHostKeyUnknown
		case errors.As(err, &ke):
			res.changed, res.presented = true, key
			return errHostKeyChanged
		}
		return err
	}, nil
}

var (
	errHostKeyUnknown = errors.New("host key unknown")
	errHostKeyChanged = errors.New("host key changed")
)

// algorithms lists the key types already pinned for addr, so the handshake
// asks for those first. Without it a server offering another key type would
// look like a changed key.
func (h *HostKeys) algorithms(addr string) ([]string, error) {
	data, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot read Davish's known_hosts", fmt.Errorf("read known_hosts: %w", err))
	}
	want := knownhosts.Normalize(addr)
	var algos []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		_, hosts, key, _, _, err := ssh.ParseKnownHosts(sc.Bytes())
		if err != nil || !slices.Contains(hosts, want) {
			continue
		}
		for _, a := range algosFor(key.Type()) {
			if !slices.Contains(algos, a) {
				algos = append(algos, a)
			}
		}
	}
	return algos, sc.Err()
}

// algosFor maps a key type to the signature algorithms that prove it.
func algosFor(keyType string) []string {
	if keyType == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
	}
	return []string{keyType}
}

// Add pins key for addr (host:port).
func (h *HostKeys) Add(addr string, key ssh.PublicKey) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.ensureFile(); err != nil {
		return err
	}
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open known_hosts: %w", err)
	}
	line := knownhosts.Line([]string{knownhosts.Normalize(addr)}, key)
	if _, err := f.WriteString(line + "\n"); err != nil {
		f.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("write known_hosts: %w", err)
	}
	return f.Close()
}

func (h *HostKeys) ensureFile() error {
	if err := os.MkdirAll(filepath.Dir(h.path), 0o700); err != nil {
		return apperr.Wrap(apperr.Internal, "cannot create Davish's config folder", fmt.Errorf("create config dir: %w", err))
	}
	f, err := os.OpenFile(h.path, os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		return apperr.Wrap(apperr.Internal, "cannot create Davish's known_hosts", fmt.Errorf("create known_hosts: %w", err))
	}
	return f.Close()
}

// Fingerprint is the SHA256 fingerprint shown to the user, as ssh-keygen -l.
func Fingerprint(key ssh.PublicKey) string {
	return ssh.FingerprintSHA256(key)
}

// PinnedKey is one key Davish's known_hosts holds for a host.
type PinnedKey struct {
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
}

// entryFor reports whether the parsed line pins a key for addr (already
// normalized) and is one Replace may change. Lines with a marker
// (@revoked, @cert-authority) are never touched: a revocation must outlive
// any replacement.
func entryFor(marker string, hosts []string, addr string) (match bool, others []string) {
	if marker != "" {
		return false, nil
	}
	for _, h := range hosts {
		if h == addr || hashedMatch(h, addr) {
			match = true
			continue
		}
		others = append(others, h)
	}
	return match, others
}

// hashedMatch checks a hashed host name ("|1|salt|hash", HashKnownHosts).
func hashedMatch(pattern, addr string) bool {
	parts := strings.Split(pattern, "|")
	if len(parts) != 4 || parts[0] != "" || parts[1] != "1" {
		return false
	}
	salt, err1 := base64.StdEncoding.DecodeString(parts[2])
	want, err2 := base64.StdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte(addr))
	return hmac.Equal(mac.Sum(nil), want)
}

// Pinned lists the keys pinned for addr (host:port), the exact entries
// Replace would remove. It only reads.
func (h *HostKeys) Pinned(addr string) ([]PinnedKey, error) {
	data, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot read Davish's known_hosts", fmt.Errorf("read known_hosts: %w", err))
	}
	want := knownhosts.Normalize(addr)
	var out []PinnedKey
	for _, line := range strings.SplitAfter(string(data), "\n") {
		marker, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
		if err != nil {
			continue
		}
		if ok, _ := entryFor(marker, hosts, want); ok {
			out = append(out, PinnedKey{Type: key.Type(), Fingerprint: Fingerprint(key)})
		}
	}
	return out, nil
}

// Replace removes the keys pinned for addr and pins key instead. shown is the
// list of fingerprints the person saw as "will be removed"; if the file holds
// anything else for addr now, nothing is written (FS_STALE). Other hosts'
// lines stay byte for byte; a line naming addr among other hosts loses only
// addr. The file is replaced atomically.
func (h *HostKeys) Replace(addr string, shown []string, key ssh.PublicKey) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	data, err := os.ReadFile(h.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return apperr.Wrap(apperr.Internal, "cannot read Davish's known_hosts", fmt.Errorf("read known_hosts: %w", err))
	}
	want := knownhosts.Normalize(addr)
	var b strings.Builder
	var removed []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		marker, hosts, old, _, _, perr := ssh.ParseKnownHosts([]byte(line))
		match, others := false, []string(nil)
		if perr == nil {
			match, others = entryFor(marker, hosts, want)
		}
		if !match {
			b.WriteString(line)
			continue
		}
		removed = append(removed, Fingerprint(old))
		if len(others) > 0 {
			b.WriteString(knownhosts.Line(others, old) + "\n")
		}
	}
	if !sameSet(removed, shown) {
		return apperr.New(apperr.FSStale, "the saved host keys changed since they were shown")
	}
	out := b.String()
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += knownhosts.Line([]string{want}, key) + "\n"
	return writeAtomic(h.path, []byte(out))
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b)) && len(a) > 0
}

// writeAtomic writes data next to path, then renames it over path, so a crash
// never leaves a half-written known_hosts.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".known_hosts-*")
	if err != nil {
		return fmt.Errorf("write known_hosts: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp) //nolint:errcheck // gone after the rename
	if err := f.Chmod(0o600); err != nil {
		f.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("write known_hosts: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("write known_hosts: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("write known_hosts: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write known_hosts: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("write known_hosts: %w", err)
	}
	return nil
}
