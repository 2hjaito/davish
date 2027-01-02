// Package conn keeps one SSH client per server, shared by every app, with
// host key pinning, keepalive and automatic reconnects.
package conn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/platform"
	"davish/internal/store"
	"davish/internal/wol"
	"davish/internal/wsl"
)

// State is a server's connection state, as shown in the UI.
type State string

// Connection states sent in conn:status.
const (
	StateDisconnected State = "disconnected"
	StateConnecting   State = "connecting"
	StateConnected    State = "connected"
	StateReconnecting State = "reconnecting"
	StateFailed       State = "failed"
)

// Status is the conn:status payload.
type Status struct {
	ServerID string        `json:"serverID"`
	State    State         `json:"state"`
	Error    *apperr.Error `json:"error,omitempty"`
	// Detail is the technical cause of Error, home directory hidden, for
	// the error dialog's "copy" box. Never a secret: causes here are SSH,
	// key parsing and file errors.
	Detail string `json:"detail,omitempty"`
	// RemoveCommand is the ssh-keygen -R line that drops a stale OpenSSH
	// known_hosts entry after a reinstall. Shown in the error dialog only:
	// it names the host and the file, so it stays out of Detail and of the
	// bug-report box, which must hold no host, user or path.
	RemoveCommand string `json:"removeCommand,omitempty"`
	// HostKeyRevoked is set when OpenSSH marked the key @revoked. No
	// removal command is offered: dropping that line would undo a revocation.
	HostKeyRevoked bool `json:"hostKeyRevoked,omitempty"`
	// Platform is the server's OS once it is known; the UI greys out the
	// apps that do not run there.
	Platform platform.OS `json:"platform,omitempty"`
	// Distro is the logo key of the server's system ("ubuntu", "windows"…)
	// once it is known (platform.Distro).
	Distro string `json:"distro,omitempty"`
}

// HostKeyPrompt is the conn:hostkey-prompt payload: the UI shows it and
// answers with AcceptHostKey.
type HostKeyPrompt struct {
	ServerID    string `json:"serverID"`
	Host        string `json:"host"`
	KeyType     string `json:"keyType"`
	Fingerprint string `json:"fingerprint"`
}

// ServerSource looks up saved servers.
type ServerSource interface {
	Server(ctx context.Context, id string) (store.Server, error)
}

// SecretSource reads passwords and passphrases.
type SecretSource interface {
	Get(serverID string, kind store.SecretKind) (string, error)
}

// Emitter pushes events to the frontend.
type Emitter interface {
	Emit(name string, payload any)
}

// Options tunes timing; zero values take the defaults from ARCHITECTURE.md.
type Options struct {
	DialTimeout       time.Duration // default 10s
	KeepaliveInterval time.Duration // default 15s
	KeepaliveMisses   int           // default 3
	BackoffMin        time.Duration // default 1s
	BackoffMax        time.Duration // default 30s
	// DetectPlatform asks a connected server what it runs; nil takes the
	// real probe. Tests set it to make detection slow or instant.
	DetectPlatform func(ctx context.Context, client *ssh.Client) platform.OS
	// DetectDistro gives the logo key of a connected server whose OS is
	// known; nil takes a read of /etc/os-release.
	DetectDistro func(ctx context.Context, client *ssh.Client, os platform.OS) string
	// AccessSigner gives the key and certificate a Davish Access login
	// uses (access.Signer, ADR 0051); nil refuses such logins.
	AccessSigner func(secrets SecretSource, serverID string, now time.Time) (ssh.Signer, error)
	// Ready, when set, is told of each new connection once its system was
	// asked for; distro is "" when unknown. It runs in the background.
	Ready func(id, distro string)
	// ListWSL lists the WSL distributions of this computer; nil asks
	// wsl.exe. Tests set it, since no test on Linux has one.
	ListWSL func(ctx context.Context) ([]string, error)
}

func (o Options) withDefaults() Options {
	def := func(d *time.Duration, v time.Duration) {
		if *d == 0 {
			*d = v
		}
	}
	def(&o.DialTimeout, 10*time.Second)
	def(&o.KeepaliveInterval, 15*time.Second)
	def(&o.BackoffMin, time.Second)
	def(&o.BackoffMax, 30*time.Second)
	if o.KeepaliveMisses == 0 {
		o.KeepaliveMisses = 3
	}
	return o
}

// Manager owns every server connection.
type Manager struct {
	servers  ServerSource
	secrets  SecretSource
	hostKeys *HostKeys
	emit     Emitter
	log      *slog.Logger
	opts     Options

	root context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup

	// mu guards conns, pending and changed.
	mu      sync.Mutex
	conns   map[string]*link
	pending map[string]pendingKey
	// changed holds the key a server showed when it no longer matched the
	// pinned one, until the person replaces it or gives up.
	changed map[string]pendingKey
}

// link is one server's connection and the goroutine supervising it.
type link struct {
	state  State
	client *ssh.Client // nil unless connected
	cancel context.CancelFunc
	// sftp is opened on first use over client and dropped with it.
	sftp *sftp.Client
	// plat holds the server's OS. Detection runs in the background after
	// the connection is reported up, and the answer survives reconnects,
	// since the server stays the same machine.
	plat *platform.Cell
	// distro is the logo key found with plat; empty until it is known.
	distro string
	// wslDistro is set when this server is a WSL distribution on this
	// computer: commands go through wsl.exe, and there is no SSH client,
	// no SFTP and nothing to keep alive.
	wslDistro string
	// sftpOnly is set when the server must never run a command. Detection,
	// which opens a shell, stays off for the life of this link.
	sftpOnly bool
}

// pendingKey is a host key shown to the user and not yet accepted.
type pendingKey struct {
	addr string
	key  ssh.PublicKey
}

// NewManager wires the manager; call Close on shutdown.
func NewManager(servers ServerSource, secrets SecretSource, hostKeys *HostKeys, emit Emitter, log *slog.Logger, opts Options) *Manager {
	root, stop := context.WithCancel(context.Background())
	m := &Manager{
		servers:  servers,
		secrets:  secrets,
		hostKeys: hostKeys,
		emit:     emit,
		log:      log,
		opts:     opts.withDefaults(),
		root:     root,
		stop:     stop,
		conns:    map[string]*link{},
		pending:  map[string]pendingKey{},
		changed:  map[string]pendingKey{},
	}
	if m.opts.DetectPlatform == nil {
		m.opts.DetectPlatform = m.detectPlatform
	}
	if m.opts.DetectDistro == nil {
		m.opts.DetectDistro = m.detectDistro
	}
	if m.opts.ListWSL == nil {
		m.opts.ListWSL = wsl.List
	}
	return m
}

