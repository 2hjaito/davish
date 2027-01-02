// Package store persists non-secret config as JSON and secrets in the OS keychain.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"davish/internal/apperr"
)

// AuthMethod is how the app authenticates to a server.
type AuthMethod string

// Supported auth methods, tried as configured per server (see conn).
const (
	AuthAgent    AuthMethod = "agent"
	AuthKey      AuthMethod = "key"
	AuthPassword AuthMethod = "password"
	// AuthAccess logs in with a Davish Access certificate (ADR 0051): a key
	// made on this device and a short-lived certificate from the server's
	// owner, both in the keychain (SecretAccessKey, SecretAccessCert).
	AuthAccess AuthMethod = "access"
)

// Protocol is how Davish uses the SSH connection. Empty and "ssh" are a
// full login: a shell and every app. "sftp" opens only the SFTP subsystem
// and never a shell, for accounts that allow nothing else (ForceCommand
// internal-sftp). Servers saved before this field existed have it empty,
// which is a full login.
type Protocol string

const (
	// ProtocolSSH is a full login: a shell and every app. Empty means the same.
	ProtocolSSH Protocol = "ssh"
	// ProtocolSFTP opens only the SFTP subsystem and never a shell.
	ProtocolSFTP Protocol = "sftp"
	// ProtocolRDP opens the computer's own Remote Desktop client. Davish
	// does not speak RDP itself, and does not open an SSH session.
	ProtocolRDP Protocol = "rdp"
)

// Server is one saved server. It never holds a secret: passwords and key
// passphrases live in the keychain (see Secrets).
type Server struct {
	ID   string     `json:"id"`
	Name string     `json:"name"`
	Host string     `json:"host"`
	Port int        `json:"port"`
	User string     `json:"user"`
	Auth AuthMethod `json:"auth"`
	// KeyPath points at the user's private key; the key itself is never copied.
	KeyPath string `json:"keyPath,omitempty"`
	// Color tints the server's dot and its tag chip.
	Color string `json:"color,omitempty"`
	// Tag is a short label for the environment (local, staging, prod…), shown
	// next to the name so the wrong server is harder to open by mistake.
	Tag string `json:"tag,omitempty"`
	// Group is the folder the server is listed under in All servers (one
	// level, by name); servers with the same Group sit together.
	Group string `json:"group,omitempty"`
	// Notes is the user's own text about the server, in Markdown: what runs
	// there, who it is for. Kept here as typed; not meant for secrets, which
	// go to the keychain with the login.
	Notes string `json:"notes,omitempty"`
	// JumpID is the saved server to connect through (ProxyJump); that
	// server may jump through another, forming a chain.
	JumpID string `json:"jumpID,omitempty"`
	// ProxyCommand is ssh's ProxyCommand: a shell command whose stdin and
	// stdout carry the SSH traffic instead of a TCP connection, for servers
	// reached through a WebSocket, a jump with no direct route and the like.
	// Davish runs it with the same %h/%p/%r token expansion as OpenSSH.
	ProxyCommand string `json:"proxyCommand,omitempty"`
	// ProxyTrust is the ProxyHash of the proxy command the user typed or
	// confirmed. A command whose hash is not this one does not run (ADR 0031):
	// it came from an import or a file, not from the user. Save sets it; a
	// value arriving with the server is never believed.
	ProxyTrust string `json:"proxyTrust,omitempty"`
	// ControlPath, when set, makes Davish attach to an OpenSSH ControlMaster
	// socket the user started (ssh -M -S <path>) instead of logging in itself.
	// OpenSSH then does the authentication and host key check. Empty is the
	// normal login. Unix only.
	ControlPath string `json:"controlPath,omitempty"`
	// Distro is which logo the server gets: "ubuntu", "debian", "windows",
	// "macos"… or "linux" for a distribution without its own. Davish finds
	// it when the server connects (SetDistro); Save never takes it from the
	// caller, so editing a server keeps it.
	Distro string `json:"distro,omitempty"`
	// MAC is the address of the card the server's default route leaves
	// through, for Wake-on-LAN. Davish reads it when a Linux server
	// connects (SetMAC); like Distro, Save never takes it from the caller.
	MAC string `json:"mac,omitempty"`
	// UpdatedAt (RFC 3339, UTC) and Version say when and how often the user
	// changed this server. Save sets them; an import keeps the ones it
	// carries. They let a merge tell which copy of a server is newer
	// (ADR 0041). Servers saved before they existed have neither.
	UpdatedAt string `json:"updatedAt,omitempty"`
	Version   int    `json:"version,omitempty"`
	// Protocol is SSH (empty or "ssh"), SFTP-only ("sftp"), or Remote Desktop
	// ("rdp"). Empty is the full login every server had before the field existed.
	Protocol Protocol `json:"protocol,omitempty"`
	// Domain is the Windows domain for an RDP login. Empty means the
	// username is used as typed. It is not a secret.
	Domain string `json:"domain,omitempty"`
	// Kind is what the server is: an SSH host (empty or "ssh"), or a WSL
	// distribution on this Windows computer ("wsl"). A server saved before
	// the field existed has none, which is an SSH host.
	Kind Kind `json:"kind,omitempty"`
	// WSLDistro is the distribution name exactly as wsl.exe lists it
	// ("Ubuntu-22.04"), for a WSL host. It is the only thing that says where
	// commands go: there is no host, port, login or key.
	WSLDistro string `json:"wslDistro,omitempty"`
}

