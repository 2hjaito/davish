package conn

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // OpenSSH's hashed host names are HMAC-SHA1
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
)

// HostKeys is the app's own known_hosts file, with OpenSSH's files as a
// read-only second source. The user's ~/.ssh/known_hosts is never written and
// its entries are never copied into the app's file.
type HostKeys struct {
	path    string
	openssh []string

	// mu serializes appends so concurrent approvals do not interleave lines.
	mu sync.Mutex

	// loadMu guards log and loaded: dials read OpenSSH's files concurrently.
	loadMu sync.Mutex
	log    *slog.Logger
	loaded map[string]*opensshLoad

	// probe is a key that is in no file, so a lookup with it fails with the
	// keys a file holds for the host. Made once, on first use.
	probeOnce sync.Once
	probe     ssh.PublicKey
}

// NewHostKeys uses the known_hosts file at path, creating it on first write.
// The files in openssh (OpenSSH's own) are only read. A line OpenSSH would
// skip is skipped on its own; a missing or unreadable file is skipped whole.
func NewHostKeys(path string, openssh ...string) *HostKeys {
	return &HostKeys{
		path:    path,
		openssh: openssh,
		log:     slog.New(slog.DiscardHandler),
		loaded:  map[string]*opensshLoad{},
	}
}

// LogTo logs what is skipped in OpenSSH's files, by file and line, to l.
func (h *HostKeys) LogTo(l *slog.Logger) {
	h.loadMu.Lock()
	defer h.loadMu.Unlock()
	h.log = l
}

// hostKeyResult is what the callback saw, read back after the handshake
// because the ssh package may not wrap the callback's error.
type hostKeyResult struct {
	unknown ssh.PublicKey // set when the host is not in any file
	changed bool          // set when the host is known with a different key, or the key is revoked
	// presented is the key the server showed when Davish's own file refused
	// it, so the person can compare it before replacing the pinned one. Nil
	// when an OpenSSH entry refused it: Replace only writes Davish's file.
	presented ssh.PublicKey
	// fromFile and fromLine name the OpenSSH entry that refused the key, for
	// the log; empty when Davish's own file did.
	fromFile string
	fromLine int
	revoked  bool // that entry marks the key @revoked
}

// refusedBy records that the OpenSSH entry k refused the key.
func (r *hostKeyResult) refusedBy(k knownhosts.KnownKey, revoked bool) error {
	r.changed, r.revoked = true, revoked
	r.fromFile, r.fromLine = k.Filename, k.Line
	return errHostKeyChanged
}

// opensshFile is one loaded OpenSSH known_hosts file.
type opensshFile struct {
	path  string
	check ssh.HostKeyCallback
	// lines maps the check's line numbers, which count only the lines it
	// was given, to the file's: line n of the check is lines[n-1] of path.
	lines []int
	// ca holds the keys of @cert-authority lines. x/crypto lists them as
	// wanted keys for every host they cover, but a plain host key under a CA
	// is unknown to OpenSSH, not changed, and certificates are not supported.
	ca map[string]bool
}

// verdict is one file's answer on a key.
type verdict struct {
	matched bool
	revoked *knownhosts.KnownKey  // the @revoked entry for the key
	want    []knownhosts.KnownKey // the plain (non-CA) entries for the host
}

func (f *opensshFile) result(hostname string, remote net.Addr, key ssh.PublicKey) verdict {
	err := f.check(hostname, remote, key)
	var rk *knownhosts.RevokedError
	var ke *knownhosts.KeyError
	switch {
	case err == nil:
		return verdict{matched: true}
	case errors.As(err, &rk):
		k := f.origin(rk.Revoked)
		return verdict{revoked: &k}
	case errors.As(err, &ke):
		var v verdict
		for _, w := range ke.Want {
			if !f.ca[string(w.Key.Marshal())] {
				v.want = append(v.want, f.origin(w))
			}
		}
		return v
	}
	return verdict{}
}

// origin names k by the file and line it has in path, not in the copy the
// check was loaded from.
func (f *opensshFile) origin(k knownhosts.KnownKey) knownhosts.KnownKey {
	k.Filename = f.path
	if k.Line >= 1 && k.Line <= len(f.lines) {
		k.Line = f.lines[k.Line-1]
	}
	return k
}

// opensshLoad is the last read of one OpenSSH file, kept until the file
// changes so a dial does not read and copy it again.
type opensshLoad struct {
	info os.FileInfo  // the file as it was read; nil when it could not be opened
	file *opensshFile // nil when the file is not used
	why  string       // why not, so one reason is logged once
}

// opensshChecks loads each OpenSSH file on its own, so one bad file does not
// hide the others.
func (h *HostKeys) opensshChecks() []*opensshFile {
	h.loadMu.Lock()
	defer h.loadMu.Unlock()
	var out []*opensshFile
	for _, p := range h.openssh {
		if f := h.loadOpenSSH(p); f != nil {
			out = append(out, f)
		}
	}
	return out
}