// Connect opens the connection if it is not already up. It returns once
// the first attempt succeeds or fails; later drops reconnect on their own.
// The connection's lifetime hangs off the manager, not ctx: it must outlive
// the call that opened it.
func (m *Manager) Connect(ctx context.Context, id string) error { //nolint:contextcheck // see above
	if srv, err := m.servers.Server(ctx, id); err == nil {
		switch {
		case srv.RDP():
			return apperr.New(apperr.InvalidInput, "an RDP server opens in Remote Desktop, not over SSH")
		case srv.WSL():
			return m.connectWSL(ctx, id, srv)
		}
	}
	m.mu.Lock()
	if l, ok := m.conns[id]; ok && l.state != StateFailed {
		m.mu.Unlock()
		return nil
	}
	lctx, cancel := context.WithCancel(m.root)
	l := &link{state: StateConnecting, cancel: cancel, plat: platform.NewCell()}
	m.conns[id] = l
	m.mu.Unlock()
	m.publish(id, StateConnecting, nil)

	// Disconnect cancels lctx, and that also ends a handshake still waiting
	// on the agent: otherwise a Connect right after would put a second
	// signing request in front of the agent while the first still waits
	// (#332).
	dctx, stopDial := context.WithCancel(ctx)
	unhook := context.AfterFunc(lctx, stopDial) //nolint:contextcheck // lctx is the link's, so Disconnect reaches the dial; ctx still bounds it through dctx
	client, err := m.dial(dctx, id)
	unhook()
	stopDial()
	if err != nil {
		cancel()
		if !m.setFailed(id, l, err) {
			return apperr.New(apperr.ConnNotConnected, "disconnected while connecting")
		}
		return err
	}

	// A lookup that fails is treated as a full login: refusing commands on
	// a server we cannot see would hide a bug.
	sftpOnly := false
	if srv, err := m.servers.Server(ctx, id); err == nil {
		sftpOnly = srv.SFTPOnly()
	}

	m.mu.Lock()
	if m.conns[id] != l { // disconnected while dialing
		m.mu.Unlock()
		client.Close() //nolint:errcheck,gosec // unwanted connection
		return apperr.New(apperr.ConnNotConnected, "disconnected while connecting")
	}
	l.state, l.client = StateConnected, client
	l.sftpOnly = sftpOnly
	cell := l.plat
	m.mu.Unlock()
	if sftpOnly {
		// An answer now, so WaitPlatform does not sit out the probe that
		// this server must not run. Unknown is that answer: there is no OS
		// to learn without a shell.
		cell.Set(platform.Unknown)
	}
	// Connected first: a probe that hangs on a slow login shell must not
	// hold up every connect. The OS follows in a second conn:status.
	m.publish(id, StateConnected, nil)
	m.log.Info("connected", "server", id, "sftpOnly", sftpOnly)

	m.wg.Add(1)
	if !sftpOnly {
		m.wg.Add(1)
		go m.detect(lctx, id, l, client, cell) //nolint:contextcheck // the link's context, not the caller's, which ends when Connect returns
	} else if m.opts.Ready != nil {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.opts.Ready(id, "")
		}()
	}
	go func() {
		defer m.wg.Done()
		m.supervise(lctx, id, l, client)
	}()
	return nil
}

// SFTPOnly reports whether server id is saved as SFTP-only, so no command
// may run on it. File operations that can be done with the SFTP subsystem
// use this to stay off the shell.
func (m *Manager) SFTPOnly(id string) bool { return m.sftpOnly(id) }

// sftpOnly reports whether server id is saved as SFTP-only.
func (m *Manager) sftpOnly(id string) bool {
	srv, err := m.servers.Server(context.Background(), id)
	return err == nil && srv.SFTPOnly()
}

// connectWSL opens server id, a WSL distribution of this computer. There is
// no login to make: wsl.exe is already here. The saved distribution is
// checked against what wsl.exe lists, so a renamed or unregistered one says
// so at once instead of failing on its first command. Nothing supervises
// the link and no keepalive runs, since no connection can drop; the OS is
// known (Linux) and the logo comes from the distribution's name.
func (m *Manager) connectWSL(ctx context.Context, id string, srv store.Server) error {
	m.mu.Lock()
	prev, had := m.conns[id]
	if had && prev.state == StateConnected && prev.wslDistro == srv.WSLDistro {
		m.mu.Unlock()
		return nil
	}
	l := &link{state: StateConnecting, plat: platform.NewCell(), wslDistro: srv.WSLDistro}
	m.conns[id] = l
	m.mu.Unlock()
	if had {
		// The server was an SSH host until now, or its link was down: that
		// connection is no longer the one to use, and its supervisor must not
		// bring it back.
		if prev.cancel != nil {
			prev.cancel()
		}
		if prev.client != nil {
			prev.client.Close() //nolint:errcheck,gosec // replaced by the distribution
		}
	}
	m.publish(id, StateConnecting, nil)

	dctx, stop := context.WithTimeout(ctx, m.opts.DialTimeout)
	defer stop()
	var err error
	switch names, lerr := m.opts.ListWSL(dctx); {
	case lerr != nil:
		err = lerr
	case !slices.Contains(names, srv.WSLDistro):
		err = apperr.New(apperr.WSLDistroMissing, "this computer has no WSL distribution called "+srv.WSLDistro)
	}
	if err != nil {
		if !m.setFailed(id, l, err) {
			return apperr.New(apperr.ConnNotConnected, "disconnected while connecting")
		}
		return err
	}

	distro := platform.LogoForWSLDistro(srv.WSLDistro)
	cell := platform.NewCell()
	cell.Set(platform.Linux)
	m.mu.Lock()
	if m.conns[id] != l { // disconnected while listing
		m.mu.Unlock()
		return apperr.New(apperr.ConnNotConnected, "disconnected while connecting")
	}
	l.state, l.plat, l.distro = StateConnected, cell, distro
	m.mu.Unlock()
	if saver, ok := m.servers.(distroSaver); ok && distro != "" {
		// Remembering the logo must not hold the open up: the write gets the
		// dial budget and its failure only reaches the log.
		sctx, stop := context.WithTimeout(ctx, m.opts.DialTimeout)
		if serr := saver.SetDistro(sctx, id, distro); serr != nil {
			m.log.Warn("could not save the distribution", "server", id, "err", serr)
		}
		stop()
	}
	m.publish(id, StateConnected, nil)
	m.log.Info("wsl distribution open", "server", id, "distro", srv.WSLDistro)
	if m.opts.Ready != nil {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.opts.Ready(id, distro)
		}()
	}
	return nil
}