// Kind is what a saved server is. Empty and "ssh" are the same thing: the
// full SSH login every server had before the field existed.
type Kind string

const (
	// KindSSH is a host reached over SSH. Stored as empty.
	KindSSH Kind = "ssh"
	// KindWSL is a distribution of Windows Subsystem for Linux on this
	// computer, reached with wsl.exe: no sshd, so no SFTP, tunnel or PTY.
	KindWSL Kind = "wsl"
)

// SFTPOnly reports whether Davish must not run a command on this server.
func (s Server) SFTPOnly() bool { return s.Protocol == ProtocolSFTP }

// RDP reports whether this server opens in the system Remote Desktop client.
func (s Server) RDP() bool { return s.Protocol == ProtocolRDP }

// WSL reports whether this server is a WSL distribution on this computer.
func (s Server) WSL() bool { return s.Kind == KindWSL }

// file is the on-disk layout of servers.json. Slice order is display order.
type file struct {
	Version int      `json:"version"`
	Servers []Server `json:"servers"`
}

const (
	fileVersion = 1
	serversFile = "servers.json"
	defaultPort = 22
	maxTagLen   = 24
	maxGroupLen = 40
	// maxNotesLen bounds a server's notes, in characters.
	maxNotesLen = 20000
	// maxProxyCommandLen keeps a typo or a paste from turning servers.json
	// into a command dump; ssh's own commands stay far below this.
	maxProxyCommandLen = 2048
)

// Store reads and writes servers.json in dir.
type Store struct {
	dir     string
	secrets *Secrets

	// mu serializes read-modify-write cycles on servers.json.
	mu sync.Mutex
	// changed is told after every write of servers.json (sync, S6).
	changed atomic.Pointer[func()]
}

// OnChange calls f after every successful write of servers.json. f runs
// with the store's lock held, so it must return at once and never call the
// store; sync's engine only signals a channel.
func (s *Store) OnChange(f func()) { s.changed.Store(&f) }

// New returns a Store keeping its files in dir and secrets in secrets.
func New(dir string, secrets *Secrets) *Store {
	return &Store{dir: dir, secrets: secrets}
}

// Servers returns all saved servers in display order.
func (s *Store) Servers(ctx context.Context) ([]Server, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return nil, err
	}
	return f.Servers, nil
}

// Server returns one saved server, or NOT_FOUND.
func (s *Store) Server(ctx context.Context, id string) (Server, error) {
	all, err := s.Servers(ctx)
	if err != nil {
		return Server{}, err
	}
	i := slices.IndexFunc(all, func(x Server) bool { return x.ID == id })
	if i < 0 {
		return Server{}, apperr.New(apperr.NotFound, "server not found")
	}
	return all[i], nil
}

// ProxyHash is the SHA-256 of a proxy command, in hex: what ProxyTrust holds
// and what the user confirms.
func ProxyHash(command string) string {
	sum := sha256.Sum256([]byte(command))
	return hex.EncodeToString(sum[:])
}