// loadOpenSSH returns the file at p as last loaded, loading it again only
// when it changed; nil when it is not used. Called with loadMu held.
func (h *HostKeys) loadOpenSSH(p string) *opensshFile {
	prev := h.loaded[p]
	var load opensshLoad
	var err error
	if !filepath.IsAbs(p) {
		// It would depend on the working directory.
		err = errors.New("not an absolute path")
	} else {
		var fi os.FileInfo
		if fi, err = os.Stat(p); err == nil {
			if prev != nil && prev.info != nil && sameVersion(prev.info, fi) {
				return prev.file
			}
			load, err = h.readOpenSSH(p)
		}
	}
	if err != nil {
		load.file, load.why = nil, err.Error()
		if prev == nil || prev.why != load.why {
			if errors.Is(err, fs.ErrNotExist) {
				h.log.Debug("no OpenSSH known_hosts", "file", p)
			} else {
				h.log.Warn("not reading OpenSSH known_hosts", "file", p, "err", load.why)
			}
		}
	}
	h.loaded[p] = &load
	return load.file
}

func sameVersion(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// readOpenSSH reads the file at p. Called with loadMu held.
func (h *HostKeys) readOpenSSH(p string) (opensshLoad, error) {
	f, err := os.Open(p) //nolint:gosec // one of the known_hosts files Davish is configured with, not a path a server supplies
	if err != nil {
		return opensshLoad{}, err
	}
	defer f.Close() //nolint:errcheck // read only
	info, err := f.Stat()
	if err != nil {
		return opensshLoad{}, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return opensshLoad{info: info}, err
	}
	file, err := h.parseOpenSSH(p, data)
	return opensshLoad{info: info, file: file}, err
}

// maxRejected bounds the lines that ssh.ParseKnownHosts reads but knownhosts
// refuses; each one costs another pass over the copy.
const maxRejected = 64

// parseOpenSSH loads the contents of the OpenSSH file p. A line OpenSSH would
// skip is skipped on its own and logged by number. The rest goes to
// knownhosts through a private copy, so matching (hashed names, patterns,
// [host]:port, markers) stays x/crypto's. Called with loadMu held.
func (h *HostKeys) parseOpenSSH(p string, data []byte) (*opensshFile, error) {
	type entry struct {
		text []byte
		line int
		ca   ssh.PublicKey // the key of a @cert-authority line
	}
	var kept []entry
	for i, raw := range bytes.Split(data, []byte("\n")) {
		text := bytes.Trim(raw, " \t\r")
		if len(text) == 0 || text[0] == '#' {
			continue
		}
		marker, _, key, _, _, err := ssh.ParseKnownHosts(text)
		// knownhosts reads lines, with their newline, into a buffer of
		// bufio.MaxScanTokenSize and gives up on the file past it.
		if err != nil || len(text)+1 > bufio.MaxScanTokenSize {
			h.skipLine(p, i+1)
			continue
		}
		e := entry{text: text, line: i + 1}
		if marker == "cert-authority" {
			e.ca = key
		}
		kept = append(kept, e)
	}

	dir, err := os.MkdirTemp("", "davish-known-hosts-")
	if err != nil {
		return nil, fmt.Errorf("copy known_hosts: %w", err)
	}
	defer os.RemoveAll(dir) //nolint:errcheck // best effort; the folder is private
	cp := filepath.Join(dir, "known_hosts")
	for range maxRejected + 1 {
		var buf bytes.Buffer
		for _, e := range kept {
			buf.Write(e.text)
			buf.WriteByte('\n')
		}
		if err := os.WriteFile(cp, buf.Bytes(), 0o600); err != nil {
			return nil, fmt.Errorf("copy known_hosts: %w", err)
		}
		check, err := knownhosts.New(cp)
		if err == nil {
			f := &opensshFile{path: p, check: check, ca: map[string]bool{}}
			for _, e := range kept {
				f.lines = append(f.lines, e.line)
				if e.ca != nil {
					f.ca[string(e.ca.Marshal())] = true
				}
			}
			return f, nil
		}
		// knownhosts stops at the first line it refuses: drop that one.
		n, ok := rejectedLine(err, cp)
		if !ok || n > len(kept) {
			return nil, errors.New("knownhosts cannot read the file")
		}
		h.skipLine(p, kept[n-1].line)
		kept = slices.Delete(kept, n-1, n)
	}
	return nil, errors.New("too many unreadable lines")
}

// rejectedLine is the line of name that a knownhosts.New error is about.
func rejectedLine(err error, name string) (int, bool) {
	rest, ok := strings.CutPrefix(err.Error(), "knownhosts: "+name+":")
	if !ok {
		return 0, false
	}
	num, _, _ := strings.Cut(rest, ":")
	n, err := strconv.Atoi(num)
	return n, err == nil && n > 0
}

// skipLine logs a skipped line by number only: its text may hold a key.
func (h *HostKeys) skipLine(p string, line int) {
	h.log.Warn("skipping an unreadable line in OpenSSH known_hosts", "file", p, "line", line)
}

// lowerHost lower-cases the host part of addr, as OpenSSH does before it
// looks the host up.
func lowerHost(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return net.JoinHostPort(strings.ToLower(host), port)
}

// callback checks the presented key against Davish's file, which decides when
// it knows the host, and otherwise against OpenSSH's files. An unknown host and
// a changed key both fail the handshake; the caller decides what to tell the
// user from res.
func (h *HostKeys) callback(res *hostKeyResult) (ssh.HostKeyCallback, error) {
	if err := h.ensureFile(); err != nil {
		return nil, err
	}
	check, err := knownhosts.New(h.path)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot read Davish's known_hosts", fmt.Errorf("load known_hosts: %w", err))
	}
	others := h.opensshChecks()
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		lower := lowerHost(hostname)
		verdicts := make([]verdict, len(others))
		for i, o := range others {
			verdicts[i] = o.result(lower, remote, key)
			// A revoked key is refused wherever it is pinned: @revoked is
			// about the key, not the host.
			if v := verdicts[i]; v.revoked != nil {
				return res.refusedBy(*v.revoked, true)
			}
		}
		err := check(hostname, remote, key)
		var ke *knownhosts.KeyError
		switch {
		case err == nil:
			return nil
		case errors.As(err, &ke) && len(ke.Want) > 0:
			res.changed, res.presented = true, key
			return errHostKeyChanged
		case !errors.As(err, &ke):
			return err
		}
		// Davish's file does not know the host.
		var conflict *knownhosts.KnownKey
		for _, v := range verdicts {
			if v.matched {
				return nil
			}
			if conflict == nil && len(v.want) > 0 {
				conflict = &v.want[0]
			}
		}
		if conflict != nil {
			return res.refusedBy(*conflict, false)
		}
		res.unknown = key
		return errHostKeyUnknown
	}, nil
}