// Shell returns the way commands run on server id: an SSH session, or
// wsl.exe in a WSL distribution, which is what makes every app built on
// audit.Runner work there unchanged. A server that is not connected has no
// shell, and a WSL one is asked for its distribution rather than a client.
func (m *Manager) Shell(id string) (audit.Shell, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.conns[id]
	if !ok || l.state != StateConnected {
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	}
	if l.wslDistro != "" {
		return wsl.NewShell(l.wslDistro), nil
	}
	if l.client == nil {
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	}
	if l.sftpOnly {
		return nil, apperr.New(apperr.SFTPOnly, "this server is SFTP-only and runs no commands")
	}
	return audit.NewSSHShell(l.client), nil
}

// Disconnect closes the connection and stops reconnecting.
func (m *Manager) Disconnect(id string) {
	m.mu.Lock()
	l, ok := m.conns[id]
	delete(m.conns, id)
	var client *ssh.Client
	if ok {
		// Read under the lock: supervise swaps l.client when the link
		// drops or comes back.
		client = l.client
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	if l.cancel != nil {
		l.cancel()
	}
	if client != nil {
		client.Close() //nolint:errcheck,gosec // closing anyway
	}
	m.publish(id, StateDisconnected, nil)
}

// DisconnectAll disconnects every server and stops reconnecting them; the
// Manager stays usable, unlike after Close.
func (m *Manager) DisconnectAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.conns))
	for id := range m.conns {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Disconnect(id)
	}
}

// Client returns the live client, or CONN_NOT_CONNECTED. An SFTP-only server
// never hands its client out: every command, terminal and tunnel goes
// through here, and none of them may open a session on that server.
// The flag is the one Connect stored on the link. This is not a reason to
// read servers.json; Monitor calls Client on every sample.
// A WSL distribution has no client at all: wsl.exe is the only way in, and
// what needs a login (SFTP, tunnels, a PTY) answers WSL_NO_SSH instead.
func (m *Manager) Client(id string) (*ssh.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.conns[id]
	if !ok || l.state != StateConnected {
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	}
	if l.wslDistro != "" {
		return nil, apperr.New(apperr.WSLNoSSH, "this is a WSL distribution on this computer: it has no sshd")
	}
	if l.client == nil {
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	}
	if l.sftpOnly {
		return nil, apperr.New(apperr.SFTPOnly, "this server is SFTP-only and runs no commands")
	}
	return l.client, nil
}

// SFTP returns the server's shared SFTP client, opening it on first use.
// A reconnect replaces the SSH client, and the next call opens a new one.
func (m *Manager) SFTP(id string) (*sftp.Client, error) {
	m.mu.Lock()
	l, ok := m.conns[id]
	if !ok || l.state != StateConnected {
		m.mu.Unlock()
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	}
	if l.wslDistro != "" {
		m.mu.Unlock()
		return nil, apperr.New(apperr.WSLNoSSH, "this is a WSL distribution on this computer: it has no SFTP")
	}
	if l.client == nil {
		m.mu.Unlock()
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	}
	if l.sftp != nil {
		sc := l.sftp
		m.mu.Unlock()
		return sc, nil
	}
	client := l.client
	sftpOnly := l.sftpOnly
	m.mu.Unlock()

	// Opening the subsystem is a round trip; do it outside the lock.
	// An SFTP-only server is not probed with a second session when the
	// subsystem fails: that session would be another remote process, and
	// ForceCommand internal-sftp would start sftp for it too.
	sc, err := openSFTP(client, m.opts.DialTimeout*2, !sftpOnly)
	if err != nil {
		// Files and every app that reads files fail here; without this
		// line the support log does not show it (#344).
		m.log.Warn("sftp unavailable", "server", id, "err", err.Error())
		return nil, err
	}
	m.mu.Lock()
	switch {
	case l.client != client || m.conns[id] != l: // reconnected or dropped meanwhile
		m.mu.Unlock()
		sc.Close() //nolint:errcheck,gosec // unwanted
		return nil, apperr.New(apperr.ConnNotConnected, "server is not connected")
	case l.sftp != nil: // another caller won the race
		other := l.sftp
		m.mu.Unlock()
		sc.Close() //nolint:errcheck,gosec // duplicate
		return other, nil
	}
	l.sftp = sc
	m.mu.Unlock()

	// The subsystem can end on its own (sftp-server killed); forget it so
	// the next call opens a fresh one.
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		sc.Wait() //nolint:errcheck,gosec // only the end matters
		m.mu.Lock()
		if l.sftp == sc {
			l.sftp = nil
		}
		m.mu.Unlock()
	}()
	return sc, nil
}