// proxyTrust works out the ProxyTrust of srv, replacing whatever came with
// it: the trust it already had when the command is unchanged, nothing
// otherwise. A save never confirms a command, whoever says it was typed:
// only ConfirmProxy does, after the user saw it (ADR 0031).
func proxyTrust(old *Server, srv Server) string {
	if srv.ProxyCommand != "" && old != nil && old.ProxyCommand == srv.ProxyCommand {
		return old.ProxyTrust
	}
	return ""
}

// stamp is the UpdatedAt and Version of a server saved now, after one that
// had version prev.
func stamp(prev int) (string, int) {
	return time.Now().UTC().Format(time.RFC3339), prev + 1
}

// Save adds srv, or replaces the server with the same ID. A new server gets
// an ID and goes to the end of the list. It returns the stored server.
func (s *Store) Save(ctx context.Context, srv Server) (Server, error) {
	if err := ctx.Err(); err != nil {
		return Server{}, err
	}
	srv = normalize(srv)
	if err := validate(srv); err != nil {
		return Server{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return Server{}, err
	}
	if srv.ID == "" {
		if srv.ID, err = newID(); err != nil {
			return Server{}, err
		}
		srv.ProxyTrust = proxyTrust(nil, srv)
		srv.MAC = "" // learned when it connects, never taken from the caller
		srv.UpdatedAt, srv.Version = stamp(0)
		f.Servers = append(f.Servers, srv)
	} else {
		i := slices.IndexFunc(f.Servers, func(x Server) bool { return x.ID == srv.ID })
		if i < 0 {
			return Server{}, apperr.New(apperr.NotFound, "server not found")
		}
		srv.Distro = f.Servers[i].Distro
		srv.MAC = f.Servers[i].MAC
		srv.ProxyTrust = proxyTrust(&f.Servers[i], srv)
		srv.UpdatedAt, srv.Version = stamp(f.Servers[i].Version)
		f.Servers[i] = srv
	}
	if err := s.write(f); err != nil {
		return Server{}, err
	}
	return srv, nil
}

// ConfirmProxy records that the user confirmed the proxy command of server
// id, whose ProxyHash is hash. It refuses when the command is not the one
// that was shown, so a confirmation cannot cover another command.
func (s *Store) ConfirmProxy(ctx context.Context, id, hash string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(f.Servers, func(x Server) bool { return x.ID == id })
	if i < 0 {
		return apperr.New(apperr.NotFound, "server not found")
	}
	if f.Servers[i].ProxyCommand == "" || ProxyHash(f.Servers[i].ProxyCommand) != hash {
		return apperr.New(apperr.FSStale, "the proxy command changed since it was shown")
	}
	f.Servers[i].ProxyTrust = hash
	return s.write(f)
}

// SetDistro records which logo server id gets. It rewrites the file only
// when the value changed, and a server that is gone is not an error: the
// connection that found the distribution may outlive the server.
func (s *Store) SetDistro(ctx context.Context, id, distro string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(f.Servers, func(x Server) bool { return x.ID == id })
	if i < 0 || f.Servers[i].Distro == distro {
		return nil
	}
	f.Servers[i].Distro = distro
	return s.write(f)
}

// SetMAC remembers the server's MAC address for Wake-on-LAN, read when it
// connected; an unchanged one is not written again.
func (s *Store) SetMAC(ctx context.Context, id, mac string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(f.Servers, func(x Server) bool { return x.ID == id })
	if i < 0 || f.Servers[i].MAC == mac {
		return nil
	}
	f.Servers[i].MAC = mac
	return s.write(f)
}

// Delete removes the server and every secret stored for it.
func (s *Store) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(f.Servers, func(x Server) bool { return x.ID == id })
	if i < 0 {
		return apperr.New(apperr.NotFound, "server not found")
	}
	f.Servers = slices.Delete(f.Servers, i, i+1)
	// Servers that jumped through it now connect directly.
	for j := range f.Servers {
		if f.Servers[j].JumpID == id {
			f.Servers[j].JumpID = ""
		}
	}
	if err := s.write(f); err != nil {
		return err
	}
	// The config no longer references the server, so a leftover secret would
	// be unreachable; still report it so the user knows the keychain is dirty.
	return s.secrets.Forget(id)
}