var (
	errHostKeyUnknown = errors.New("host key unknown")
	errHostKeyChanged = errors.New("host key changed")
)

// algorithms lists the key types to ask addr for. Davish's pinned types come
// first; else the types OpenSSH knows for the host; else Ed25519 followed by
// the rest and ssh-rsa, so a new host shows the fingerprint ssh shows. Without this a
// server offering another key type would look like a changed key. Never nil.
func (h *HostKeys) algorithms(addr string) ([]string, error) {
	pinned, err := h.pinnedAlgorithms(addr)
	if err != nil {
		return nil, err
	}
	if len(pinned) > 0 {
		return pinned, nil
	}
	if known := h.opensshAlgorithms(addr); len(known) > 0 {
		return known, nil
	}
	algos := []string{ssh.KeyAlgoED25519}
	for _, a := range ssh.SupportedAlgorithms().HostKeys {
		if a != ssh.KeyAlgoED25519 {
			algos = append(algos, a)
		}
	}
	// Old devices offer only ssh-rsa with SHA-1 signatures, which the
	// library's default list asked for too: last, so any other type wins.
	return append(algos, ssh.KeyAlgoRSA), nil
}

func (h *HostKeys) pinnedAlgorithms(addr string) ([]string, error) {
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

// opensshAlgorithms asks OpenSSH's files which key types they hold for addr by
// checking a key that is in none of them: the failure lists the known keys,
// which also covers hashed names and [host]:port.
func (h *HostKeys) opensshAlgorithms(addr string) []string {
	checks := h.opensshChecks()
	if len(checks) == 0 {
		return nil
	}
	h.probeOnce.Do(func() {
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return
		}
		h.probe, _ = ssh.NewPublicKey(pub)
	})
	if h.probe == nil {
		return nil
	}
	var algos []string
	for _, c := range checks {
		for _, w := range c.result(lowerHost(addr), probeAddr(addr), h.probe).want {
			for _, a := range algosFor(w.Key.Type()) {
				if !slices.Contains(algos, a) {
					algos = append(algos, a)
				}
			}
		}
	}
	return algos
}

// probeAddr is the net.Addr the known_hosts check wants alongside a hostname.
type probeAddr string

func (probeAddr) Network() string  { return "tcp" }
func (a probeAddr) String() string { return string(a) }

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

// KnownLines are the known_hosts lines of the keys pinned for addr
// (host:port), written for that address: what another ssh client, such as a
// GitHub Actions runner, should trust for it.
func (h *HostKeys) KnownLines(addr string) ([]string, error) {
	data, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot read Davish's known_hosts", fmt.Errorf("read known_hosts: %w", err))
	}
	want := knownhosts.Normalize(addr)
	var out []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		marker, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
		if err != nil || marker != "" {
			continue
		}
		if ok, _ := entryFor(marker, hosts, want); ok {
			out = append(out, knownhosts.Line([]string{want}, key))
		}
	}
	return out, nil
}