// openSFTP starts the sftp subsystem within limit. sshd starts it through
// the user's login shell, so a startup file that hangs would block it for
// ever; past limit the caller gets CMD_TIMEOUT and a late client is closed.
// probe, when set, opens one more session after a failure to tell a missing
// subsystem from a connection that is gone. SFTP-only passes false: that
// session is not a command, but it is still a session the server would start.
func openSFTP(client *ssh.Client, limit time.Duration, probe bool) (*sftp.Client, error) {
	type result struct {
		sc  *sftp.Client
		err error
	}
	done := make(chan result, 1)
	go func() {
		sc, err := startSFTP(client, probe)
		done <- result{sc, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		return r.sc, nil
	case <-time.After(limit):
		go func() {
			if r := <-done; r.sc != nil {
				r.sc.Close() //nolint:errcheck,gosec // nobody wants it any more
			}
		}()
		return nil, apperr.New(apperr.CmdTimeout, "the server did not start sftp in time")
	}
}

// startSFTP is sftp.NewClient with the session in our hands. It closes the
// session when the subsystem fails, so a retry does not hold one of the
// server's few sessions per connection (sftp.NewClient only does that itself
// since pkg/sftp v1.13.13). It also tells a server without SFTP (turned off,
// as QNAP QTS ships it, #344) from a connection that is gone. probe is false
// for an SFTP-only server: the extra session that tells those two apart is
// still a session, and that server must not be asked for one.
func startSFTP(client *ssh.Client, probe bool) (*sftp.Client, error) {
	s, err := client.NewSession()
	if err != nil {
		return nil, apperr.Wrap(apperr.ConnNotConnected, "cannot open sftp", err)
	}
	sc, err := sftpOver(s)
	if err != nil {
		s.Close() //nolint:errcheck,gosec // failed to start
		if !probe {
			return nil, apperr.Wrap(apperr.SFTPUnavailable, "the server did not start sftp", err)
		}
		return nil, sftpFailure(client, err)
	}
	go func() {
		sc.Wait() //nolint:errcheck,gosec // only the end matters
		s.Close() //nolint:errcheck,gosec // ended
	}()
	return sc, nil
}

func sftpOver(s *ssh.Session) (*sftp.Client, error) {
	w, err := s.StdinPipe()
	if err != nil {
		return nil, err
	}
	r, err := s.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := s.RequestSubsystem("sftp"); err != nil {
		return nil, err
	}
	// Concurrent writes can land out of order if a transfer fails midway;
	// that is safe because every write goes to a temporary file first.
	return sftp.NewClientPipe(r, w, sftp.UseConcurrentWrites(true))
}

// sftpFailure names why SFTP did not start: when another session still
// opens, the server is there and only SFTP is missing.
func sftpFailure(client *ssh.Client, cause error) error {
	s, err := client.NewSession()
	if err != nil {
		return apperr.Wrap(apperr.ConnNotConnected, "cannot open sftp", cause)
	}
	s.Close() //nolint:errcheck,gosec // only opened to see the connection lives
	return apperr.Wrap(apperr.SFTPUnavailable, "the server did not start sftp", cause)
}

// Platform reports the server's OS without waiting: Unknown until detection
// has finished (or when it learned nothing).
func (m *Manager) Platform(id string) platform.OS {
	m.mu.Lock()
	l, ok := m.conns[id]
	var cell *platform.Cell
	if ok {
		cell = l.plat
	}
	m.mu.Unlock()
	if cell == nil {
		return platform.Unknown
	}
	return cell.Get()
}

// WaitPlatform is Platform for callers that must choose commands by OS: it
// waits for a detection still under way, at most as long as detection can
// take. A server that is not connected, or whose OS stays unknown, gives
// Unknown.
func (m *Manager) WaitPlatform(ctx context.Context, id string) platform.OS {
	m.mu.Lock()
	l, ok := m.conns[id]
	var cell *platform.Cell
	if ok {
		cell = l.plat
	}
	m.mu.Unlock()
	if cell == nil {
		return platform.Unknown
	}
	ctx, cancel := context.WithTimeout(ctx, platform.DetectTimeout+time.Second)
	defer cancel()
	return cell.Wait(ctx)
}

// macSaver remembers a server's MAC address for Wake-on-LAN. store.Store
// does.
type macSaver interface {
	SetMAC(ctx context.Context, id, mac string) error
}

// distroSaver is what a ServerSource may also do: remember the logo key, so
// the lists show it before the server has connected again. store.Store does.
type distroSaver interface {
	SetDistro(ctx context.Context, id, distro string) error
}

// detect runs in the background after a connection is reported up. It
// always answers the cell, so no waiter is left hanging, and announces the
// OS and the logo in a second conn:status when the connection it asked
// about is still the current one.
func (m *Manager) detect(ctx context.Context, id string, l *link, client *ssh.Client, cell *platform.Cell) {
	defer m.wg.Done()
	os := m.opts.DetectPlatform(ctx, client)
	cell.Set(os)
	if os == platform.Unknown {
		if m.opts.Ready != nil && ctx.Err() == nil {
			m.opts.Ready(id, "")
		}
		return
	}
	distro := m.opts.DetectDistro(ctx, client, os)

	m.mu.Lock()
	current := m.conns[id] == l && l.client == client && l.plat == cell
	if current {
		l.distro = distro
	}
	m.mu.Unlock()
	if !current {
		return
	}
	m.log.Info("platform detected", "server", id, "platform", os, "distro", distro)
	if saver, ok := m.servers.(distroSaver); ok && distro != "" {
		if err := saver.SetDistro(ctx, id, distro); err != nil {
			m.log.Warn("could not save the distribution", "server", id, "err", err)
		}
	}
	if m.opts.Ready != nil {
		m.opts.Ready(id, distro)
	}
	if saver, ok := m.servers.(macSaver); ok && os == platform.Linux {
		m.learnMAC(ctx, id, client, saver)
	}
	m.publish(id, StateConnected, nil)
}

// learnMAC reads the server's MAC address, read only, so it can be woken
// later (internal/wol). A server that does not answer keeps the one known.
func (m *Manager) learnMAC(ctx context.Context, id string, client *ssh.Client, saver macSaver) {
	ctx, cancel := context.WithTimeout(ctx, platform.DetectTimeout)
	defer cancel()
	out, err := execOutput(ctx, client, wol.MACCommand)
	if err != nil {
		return
	}
	if mac := wol.MACOf(out); mac != "" {
		if err := saver.SetMAC(ctx, id, mac); err != nil {
			m.log.Warn("could not save the MAC address", "server", id, "err", err)
		}
	}
}

// detectDistro gives the logo key: Windows and macOS are known from the OS,
// and a Linux says its distribution in os-release. A server that does not
// answer in time is plain Linux, and still usable.
func (m *Manager) detectDistro(ctx context.Context, client *ssh.Client, os platform.OS) string {
	if key := platform.DistroForOS(os); key != "" {
		return key
	}
	if os == platform.Linux {
		ctx, cancel := context.WithTimeout(ctx, platform.DetectTimeout)
		defer cancel()
		out, err := execOutput(ctx, client, platform.DistroCommand)
		if err != nil {
			return platform.DistroLinux
		}
		return platform.Distro(out)
	}
	return ""
}

// detectPlatform asks the server what it runs. It never fails: a server
// that does not answer in time is Unknown, and still usable.
func (m *Manager) detectPlatform(ctx context.Context, client *ssh.Client) platform.OS {
	return platform.Detect(ctx, platform.Probe{
		Uname: func(ctx context.Context) (string, error) { return execOutput(ctx, client, "uname -s") },
		Home: func(context.Context) (string, error) {
			sc, err := openSFTP(client, platform.DetectTimeout, true)
			if err != nil {
				return "", err
			}
			defer sc.Close() //nolint:errcheck // probe only
			return sc.RealPath(".")
		},
	})
}

// execOutput runs one command and returns its stdout, giving up when ctx
// ends: closing the session unblocks a shell that never answers.
func execOutput(ctx context.Context, client *ssh.Client, cmd string) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()                                      //nolint:errcheck // probe only
	stop := context.AfterFunc(ctx, func() { sess.Close() }) //nolint:errcheck,gosec // unblocks Output
	defer stop()
	out, err := sess.Output(cmd)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return string(out), err
}