// ForgetSecrets removes the passwords, passphrases and database logins of
// every saved server but keeps the servers: the app lock's reset (ADR 0007).
func (s *Store) ForgetSecrets(ctx context.Context) error {
	servers, err := s.Servers(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, srv := range servers {
		if err := s.secrets.Forget(srv.ID); err != nil {
			errs = append(errs, err)
		}
	}
	// The saved credentials' secrets too (ADR 0045): a reset leaves no
	// secret sealed with the forgotten lock.
	creds, err := s.CredentialSecretIDs(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	for _, id := range creds {
		if err := s.secrets.Forget(id); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

// Reorder sets the display order. ids must list every saved server once.
func (s *Store) Reorder(ctx context.Context, ids []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	byID := make(map[string]Server, len(f.Servers))
	for _, srv := range f.Servers {
		byID[srv.ID] = srv
	}
	if len(ids) != len(byID) {
		return apperr.New(apperr.InvalidInput, "order must list every server once")
	}
	ordered := make([]Server, 0, len(ids))
	for _, id := range ids {
		srv, ok := byID[id]
		if !ok {
			return apperr.New(apperr.InvalidInput, "order must list every server once")
		}
		delete(byID, id)
		ordered = append(ordered, srv)
	}
	f.Servers = ordered
	return s.write(f)
}

func (s *Store) path() string { return filepath.Join(s.dir, serversFile) }

// load reads servers.json; a missing file is an empty list.
func (s *Store) load() (file, error) {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return file{Version: fileVersion}, nil
	}
	if err != nil {
		return file{}, fmt.Errorf("read %s: %w", serversFile, err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return file{}, apperr.Wrap(apperr.StoreCorrupt, "servers.json is not valid JSON", err)
	}
	if f.Version > fileVersion {
		return file{}, apperr.New(apperr.StoreCorrupt, "servers.json was written by a newer version")
	}
	f.Version = fileVersion
	// Every record that leaves the store is normalized, so a file written by
	// another build reads the way this one means it: a WSL record whose kind
	// was written away still comes back as a distribution, not as an SSH host
	// with no host, login or auth.
	for i := range f.Servers {
		f.Servers[i] = normalize(f.Servers[i])
	}
	return f, nil
}

// write replaces servers.json atomically.
func (s *Store) write(f file) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", serversFile, err)
	}
	if err := writeAtomic(s.dir, serversFile, data); err != nil {
		return err
	}
	if f := s.changed.Load(); f != nil {
		(*f)()
	}
	return nil
}

// writeAtomic replaces dir/name: a crash leaves either the old or the new
// file, never a truncated one.
func writeAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*.davish-tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename

	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("sync %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

func normalize(srv Server) Server {
	srv.Name = strings.TrimSpace(srv.Name)
	srv.Host = strings.TrimSpace(srv.Host)
	srv.User = strings.TrimSpace(srv.User)
	srv.KeyPath = strings.TrimSpace(srv.KeyPath)
	srv.JumpID = strings.TrimSpace(srv.JumpID)
	srv.ProxyCommand = strings.TrimSpace(srv.ProxyCommand)
	srv.ControlPath = strings.TrimSpace(srv.ControlPath)
	srv.Protocol = Protocol(strings.ToLower(strings.TrimSpace(string(srv.Protocol))))
	// "ssh" is the default. Leaving it empty keeps a server saved before
	// the field existed identical on disk, and a re-save of one does too.
	if srv.Protocol == ProtocolSSH {
		srv.Protocol = ""
	}
	srv.Domain = strings.TrimSpace(srv.Domain)
	srv.Tag = strings.Join(strings.Fields(srv.Tag), " ")
	srv.Group = strings.Join(strings.Fields(srv.Group), " ")
	srv.Kind = Kind(strings.ToLower(strings.TrimSpace(string(srv.Kind))))
	srv.WSLDistro = strings.Join(strings.Fields(srv.WSLDistro), " ")
	// A record that names a distribution but has lost its kind is a WSL one
	// whose "kind" a build without the field wrote away: it has no host, no
	// login and no auth to be an SSH host with, and read as one it fails at
	// connect with "unknown auth method". Recover it instead of refusing.
	if srv.Kind == "" && srv.WSLDistro != "" && srv.Host == "" && srv.User == "" && srv.Auth == "" {
		srv.Kind = KindWSL
	}
	// "ssh" is the default here too: a server saved before the kind existed
	// stays an SSH host on disk, and a re-save of one does not add a field.
	if srv.Kind == KindSSH {
		srv.Kind = ""
	}
	if srv.WSL() {
		// A WSL distribution is on this computer: there is no host to reach,
		// port to dial, login to make or key to offer, and no jump, proxy or
		// control socket on the way. Anything that came with the record is
		// dropped rather than carried around.
		srv.Host, srv.Port, srv.User, srv.Auth = "", 0, "", ""
		srv.KeyPath, srv.JumpID, srv.ProxyCommand, srv.ProxyTrust = "", "", "", ""
		srv.ControlPath, srv.Protocol, srv.Domain = "", "", ""
		return srv
	}
	srv.WSLDistro = ""
	if srv.Port == 0 {
		if srv.RDP() {
			srv.Port = 3389
		} else {
			srv.Port = defaultPort
		}
	}
	if srv.RDP() {
		// RDP has no key, jump, or proxy. The password, if any, is the
		// keychain password. Auth is password so a missing key path is
		// not an error when the user leaves the password for the client to ask.
		srv.Auth = AuthPassword
		srv.KeyPath = ""
		srv.JumpID = ""
		srv.ProxyCommand = ""
		srv.ControlPath = ""
		srv.ProxyTrust = ""
	}
	if srv.Auth != AuthKey {
		srv.KeyPath = ""
	}
	return srv
}

var (
	// hostname follows RFC 1123 labels; IP literals are checked separately.
	hostname = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
	// username is a login name: portable POSIX, plus "@" for directory
	// accounts such as macOS or SSSD logins named after an email address,
	// and "+" and "\" for the SSH proxies of privileged-access managers,
	// which carry the account and target in the login:
	// DOMAIN\user+account+target (#401). It only goes to SSH's login; a
	// ProxyCommand's %r refuses "+" and "\" (safeProxyValue). The leading
	// letter or "_" keeps it from ever reading as an option.
	username = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.@+\\-]{0,127}$`)
	hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	// domainName is a Windows domain or realm. It is not a secret. A
	// backslash is refused so the user and the domain stay separate fields.
	domainName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,63}$`)
	// wslDistro is a distribution name as wsl.exe lists it: letters, digits,
	// spaces (Ubuntu 22.04 in a custom registration) and the punctuation the
	// stock names use. It goes to wsl.exe as a single argument, so what
	// matters is that it stays a name.
	wslDistro = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._@+-]{0,63}$`)
)

// ValidHost reports whether host is a hostname or IP literal Save accepts.
func ValidHost(host string) bool {
	return net.ParseIP(host) != nil || hostname.MatchString(host)
}

// ValidUser reports whether user is a login name Save accepts.
func ValidUser(user string) bool { return username.MatchString(user) }

// ValidWSLDistro reports whether name can be a WSL distribution name. wsl.exe
// takes it as one argument of its own, so the check is for a name and not a
// command line: no leading dash, no quotes, no control characters.
func ValidWSLDistro(name string) bool { return wslDistro.MatchString(name) }

// Check runs the validation Save applies, after normalizing, without saving.
func Check(srv Server) error { return validate(normalize(srv)) }

func validate(srv Server) error {
	invalid := func(msg string) error { return apperr.New(apperr.InvalidInput, msg) }
	if srv.Name == "" || len(srv.Name) > 64 {
		return invalid("name must be 1-64 characters")
	}
	if srv.WSL() {
		return validateWSL(srv, invalid)
	}
	switch {
	case !ValidHost(srv.Host):
		return invalid("host must be a hostname or IP address")
	case srv.Port < 1 || srv.Port > 65535:
		return invalid("port must be 1-65535")
	case !ValidUser(srv.User):
		return invalid("user is not a valid login name")
	case srv.Auth != AuthAgent && srv.Auth != AuthKey && srv.Auth != AuthPassword && srv.Auth != AuthAccess:
		return invalid("unknown auth method")
	case srv.Auth == AuthAccess && (!strings.HasPrefix(srv.User, "davish-") || srv.ProxyCommand != "" || srv.ControlPath != ""):
		return invalid("an access login is a davish- account reached directly or through a jump server")
	case srv.Auth == AuthKey && srv.KeyPath == "":
		return invalid("key auth needs a key path")
	case srv.JumpID != "" && srv.JumpID == srv.ID:
		return invalid("a server cannot jump through itself")
	case srv.ProxyCommand != "" && len(srv.ProxyCommand) > maxProxyCommandLen:
		return invalid("proxy command is too long")
	case srv.ProxyCommand != "" && strings.ContainsFunc(srv.ProxyCommand, unicode.IsControl):
		return invalid("proxy command must not contain control characters")
	case srv.ProxyCommand != "" && strings.ContainsFunc(srv.ProxyCommand, hidesText):
		return invalid("proxy command must not contain invisible or direction-changing characters")
	case srv.ProxyCommand != "" && srv.JumpID != "":
		return invalid("a proxy command and a jump server cannot be combined")
	case srv.ProxyCommand != "" && srv.ControlPath != "":
		return invalid("a proxy command and a control socket cannot be combined")
	case srv.ControlPath != "" && srv.JumpID != "":
		return invalid("a control socket and a jump server cannot be combined")
	case srv.ControlPath != "" && !strings.HasPrefix(srv.ControlPath, "/") && !strings.HasPrefix(srv.ControlPath, "~/"):
		return invalid("control socket path must be absolute or start with ~/")
	case len(srv.ControlPath) > 1024:
		return invalid("control socket path is too long")
	case srv.Protocol != "" && srv.Protocol != ProtocolSFTP && srv.Protocol != ProtocolRDP:
		return invalid("unknown connection type")
	case srv.Domain != "" && !domainName.MatchString(srv.Domain):
		return invalid("domain is not a valid Windows domain")
	}
	return validateLabels(srv, invalid)
}

// validateWSL checks a WSL host: the name of a distribution, and nothing
// that a login over the network would need.
func validateWSL(srv Server, invalid func(string) error) error {
	switch {
	case !ValidWSLDistro(srv.WSLDistro):
		return invalid("distribution must be a name wsl.exe lists")
	case srv.Host != "" || srv.Port != 0 || srv.User != "" || srv.Auth != "":
		return invalid("a WSL host has no host, port, login or auth method")
	case srv.KeyPath != "" || srv.JumpID != "" || srv.ProxyCommand != "" || srv.ControlPath != "":
		return invalid("a WSL host has no key, jump server, proxy command or control socket")
	case srv.Protocol != "" || srv.Domain != "":
		return invalid("a WSL host has no connection type or domain")
	}
	return validateLabels(srv, invalid)
}

// validateLabels checks what every kind of server carries: its colour, tag,
// group and notes.
func validateLabels(srv Server, invalid func(string) error) error {
	switch {
	case srv.Color != "" && !hexColor.MatchString(srv.Color):
		return invalid("color must be #rrggbb")
	case utf8.RuneCountInString(srv.Tag) > maxTagLen || strings.ContainsFunc(srv.Tag, unicode.IsControl):
		return invalid("tag must be at most 24 characters")
	case utf8.RuneCountInString(srv.Group) > maxGroupLen || strings.ContainsFunc(srv.Group, unicode.IsControl):
		return invalid("group must be at most 40 characters")
	case utf8.RuneCountInString(srv.Notes) > maxNotesLen || strings.ContainsFunc(srv.Notes, notesControl):
		return invalid("notes must be at most 20000 characters")
	}
	return nil
}

func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate server id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// hidesText tells a format character (Unicode Cf): zero-width ones,
// direction marks, embeddings and isolates, word joiners, tag characters.
// They make the text shown differ from the text that runs.
func hidesText(r rune) bool {
	return unicode.Is(unicode.Cf, r)
}

// notesControl is a control character notes may not hold: line breaks and
// tabs are text.
func notesControl(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r'
}
