package conn

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/events"
	"davish/internal/store"
)

const tailscaleBanner = "# Tailscale SSH requires an additional check.\r\n" +
	"# To authenticate, visit: https://login.tailscale.com/a/l1b2c3d4e5f6\r\n"

func TestLoginLink(t *testing.T) {
	cases := map[string]string{
		tailscaleBanner: "https://login.tailscale.com/a/l1b2c3d4e5f6",
		"Visit https://hs.example.net/register/abc.":       "https://hs.example.net/register/abc",
		"(see https://example.com/a?b=c)":                  "https://example.com/a?b=c",
		"Authorized use only. Activity is logged.":         "",
		"http://insecure.example.com/login":                "",
		"javascript:alert(1)":                              "",
		"https://someone@evil.example.com https://ok.test": "https://ok.test",
		"https://": "",
		"https://x.test/" + strings.Repeat("a", maxLink): "",
	}
	for in, want := range cases {
		if got := loginLink(in); got != want {
			t.Errorf("loginLink(%.40q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanBanner(t *testing.T) {
	got := cleanBanner("\x1b[31mred\x1b[0m line\r\nnext\x07\tend\xff")
	if want := "[31mred[0m line\nnext\tend�"; got != want {
		t.Errorf("cleanBanner = %q, want %q", got, want)
	}
	if long := cleanBanner(strings.Repeat("é", maxBanner)); len(long) > maxBanner {
		t.Errorf("cleanBanner kept %d bytes, cap is %d", len(long), maxBanner)
	}
}

type checkLog struct {
	statusLog
	mu      sync.Mutex
	checks  []LoginCheck
	prompts []LoginPrompt
	// onPrompt plays the person answering a login question.
	onPrompt func(LoginPrompt)
}

func (l *checkLog) Emit(name string, payload any) {
	l.statusLog.Emit(name, payload)
	if c, ok := payload.(LoginCheck); ok && name == events.ConnLoginCheck {
		l.mu.Lock()
		l.checks = append(l.checks, c)
		l.mu.Unlock()
	}
	if p, ok := payload.(LoginPrompt); ok && name == events.ConnLoginPrompt {
		l.mu.Lock()
		l.prompts = append(l.prompts, p)
		h := l.onPrompt
		l.mu.Unlock()
		if h != nil {
			h(p)
		}
	}
}

func (l *checkLog) gotPrompts() []LoginPrompt {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LoginPrompt(nil), l.prompts...)
}

func (l *checkLog) answer(h func(LoginPrompt)) {
	l.mu.Lock()
	l.onPrompt = h
	l.mu.Unlock()
}

func (l *checkLog) got() []LoginCheck {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]LoginCheck(nil), l.checks...)
}

// checkServer acts like Tailscale SSH in check mode: it sends banner when
// the login starts, then holds the "none" login for hold before letting the
// client in.
func checkServer(t *testing.T, banner string, hold time.Duration) (*Manager, *checkLog) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	oldDial := agentDial
	agentDial = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent") }
	t.Cleanup(func() { agentDial = oldDial })

	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)
	srvCfg := &ssh.ServerConfig{
		BannerCallback: func(ssh.ConnMetadata) string { return banner },
		NoClientAuth:   true,
		NoClientAuthCallback: func(ssh.ConnMetadata) (*ssh.Permissions, error) {
			time.Sleep(hold)
			return nil, nil
		},
	}
	return loginServer(t, srvCfg, hostSigner, store.AuthAgent)
}

// loginServer runs srvCfg on a local port and returns a Manager with one
// server "s" on it, logging in with auth, and the events it emits.
func loginServer(t *testing.T, srvCfg *ssh.ServerConfig, hostSigner ssh.Signer, auth store.AuthMethod) (*Manager, *checkLog) {
	t.Helper()
	srvCfg.AddHostKey(hostSigner)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() }) //nolint:errcheck,gosec // test cleanup
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(c, srvCfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					ch.Reject(ssh.Prohibited, "test server") //nolint:errcheck,gosec // test server
				}
				sc.Close() //nolint:errcheck,gosec // test server
			}()
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	hk := NewHostKeys(filepath.Join(t.TempDir(), "known_hosts"))
	if err := hk.Add(net.JoinHostPort(host, portStr), hostSigner.PublicKey()); err != nil {
		t.Fatal(err)
	}
	emit := &checkLog{}
	m := NewManager(oneServer{ID: "s", Host: host, Port: port, User: "u", Auth: auth},
		passphraseOnly(""), hk, emit, slog.New(slog.NewTextHandler(io.Discard, nil)),
		Options{DialTimeout: 200 * time.Millisecond})
	t.Cleanup(m.Close)
	return m, emit
}

func withLoginCheckWait(t *testing.T, d time.Duration) {
	t.Helper()
	old := loginCheckWait
	loginCheckWait = d
	t.Cleanup(func() { loginCheckWait = old })
}

// The bug of #432: the server sent its sign-in link and held the login, and
// Davish dropped the link and closed the connection after its usual budget.
// Now the link reaches the UI and the login waits for the person.
func TestLoginWaitsForTheSignInTheServerAsksFor(t *testing.T) {
	withLoginCheckWait(t, 5*time.Second)
	m, emit := checkServer(t, tailscaleBanner, time.Second) // five times the budget

	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v; the login was cut off while the person signed in", err)
	}
	got := emit.got()
	if len(got) != 1 {
		t.Fatalf("login checks = %+v, want one", got)
	}
	c := got[0]
	if c.ServerID != "s" || c.URL != "https://login.tailscale.com/a/l1b2c3d4e5f6" ||
		!strings.Contains(c.Message, "requires an additional check") || strings.Contains(c.Message, "\r") {
		t.Errorf("login check = %+v", c)
	}
}

func TestASignInThatNeverFinishesSaysSo(t *testing.T) {
	withLoginCheckWait(t, 400*time.Millisecond)
	m, _ := checkServer(t, tailscaleBanner, 3*time.Second)

	err := m.Connect(context.Background(), "s")
	if code(err) != apperr.ConnLoginCheckTimeout {
		t.Fatalf("Connect = %v; want CONN_LOGIN_CHECK_TIMEOUT, not unreachable", err)
	}
}

// A banner without a link (a legal notice) changes nothing: no dialog, and a
// server that then says nothing is still given only the usual budget.
func TestAnOrdinaryBannerIsNotASignIn(t *testing.T) {
	withLoginCheckWait(t, 5*time.Second)
	m, emit := checkServer(t, "Authorized use only.\n", 2*time.Second)

	start := time.Now()
	err := m.Connect(context.Background(), "s")
	if err == nil || code(err) == apperr.ConnLoginCheckTimeout {
		t.Fatalf("Connect = %v; want the usual failure for a silent server", err)
	}
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Errorf("a server with a legal banner was waited on for %v", took)
	}
	if got := emit.got(); len(got) != 0 {
		t.Errorf("a legal banner was shown as a sign-in: %+v", got)
	}
}