// State reports a server's connection state.
func (m *Manager) State(id string) State {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, ok := m.conns[id]; ok {
		return l.state
	}
	return StateDisconnected
}

// AcceptHostKey pins the key the user approved and connects. fingerprint
// must match the prompt, so a key swapped in the meantime is not trusted.
func (m *Manager) AcceptHostKey(ctx context.Context, id, fingerprint string) error {
	if err := m.TrustHostKey(id, fingerprint); err != nil {
		return err
	}
	return m.Connect(ctx, id)
}

// TrustHostKey pins the key the user approved, without connecting.
func (m *Manager) TrustHostKey(id, fingerprint string) error {
	m.mu.Lock()
	p, ok := m.pending[id]
	delete(m.pending, id)
	m.mu.Unlock()
	if !ok || Fingerprint(p.key) != fingerprint {
		return apperr.New(apperr.ConnHostKeyUnknown, "no matching host key awaiting approval")
	}
	if err := m.hostKeys.Add(p.addr, p.key); err != nil {
		return err
	}
	m.log.Info("host key accepted", "server", id)
	return nil
}

// HostKeyChange is what the server showed when its key no longer matched,
// and the keys Davish has pinned for it: the person compares them before
// anything is replaced.
type HostKeyChange struct {
	ServerID    string      `json:"serverID"`
	Host        string      `json:"host"`
	KeyType     string      `json:"keyType"`
	Fingerprint string      `json:"fingerprint"`
	Old         []PinnedKey `json:"old"`
}

// HostKeyChange returns the refused key of server id with the pinned ones it
// would replace. It only reads.
func (m *Manager) HostKeyChange(id string) (HostKeyChange, error) {
	m.mu.Lock()
	p, ok := m.changed[id]
	m.mu.Unlock()
	if !ok {
		return HostKeyChange{}, apperr.New(apperr.ConnHostKeyUnknown, "no changed host key to show; connect again")
	}
	old, err := m.hostKeys.Pinned(p.addr)
	if err != nil {
		return HostKeyChange{}, err
	}
	return HostKeyChange{
		ServerID: id, Host: p.addr, KeyType: p.key.Type(), Fingerprint: Fingerprint(p.key), Old: old,
	}, nil
}

// ReplaceHostKey removes the pinned keys the person was shown (old) and pins
// the refused key, only if both still match what HostKeyChange returned.
func (m *Manager) ReplaceHostKey(id, fingerprint string, old []string) error {
	m.mu.Lock()
	p, ok := m.changed[id]
	m.mu.Unlock()
	if !ok || Fingerprint(p.key) != fingerprint {
		return apperr.New(apperr.ConnHostKeyUnknown, "no matching changed host key")
	}
	if err := m.hostKeys.Replace(p.addr, old, p.key); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.changed, id)
	m.mu.Unlock()
	m.log.Warn("host key replaced by the user", "server", id, "fingerprint", fingerprint)
	return nil
}

// Close disconnects everything and waits for background work to stop.
func (m *Manager) Close() {
	m.stop()
	m.mu.Lock()
	for _, l := range m.conns {
		if l.client != nil {
			l.client.Close() //nolint:errcheck,gosec // shutting down
		}
	}
	m.conns = map[string]*link{}
	m.mu.Unlock()
	m.wg.Wait()
}

// supervise watches a live client and reconnects it when it drops, until
// ctx is canceled or a reconnect fails in a way retrying cannot fix.
func (m *Manager) supervise(ctx context.Context, id string, l *link, client *ssh.Client) {
	for {
		m.watch(ctx, client, !m.usesControl(ctx, id))
		client.Close() //nolint:errcheck,gosec // already dead or unwanted
		if ctx.Err() != nil {
			return
		}
		m.log.Warn("connection lost", "server", id)
		m.mu.Lock()
		l.state, l.client, l.sftp = StateReconnecting, nil, nil
		m.mu.Unlock()
		m.publish(id, StateReconnecting, nil)

		var err error
		client, err = m.redial(ctx, id)
		if err != nil {
			if ctx.Err() == nil {
				m.setFailed(id, l, err)
			}
			return
		}
		m.mu.Lock()
		if ctx.Err() != nil {
			m.mu.Unlock()
			client.Close() //nolint:errcheck,gosec // disconnected meanwhile
			return
		}
		l.state, l.client = StateConnected, client
		// A known OS carries over; an unknown one is asked again, unless
		// this server must not run the probe.
		var cell *platform.Cell
		if srv, err := m.servers.Server(ctx, id); err == nil {
			l.sftpOnly = srv.SFTPOnly()
		}
		if l.plat.Get() == platform.Unknown && !l.sftpOnly {
			cell = platform.NewCell()
			l.plat = cell
		}
		m.mu.Unlock()
		m.publish(id, StateConnected, nil)
		if cell != nil {
			m.wg.Add(1)
			go m.detect(ctx, id, l, client, cell)
		}
		m.log.Info("reconnected", "server", id)
	}
}

// usesControl reports whether server id connects through an ssh control
// socket (#240).
func (m *Manager) usesControl(ctx context.Context, id string) bool {
	srv, err := m.servers.Server(ctx, id)
	return err == nil && srv.ControlPath != ""
}

