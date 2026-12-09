//go:build integration

package conn_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
	"davish/internal/conn"
	"davish/internal/events"
	"davish/internal/platform"
	"davish/internal/store"
	"davish/internal/testsshd"
)

// recorder collects emitted events.
type recorder struct {
	mu     sync.Mutex
	events []recorded
}

type recorded struct {
	name    string
	payload any
}

func (r *recorder) Emit(name string, payload any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, recorded{name, payload})
}

func (r *recorder) prompts() []conn.HostKeyPrompt {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []conn.HostKeyPrompt
	for _, e := range r.events {
		if p, ok := e.payload.(conn.HostKeyPrompt); ok {
			out = append(out, p)
		}
	}
	return out
}

// connected lists the conn:status events that reported the server connected.
func (r *recorder) connected() []conn.Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []conn.Status
	for _, e := range r.events {
		if s, ok := e.payload.(conn.Status); ok && e.name == events.ConnStatus && s.State == conn.StateConnected {
			out = append(out, s)
		}
	}
	return out
}

func (r *recorder) sawState(st conn.State) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		if s, ok := e.payload.(conn.Status); ok && e.name == events.ConnStatus && s.State == st {
			return true
		}
	}
	return false
}

type env struct {
	m        *conn.Manager
	rec      *recorder
	store    *store.Store
	secrets  *store.Secrets
	hostKeys string
	id       string
}

type memKeyring map[string]string

func (k memKeyring) Set(s, u, v string) error { k[s+u] = v; return nil }
func (k memKeyring) Get(s, u string) (string, error) {
	if v, ok := k[s+u]; ok {
		return v, nil
	}
	return "", store.ErrNoSecret
}
func (k memKeyring) Delete(s, u string) error { delete(k, s+u); return nil }

func setup(t *testing.T, srv store.Server, opts conn.Options) *env {
	t.Helper()
	dir := t.TempDir()
	secrets := store.NewSecrets(memKeyring{})
	st := store.New(dir, secrets)
	saved, err := st.Save(context.Background(), srv)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	hk := filepath.Join(dir, "known_hosts")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := conn.NewManager(st, secrets, conn.NewHostKeys(hk), rec, log, opts)
	t.Cleanup(m.Close)
	return &env{m: m, rec: rec, store: st, secrets: secrets, hostKeys: hk, id: saved.ID}
}

func testServer() store.Server {
	return store.Server{
		Name: "test sshd", Host: testsshd.Host, Port: testsshd.Port, User: testsshd.User,
		Auth: store.AuthKey, KeyPath: testsshd.KeyPath(),
	}
}