// Probe sends one keepalive to every connected server that takes them and
// closes a connection that does not answer within timeout, so its
// supervisor reconnects at once instead of after KeepaliveMisses missed
// keepalives (45 s by default). A phone calls it when its network changes
// or Davish comes back to the front: a connection made over the old
// network is usually dead by then. Connections through a control socket
// are left alone (see watch); it returns without waiting for the answers.
func (m *Manager) Probe(timeout time.Duration) {
	type target struct {
		id     string
		client *ssh.Client
	}
	m.mu.Lock()
	var targets []target
	for id, l := range m.conns {
		if l.state == StateConnected && l.client != nil {
			targets = append(targets, target{id, l.client})
		}
	}
	m.mu.Unlock()
	for _, t := range targets {
		if m.usesControl(m.root, t.id) {
			continue
		}
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			if !keepalive(t.client, timeout) {
				m.log.Warn("connection did not answer a probe", "server", t.id)
				t.client.Close() //nolint:errcheck,gosec // its supervisor reconnects
			}
		}()
	}
}

// watch returns when the client closes, misses too many keepalives, or ctx
// is canceled. With keepalives false it only waits for the client to close:
// through a control socket OpenSSH's mux proxy does not forward
// keepalive@openssh.com and drops the connection that sent it, so each
// keepalive would end the connection (#301). The master looks after the
// server's liveness (ServerAliveInterval), and one that goes away closes
// the socket, which ends the client.
func (m *Manager) watch(ctx context.Context, client *ssh.Client, keepalives bool) {
	closed := make(chan struct{})
	go func() {
		client.Wait() //nolint:errcheck,gosec // only the end matters
		close(closed)
	}()
	watchLoop(ctx, closed, keepalives, m.opts.KeepaliveInterval, m.opts.KeepaliveMisses,
		func() bool { return keepalive(client, m.opts.KeepaliveInterval) })
}

// watchLoop waits for closed or ctx, and, when keepalives is set, calls ping
// every interval and returns after misses failures in a row.
func watchLoop(ctx context.Context, closed <-chan struct{}, keepalives bool, interval time.Duration, misses int, ping func() bool) {
	// A nil channel never fires: no keepalives.
	var ticks <-chan time.Time
	if keepalives {
		tick := time.NewTicker(interval)
		defer tick.Stop()
		ticks = tick.C
	}
	missed := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-closed:
			return
		case <-ticks:
			if ping() {
				missed = 0
				continue
			}
			if missed++; missed >= misses {
				return
			}
		}
	}
}

// keepalive sends keepalive@openssh.com and reports whether it was answered
// in time. A reply of "unsupported" still proves the server is there.
func keepalive(client *ssh.Client, timeout time.Duration) bool {
	done := make(chan error, 1)
	go func() {
		_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
		done <- err
	}()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(timeout):
		return false
	}
}

// redial retries with exponential backoff. Errors that retrying cannot fix
// (auth, host key, missing secret) stop it.
func (m *Manager) redial(ctx context.Context, id string) (*ssh.Client, error) {
	wait := m.opts.BackoffMin
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		client, err := m.dial(ctx, id)
		if err == nil {
			return client, nil
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.ConnUnreachable {
			return nil, err
		}
		wait = min(wait*2, m.opts.BackoffMax)
	}
}

// maxJumps bounds a ProxyJump chain and stops servers that jump through
// each other.
const maxJumps = 8

// dial opens one SSH connection to the server, through its jump chain if it
// has one.
func (m *Manager) dial(ctx context.Context, id string) (*ssh.Client, error) {
	client, err := m.dialVia(ctx, id, id, 0, nil)
	if err == nil || !handshakeAborted(err) {
		return client, err
	}
	// The server hung up during the key exchange. That is what an old sshd
	// does when the client picks a cipher it announces but was built without
	// — so try again in OpenSSH's own order, which reaches the AES-CTR such a
	// server can actually do. Servers that work with Go's order never come
	// here, and nothing else is retried: a wrong password, an unreachable
	// host or an unconfirmed host key must fail as it did.
	m.log.Info("the server aborted the handshake; retrying in OpenSSH's cipher order",
		"server", id, "err", err)
	return m.dialVia(ctx, id, id, 0, transportCiphers)
}

// handshakeAborted tells a failed key exchange from everything else: the
// server hangs up before any authentication is tried, or Go reports the
// handshake itself as failed.
func handshakeAborted(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) {
		return true
	}
	return strings.Contains(err.Error(), "ssh: handshake failed")
}

// CheckKeyLogin logs in to server id over a new connection with its key
// only, never a password (a key server's auth methods hold none), and closes it
// at once. Turning password logins
// off uses it before and after the change (ADR 0029). It does not touch
// the open connection.
func (m *Manager) CheckKeyLogin(ctx context.Context, id string) error {
	srv, err := m.servers.Server(ctx, id)
	if err != nil {
		return err
	}
	if srv.Auth == store.AuthPassword {
		return apperr.New(apperr.InvalidInput, "this server logs in with a password, not a key")
	}
	if srv.ControlPath != "" {
		return apperr.New(apperr.InvalidInput, "a control socket reuses an open connection, so a key login cannot be tried")
	}
	c, err := m.dial(ctx, id)
	if err != nil {
		return err
	}
	return c.Close()
}

// transportCiphers is what a dial offers, in OpenSSH's own preference order.
// Go's default puts AES-GCM first, which some old servers cannot survive:
// OpenSSH 6.2 lists aes*-gcm@openssh.com in its key exchange proposal, but
// where it was built against an OpenSSL older than 1.0 nothing implements
// those names, and sshd aborts the handshake instead of falling back to a
// cipher it can do ("fatal: matching cipher is not supported", kex.c
// choose_enc). A client that picks GCM first never reaches the AES-CTR such a
// server can use, so CTR comes first, as it does in ssh(1).
var transportCiphers = []string{
	ssh.CipherChaCha20Poly1305,
	ssh.CipherAES128CTR,
	ssh.CipherAES192CTR,
	ssh.CipherAES256CTR,
	ssh.CipherAES128GCM,
	ssh.CipherAES256GCM,
}