func pin(t *testing.T, path string, key ssh.PublicKey) {
	t.Helper()
	line := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:2222")}, key)
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func code(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func run(t *testing.T, m *conn.Manager, id, cmd string) string {
	t.Helper()
	client, err := m.Client(id)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	out, err := sess.Output(cmd)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestUnknownHostAskedThenAccepted(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	ctx := context.Background()

	if err := e.m.Connect(ctx, e.id); code(err) != apperr.ConnHostKeyUnknown {
		t.Fatalf("first connect: err = %v; want CONN_HOSTKEY_UNKNOWN", err)
	}
	prompts := e.rec.prompts()
	want := conn.Fingerprint(testsshd.HostKey(t))
	if len(prompts) != 1 || prompts[0].Fingerprint != want {
		t.Fatalf("prompts = %+v; want one with %s", prompts, want)
	}

	if err := e.m.AcceptHostKey(ctx, e.id, "SHA256:forged"); err == nil {
		t.Fatal("accepted a fingerprint that was never shown")
	}
	// The forged attempt consumed the pending key; ask again like the UI would.
	_ = e.m.Connect(ctx, e.id)
	if err := e.m.AcceptHostKey(ctx, e.id, want); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if got := run(t, e.m, e.id, "whoami"); got != testsshd.User {
		t.Errorf("whoami = %q", got)
	}

	// The key is now pinned: a fresh manager connects without asking.
	e2 := setup(t, testServer(), conn.Options{})
	data, _ := os.ReadFile(e.hostKeys)
	_ = os.WriteFile(e2.hostKeys, data, 0o600) //nolint:gosec // path is under t.TempDir()
	if err := e2.m.Connect(ctx, e2.id); err != nil {
		t.Fatalf("connect with pinned key: %v", err)
	}
}

func TestHostKeyChangedIsRefused(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	other, _ := ssh.NewPublicKey(pub)
	pin(t, e.hostKeys, other)

	err := e.m.Connect(context.Background(), e.id)
	if code(err) != apperr.ConnHostKeyChanged {
		t.Fatalf("err = %v; want CONN_HOSTKEY_CHANGED", err)
	}
	if len(e.rec.prompts()) != 0 {
		t.Error("a changed key must not offer the accept prompt")
	}
	if e.m.State(e.id) != conn.StateFailed {
		t.Errorf("state = %s; want failed", e.m.State(e.id))
	}
}

func TestHostKeyChangedThenReplaced(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	old, _ := ssh.NewPublicKey(pub)
	pin(t, e.hostKeys, old)
	ctx := context.Background()

	if _, err := e.m.HostKeyChange(e.id); err == nil {
		t.Fatal("a change was offered before the server showed one")
	}
	if err := e.m.Connect(ctx, e.id); code(err) != apperr.ConnHostKeyChanged {
		t.Fatalf("err = %v; want CONN_HOSTKEY_CHANGED", err)
	}
	ch, err := e.m.HostKeyChange(e.id)
	if err != nil {
		t.Fatal(err)
	}
	real := conn.Fingerprint(testsshd.HostKey(t))
	if ch.Fingerprint != real || len(ch.Old) != 1 || ch.Old[0].Fingerprint != conn.Fingerprint(old) {
		t.Fatalf("change = %+v", ch)
	}

	if err := e.m.ReplaceHostKey(e.id, "SHA256:forged", []string{ch.Old[0].Fingerprint}); err == nil {
		t.Fatal("replaced with a fingerprint the server never showed")
	}
	if err := e.m.ReplaceHostKey(e.id, real, nil); code(err) != apperr.FSStale {
		t.Fatalf("replace without the old keys shown = %v; want FS_STALE", err)
	}
	if err := e.m.ReplaceHostKey(e.id, real, []string{ch.Old[0].Fingerprint}); err != nil {
		t.Fatal(err)
	}
	if err := e.m.Connect(ctx, e.id); err != nil {
		t.Fatalf("connect after replacing: %v", err)
	}
	if got := run(t, e.m, e.id, "whoami"); got != testsshd.User {
		t.Errorf("whoami = %q", got)
	}
}

func TestWrongKeyFailsAuth(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	block, _ := ssh.MarshalPrivateKey(priv, "")
	keyPath := filepath.Join(t.TempDir(), "wrong_ed25519")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := testServer()
	srv.KeyPath = keyPath
	e := setup(t, srv, conn.Options{})
	pin(t, e.hostKeys, testsshd.HostKey(t))

	err := e.m.Connect(context.Background(), e.id)
	if code(err) != apperr.ConnAuthFailed {
		t.Fatalf("err = %v; want CONN_AUTH_FAILED", err)
	}
	if strings.Contains(apperr.Format(err).(*apperr.Error).Message, keyPath) {
		t.Error("error shown to the user contains the key path")
	}
}

func TestPasswordWithoutSecret(t *testing.T) {
	srv := testServer()
	srv.Auth, srv.KeyPath = store.AuthPassword, ""
	e := setup(t, srv, conn.Options{})
	pin(t, e.hostKeys, testsshd.HostKey(t))

	if err := e.m.Connect(context.Background(), e.id); code(err) != apperr.ConnSecretMissing {
		t.Fatalf("err = %v; want CONN_SECRET_MISSING", err)
	}
}

func TestReconnectsAfterServerRestart(t *testing.T) {
	e := setup(t, testServer(), conn.Options{
		KeepaliveInterval: 300 * time.Millisecond,
		KeepaliveMisses:   2,
		BackoffMin:        200 * time.Millisecond,
		BackoffMax:        time.Second,
	})
	pin(t, e.hostKeys, testsshd.HostKey(t))
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.SFTP(e.id); err != nil {
		t.Fatal(err)
	}

	testsshd.Restart(t)

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if e.rec.sawState(conn.StateReconnecting) && e.m.State(e.id) == conn.StateConnected {
			if got := run(t, e.m, e.id, "echo back"); got != "back" {
				t.Fatalf("after reconnect: %q", got)
			}
			// The SFTP client of the dead connection must not be reused.
			sc, err := e.m.SFTP(e.id)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sc.Getwd(); err != nil {
				t.Fatalf("sftp after reconnect: %v", err)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("did not reconnect; state = %s", e.m.State(e.id))
}

func TestDisconnect(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	pin(t, e.hostKeys, testsshd.HostKey(t))
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatal(err)
	}
	e.m.Disconnect(e.id)
	if _, err := e.m.Client(e.id); code(err) != apperr.ConnNotConnected {
		t.Errorf("Client after disconnect: err = %v", err)
	}
	if e.m.State(e.id) != conn.StateDisconnected {
		t.Errorf("state = %s", e.m.State(e.id))
	}
}

func TestAutomaticUsesDefaultKeyLikeSSH(t *testing.T) {
	// No agent, but ~/.ssh/id_ed25519 exists: the ssh command would log in,
	// so automatic mode must too.
	home := t.TempDir()
	key, err := os.ReadFile(testsshd.KeyPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "id_ed25519"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", "")

	srv := testServer()
	srv.Auth, srv.KeyPath = store.AuthAgent, ""
	e := setup(t, srv, conn.Options{})
	pin(t, e.hostKeys, testsshd.HostKey(t))
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatalf("automatic auth with a default key: %v", err)
	}

	t.Setenv("HOME", t.TempDir()) // no keys at all
	e2 := setup(t, srv, conn.Options{})
	pin(t, e2.hostKeys, testsshd.HostKey(t))
	if err := e2.m.Connect(context.Background(), e2.id); code(err) != apperr.ConnAgentUnavailable {
		t.Fatalf("no keys anywhere: err = %v; want CONN_AGENT_UNAVAILABLE", err)
	}
}

func TestProxyJump(t *testing.T) {
	e := setup(t, testServer(), conn.Options{
		KeepaliveInterval: 300 * time.Millisecond,
		KeepaliveMisses:   2,
		BackoffMin:        200 * time.Millisecond,
		BackoffMax:        time.Second,
	})
	ctx := context.Background()
	pin(t, e.hostKeys, testsshd.HostKey(t))
	inner, err := e.store.Save(ctx, store.Server{
		Name: "inner", Host: testsshd.InnerHost, Port: 22, User: testsshd.User,
		Auth: store.AuthKey, KeyPath: testsshd.KeyPath(), JumpID: e.id,
	})
	if err != nil {
		t.Fatal(err)
	}

	// The inner host's key is unknown: the prompt names the hop and is
	// answered for the server being opened.
	if err := e.m.Connect(ctx, inner.ID); code(err) != apperr.ConnHostKeyUnknown {
		t.Fatalf("first connect: err = %v; want CONN_HOSTKEY_UNKNOWN", err)
	}
	prompts := e.rec.prompts()
	if len(prompts) != 1 || prompts[0].ServerID != inner.ID || prompts[0].Host != testsshd.InnerHost+":22" {
		t.Fatalf("prompts = %+v", prompts)
	}
	if err := e.m.AcceptHostKey(ctx, inner.ID, prompts[0].Fingerprint); err != nil {
		t.Fatalf("accept: %v", err)
	}
	innerName := run(t, e.m, inner.ID, "hostname")
	if err := e.m.Connect(ctx, e.id); err != nil {
		t.Fatal(err)
	}
	if jump := run(t, e.m, e.id, "hostname"); jump == innerName {
		t.Fatalf("inner and jump report the same hostname %q", jump)
	}

	// Losing the hop drops the chain; it is rebuilt once the hop is back.
	testsshd.Restart(t, "sshd")
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if e.rec.sawState(conn.StateReconnecting) && e.m.State(inner.ID) == conn.StateConnected {
			if got := run(t, e.m, inner.ID, "hostname"); got != innerName {
				t.Fatalf("after reconnect: %q", got)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("did not reconnect; state = %s", e.m.State(inner.ID))
}

func TestProxyJumpLoopIsRefused(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	ctx := context.Background()
	b, err := e.store.Save(ctx, store.Server{
		Name: "b", Host: "b.invalid", Port: 22, User: testsshd.User,
		Auth: store.AuthKey, KeyPath: testsshd.KeyPath(), JumpID: e.id,
	})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := e.store.Server(ctx, e.id)
	a.JumpID = b.ID
	if _, err := e.store.Save(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := e.m.Connect(ctx, e.id); code(err) != apperr.InvalidInput {
		t.Fatalf("err = %v; want INVALID_INPUT", err)
	}
}

// A probe that hangs on a slow login shell must not hold up connecting: the
// server is reported connected at once and the OS follows.
func TestConnectDoesNotWaitForPlatformDetection(t *testing.T) {
	release := make(chan struct{})
	e := setup(t, testServer(), conn.Options{
		DetectPlatform: func(ctx context.Context, _ *ssh.Client) platform.OS {
			select {
			case <-release:
				return platform.Linux
			case <-ctx.Done():
				return platform.Unknown
			}
		},
	})
	pin(t, e.hostKeys, testsshd.HostKey(t))

	start := time.Now()
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("Connect took %v while detection was blocked", d)
	}
	first := e.rec.connected()
	if len(first) != 1 || first[0].Platform != "" {
		t.Fatalf("connected events before detection = %+v; want one without a platform", first)
	}
	if got := e.m.Platform(e.id); got != platform.Unknown {
		t.Errorf("Platform while detecting = %q", got)
	}

	// Callers that must choose by OS wait; a short deadline shows it.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if got := e.m.WaitPlatform(ctx, e.id); got != platform.Unknown {
		t.Errorf("WaitPlatform before the answer = %q", got)
	}

	close(release)
	if got := e.m.WaitPlatform(context.Background(), e.id); got != platform.Linux {
		t.Fatalf("WaitPlatform = %q; want linux", got)
	}
	deadline := time.Now().Add(3 * time.Second)
	for len(e.rec.connected()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	all := e.rec.connected()
	if len(all) != 2 || all[1].Platform != platform.Linux {
		t.Fatalf("connected events = %+v; want a second one carrying linux", all)
	}
}

// The real probe, against the Linux test sshd.
func TestPlatformIsDetectedAfterConnecting(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	pin(t, e.hostKeys, testsshd.HostKey(t))
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatal(err)
	}
	if got := e.m.WaitPlatform(context.Background(), e.id); got != platform.Linux {
		t.Fatalf("WaitPlatform = %q; want linux", got)
	}
}

// The test sshd is Ubuntu: the status carries its logo, and the store keeps
// it, so the lists show it before the next connection.
func TestDistroIsDetectedAndSaved(t *testing.T) {
	e := setup(t, testServer(), conn.Options{})
	pin(t, e.hostKeys, testsshd.HostKey(t))
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c := e.rec.connected(); len(c) > 0 && c[len(c)-1].Distro != "" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	c := e.rec.connected()
	if len(c) == 0 || c[len(c)-1].Distro != "ubuntu" {
		t.Fatalf("connected events = %+v; want a last one with distro ubuntu", c)
	}
	srv, err := e.store.Server(context.Background(), e.id)
	if err != nil || srv.Distro != "ubuntu" {
		t.Fatalf("stored distro = %q, %v", srv.Distro, err)
	}
}

// A ControlMaster the user started with the system ssh carries the login:
// Davish attaches to its socket and never authenticates itself (#240).
func TestConnectThroughControlMaster(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("no ssh on PATH")
	}
	dir, err := os.MkdirTemp("", "dvmux") // short path: unix socket paths are limited
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "m")

	master := exec.Command("ssh", "-M", "-S", sock, "-fN", //nolint:gosec // fixed ssh arguments against the test sshd
		"-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile="+os.DevNull,
		"-o", "IdentitiesOnly=yes", "-i", testsshd.KeyPath(),
		"-p", strconv.Itoa(testsshd.Port), testsshd.User+"@"+testsshd.Host)
	if out, err := master.CombinedOutput(); err != nil {
		t.Skipf("cannot start a ControlMaster here: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("ssh", "-S", sock, "-O", "exit", "x").Run() }) //nolint:gosec // fixed ssh arguments against the test sshd

	srv := testServer()
	srv.Auth = store.AuthAgent // would find no key: the socket must be what logs in
	srv.KeyPath = ""
	srv.ControlPath = sock
	e := setup(t, srv, conn.Options{})
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("HOME", t.TempDir()) // no default keys either
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatalf("connect through control socket: %v", err)
	}
	if got := strings.TrimSpace(run(t, e.m, e.id, "echo mux-ok")); got != "mux-ok" {
		t.Fatalf("command output = %q", got)
	}
	if len(e.rec.prompts()) != 0 {
		t.Fatal("Davish asked about a host key; OpenSSH owns that check here")
	}

	// A master that is gone is an error about the socket, not a hang.
	_ = exec.Command("ssh", "-S", sock, "-O", "exit", "x").Run() //nolint:gosec // fixed ssh arguments against the test sshd
	e.m.Disconnect(e.id)
	if err := e.m.Connect(context.Background(), e.id); code(err) != apperr.ConnControlSocket {
		t.Fatalf("master gone: err = %v; want CONN_CONTROL_SOCKET", err)
	}
}

// Through a control socket, OpenSSH's mux proxy does not forward the
// keepalive@openssh.com request and drops the connection that sent it, so
// Davish saw "connection lost" about one keepalive interval after
// attaching, every time (#301). The master looks after the server's
// liveness (ServerAliveInterval); a master that dies closes the socket.
func TestControlSocketIsNotDroppedByKeepalives(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("no ssh on PATH")
	}
	dir, err := os.MkdirTemp("", "dvmux") // short path: unix socket paths are limited
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "m")

	master := exec.Command("ssh", "-M", "-S", sock, "-fN", //nolint:gosec // fixed ssh arguments against the test sshd
		"-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile="+os.DevNull,
		"-o", "IdentitiesOnly=yes", "-i", testsshd.KeyPath(),
		"-p", strconv.Itoa(testsshd.Port), testsshd.User+"@"+testsshd.Host)
	if out, err := master.CombinedOutput(); err != nil {
		t.Skipf("cannot start a ControlMaster here: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("ssh", "-S", sock, "-O", "exit", "x").Run() }) //nolint:gosec // fixed ssh arguments against the test sshd

	srv := testServer()
	srv.Auth = store.AuthAgent
	srv.KeyPath = ""
	srv.ControlPath = sock
	e := setup(t, srv, conn.Options{KeepaliveInterval: 300 * time.Millisecond, KeepaliveMisses: 2})
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("HOME", t.TempDir())
	if err := e.m.Connect(context.Background(), e.id); err != nil {
		t.Fatalf("connect through control socket: %v", err)
	}

	// Several keepalive intervals, and then some.
	time.Sleep(2500 * time.Millisecond)
	if e.rec.sawState(conn.StateReconnecting) {
		t.Fatal("the connection through a control socket was dropped by a keepalive")
	}
	if got := strings.TrimSpace(run(t, e.m, e.id, "echo still-here")); got != "still-here" {
		t.Fatalf("command output = %q", got)
	}

	// A master that goes away is still noticed: its socket closes.
	_ = exec.Command("ssh", "-S", sock, "-O", "exit", "x").Run() //nolint:gosec // fixed ssh arguments against the test sshd
	deadline := time.Now().Add(5 * time.Second)
	for !e.rec.sawState(conn.StateReconnecting) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if !e.rec.sawState(conn.StateReconnecting) {
		t.Fatal("a master that exited was not noticed")
	}
}