// dialVia connects to server id on behalf of target: a hop's unknown host
// key is shown as target's prompt, and approving it reconnects target.
// Every hop is a fresh connection with its own host key check and auth.
func (m *Manager) dialVia(ctx context.Context, target, id string, depth int, ciphers []string) (*ssh.Client, error) {
	srv, err := m.servers.Server(ctx, id)
	if err != nil {
		return nil, err
	}
	if srv.ControlPath != "" {
		return m.dialControl(ctx, srv)
	}
	watch := &signWatch{}
	auth, release, err := m.authMethods(srv, watch)
	if err != nil {
		return nil, err
	}
	defer release()

	addr := net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port))
	var res hostKeyResult
	check, err := m.hostKeys.callback(&res)
	if err != nil {
		return nil, err
	}
	algos, err := m.hostKeys.algorithms(addr)
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{
		User:              srv.User,
		Auth:              auth,
		HostKeyCallback:   check,
		HostKeyAlgorithms: algos,
		Timeout:           m.opts.DialTimeout,
		BannerCallback:    m.loginBanner(target, addr, watch),
	}
	if len(ciphers) > 0 {
		cfg.Ciphers = ciphers
	}

	var jump *ssh.Client
	var nc net.Conn
	var proxy *proxyConn
	switch {
	case srv.JumpID != "":
		if depth >= maxJumps {
			return nil, apperr.New(apperr.InvalidInput, "jump chain is too long or loops")
		}
		// The hop opens a forwarded connection, which an SFTP-only account
		// (ForceCommand internal-sftp) does not provide. Say so here instead
		// of failing later as "unreachable".
		if hop, herr := m.servers.Server(ctx, srv.JumpID); herr == nil && hop.SFTPOnly() {
			return nil, apperr.New(apperr.InvalidInput, "an SFTP-only server cannot be a jump host")
		}
		if jump, err = m.dialVia(ctx, target, srv.JumpID, depth+1, ciphers); err != nil {
			return nil, err
		}
		if nc, err = jump.DialContext(ctx, "tcp", addr); err != nil {
			jump.Close() //nolint:errcheck,gosec // unusable hop
			return nil, apperr.Wrap(apperr.ConnUnreachable, "cannot reach the server through its jump host", err)
		}
	case srv.ProxyCommand != "":
		// The command owns how the server is reached; the handshake that
		// follows is the normal one, over its stdin and stdout.
		if proxy, err = dialProxy(srv); err != nil {
			// A refusal keeps its own code (unconfirmed, unsafe value); only
			// a command that could not start is "unreachable".
			var ae *apperr.Error
			if errors.As(err, &ae) {
				return nil, err
			}
			return nil, apperr.Wrap(apperr.ConnUnreachable, "cannot start the proxy command", err)
		}
		nc = proxy
	default:
		d := net.Dialer{Timeout: m.opts.DialTimeout}
		if nc, err = d.DialContext(ctx, "tcp", addr); err != nil {
			return nil, apperr.Wrap(apperr.ConnUnreachable, "cannot reach the server", err)
		}
	}
	// Bound the handshake too; a silent server must not hang the UI. A
	// tunneled conn has no deadlines, so close it instead. If the user
	// raised DAVISH_AGENT_WAIT for a vault or Touch ID prompt, let the
	// handshake wait at least that long too.
	handshakeTimeout := m.opts.DialTimeout
	if srv.Auth == store.AuthAgent || srv.Auth == store.AuthKey {
		if wait, ok := agentWaitOverride(); ok && wait > handshakeTimeout {
			handshakeTimeout = wait
		}
	}
	// While the SSH agent signs the login the person may be answering its
	// prompt (Bitwarden's "Confirm SSH key usage"), which takes longer than
	// a server needs to answer: the clock waits for that (#168).
	signMax := max(agentSignWait, handshakeTimeout)
	stopTimer := watch.guard(handshakeTimeout, signMax, func() { nc.Close() }) //nolint:errcheck,gosec // aborting
	// A canceled ctx (Disconnect) ends the handshake, agent prompt and all:
	// a signature the agent is still waiting on holds the handshake until
	// the agent's connection is closed too, not just the server's.
	stopCancel := context.AfterFunc(ctx, func() {
		nc.Close() //nolint:errcheck,gosec // aborting
		release()
	})
	c, chans, reqs, err := ssh.NewClientConn(nc, addr, cfg)
	if !stopCancel() && err == nil { // canceled just as the handshake finished
		c.Close() //nolint:errcheck,gosec // already closed underneath
		err = ctx.Err()
	}
	if !stopTimer() && err == nil { // timed out just as the handshake finished
		c.Close() //nolint:errcheck,gosec // already closed underneath
		err = errors.New("ssh handshake timed out")
	}
	if err != nil {
		// Asked before the connection is closed: closing it ends the proxy,
		// and what it did then is not what went wrong.
		var why string
		if proxy != nil {
			why = proxy.explainAfter(err)
		}
		nc.Close() //nolint:errcheck,gosec // handshake failed
		if jump != nil {
			jump.Close() //nolint:errcheck,gosec // unusable hop
		}
		if why != "" {
			// A tunnel that died takes the blame when it has something to
			// confess; a live one stays out of the report.
			err = &proxyError{err: err, why: why}
		}
		if ctx.Err() != nil {
			// Disconnected or shut down: not the agent's or the server's fault.
			return nil, apperr.Wrap(apperr.ConnNotConnected, "connecting was canceled", ctx.Err())
		}
		if watch.loginCheckExpired() {
			m.log.Warn("the sign-in the server asked for did not finish in time", "server", target, "host", addr, "waited", loginCheckWait.String())
			return nil, apperr.New(apperr.ConnLoginCheckTimeout, "the sign-in the server asked for did not finish in time")
		}
		if watch.timedOut() {
			m.log.Warn("ssh agent did not sign in time", "server", target, "waited", signMax.String())
			return nil, apperr.New(apperr.ConnAgentSignTimeout, "the SSH agent did not sign the login in time")
		}
		if watch.signFailed() && !res.changed && res.unknown == nil {
			// The agent was asked to sign and did not: a login the person
			// refused, or a prompt that never appeared. "Unreachable" would
			// send them looking at the network (#332).
			m.log.Warn("ssh agent did not sign the login", "server", target)
			return nil, apperr.Wrap(apperr.ConnAgentSignFailed, "the SSH agent did not sign the login", err)
		}
		if watch.noKeys && !res.changed && res.unknown == nil && strings.Contains(err.Error(), "unable to authenticate") {
			// Only "none" was tried and the server wants a key: say there
			// is none here, not that the login failed.
			return nil, apperr.New(apperr.ConnAgentUnavailable, "no SSH agent keys and no default key in ~/.ssh")
		}
		return nil, m.handshakeError(target, addr, &res, err)
	}
	client := ssh.NewClient(c, chans, reqs)
	if jump != nil {
		// The hop lives as long as the client; a dead hop ends the client,
		// and the reconnect rebuilds the whole chain.
		go func() {
			client.Wait() //nolint:errcheck,gosec // only the end matters
			jump.Close()  //nolint:errcheck,gosec // no longer needed
		}()
	}
	return client, nil
}

// loginCheckWait is how long a login waits once the server has sent a
// sign-in link: time to switch to the browser, sign in and approve.
var loginCheckWait = 5 * time.Minute

// loginBanner handles a banner the server sends during login. One with an
// https link is a sign-in the server waits for (Tailscale SSH in check
// mode, #432): the UI is told so it can show the link, and the handshake
// waits for the person instead of closing after the base budget. Any other
// banner (a legal notice) is ignored, as before. The link is not logged: it
// can carry a one-time sign-in token.
func (m *Manager) loginBanner(target, addr string, watch *signWatch) ssh.BannerCallback {
	return func(msg string) error {
		link := loginLink(msg)
		if link == "" {
			return nil
		}
		watch.holdFor(loginCheckWait)
		m.log.Info("the server sent a sign-in link during login; waiting for the person", "server", target, "host", addr)
		m.emit.Emit(events.ConnLoginCheck, LoginCheck{
			ServerID: target, Host: addr, Message: cleanBanner(msg), URL: link,
		})
		return nil
	}
}

// opensshRefusal carries a ConnHostKeyOpenSSH error plus what the dialog
// may show. The command names the host and the known_hosts path, so it
// stays off the bug-report fields (Error.Message and Status.Detail).
type opensshRefusal struct {
	err     error
	remove  string
	revoked bool
}

func (e *opensshRefusal) Error() string { return e.err.Error() }
func (e *opensshRefusal) Unwrap() error { return e.err }

// opensshRemoveCommand is the line a person copies to drop a stale OpenSSH
// known_hosts entry after a reinstall. Double quotes match OpenSSH's own
// examples and work in PowerShell, Command Prompt and a POSIX shell.
func opensshRemoveCommand(addr, file string) string {
	return fmt.Sprintf(`ssh-keygen -R "%s" -f "%s"`, knownhosts.Normalize(lowerHost(addr)), file)
}

func (m *Manager) handshakeError(id, addr string, res *hostKeyResult, err error) error {
	switch {
	case res.changed:
		entry := fmt.Sprintf("%s:%d", res.fromFile, res.fromLine)
		var remove string
		switch {
		case res.revoked:
			m.log.Warn("host key is revoked in OpenSSH's known_hosts, refusing", "server", id, "entry", entry)
		case res.fromFile != "":
			remove = opensshRemoveCommand(addr, res.fromFile)
			m.log.Warn("host key differs from OpenSSH's known_hosts, refusing; if the server was reinstalled, remove the entry",
				"server", id, "entry", entry, "remove", remove)
		default:
			m.log.Warn("host key changed, refusing", "server", id)
		}
		// Only a key Davish's own file refused can be replaced from the
		// dialog: Replace writes that file, never OpenSSH's, so a refusal by
		// OpenSSH's file gets its own code and the dialog offers no replace.
		if res.presented == nil {
			return &opensshRefusal{
				err:     apperr.New(apperr.ConnHostKeyOpenSSH, "OpenSSH's known_hosts refuses the host key"),
				remove:  remove,
				revoked: res.revoked,
			}
		}
		m.mu.Lock()
		m.changed[id] = pendingKey{addr: addr, key: res.presented}
		m.mu.Unlock()
		return apperr.New(apperr.ConnHostKeyChanged, "host key changed")
	case res.unknown != nil:
		m.mu.Lock()
		m.pending[id] = pendingKey{addr: addr, key: res.unknown}
		m.mu.Unlock()
		m.emit.Emit(events.ConnHostKeyPrompt, HostKeyPrompt{
			ServerID:    id,
			Host:        addr,
			KeyType:     res.unknown.Type(),
			Fingerprint: Fingerprint(res.unknown),
		})
		return apperr.New(apperr.ConnHostKeyUnknown, "host key needs approval")
	case strings.Contains(err.Error(), "unable to authenticate"):
		m.log.Warn("auth failed", "server", id)
		return apperr.Wrap(apperr.ConnAuthFailed, "authentication failed", err)
	}
	// Without this line a handshake that fails for any other reason leaves
	// nothing in the log (#168).
	m.log.Warn("ssh handshake failed", "server", id, "err", forLog(err, err.Error()))
	return apperr.Wrap(apperr.ConnUnreachable, "ssh handshake failed", err)
}

// setFailed marks l failed and says so, unless l is no longer the server's
// link (disconnected, or replaced by a newer Connect): then the failure is
// old news and must not overwrite the newer state. It reports whether l was
// current.
func (m *Manager) setFailed(id string, l *link, err error) bool {
	m.mu.Lock()
	current := m.conns[id] == l
	if current {
		l.state, l.client, l.sftp = StateFailed, nil, nil
	}
	m.mu.Unlock()
	if current {
		m.publish(id, StateFailed, err)
	}
	return current
}

func (m *Manager) publish(id string, state State, err error) {
	st := Status{ServerID: id, State: state}
	if state == StateConnected {
		if os := m.Platform(id); os != platform.Unknown {
			st.Platform = os
		}
		m.mu.Lock()
		if l, ok := m.conns[id]; ok {
			st.Distro = l.distro
		}
		m.mu.Unlock()
	}
	if err != nil {
		if f, ok := apperr.Format(err).(*apperr.Error); ok {
			st.Error = f
		}
		st.Detail = apperr.Detail(err)
		var refused *opensshRefusal
		if errors.As(err, &refused) {
			st.RemoveCommand = refused.remove
			st.HostKeyRevoked = refused.revoked
		}
		// A failed login logs only its result (.claude/docs/SECURITY.md); other
		// causes are kept, or a support log could not explain them.
		if st.Error.Code == apperr.ConnAuthFailed {
			m.log.Info("connection state", "server", id, "state", state, "err", fmt.Sprint(st.Error.Code))
		} else {
			m.log.Warn("connection state", "server", id, "state", state, "err", fmt.Sprint(st.Error.Code), "detail", forLog(err, st.Detail))
		}
	}
	m.emit.Emit(events.ConnStatus, st)
}
