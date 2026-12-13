package conn

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/store"
)

// serveOnce accepts one SSH handshake on a loopback port with cfg.
func serveOnce(t *testing.T, cfg *ssh.ServerConfig) string {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close() //nolint:errcheck // test server
		_, _, _, _ = ssh.NewServerConn(c, cfg)
	}()
	return ln.Addr().String()
}

// With no agent and no key in ~/.ssh, automatic login still tries "none",
// which Tailscale SSH accepts (#432); a server that wants a key refuses it.
func TestAutomaticLoginWithNoKeysTriesNone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	old := agentDial
	agentDial = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent") }
	t.Cleanup(func() { agentDial = old })

	m := &Manager{}
	w := &signWatch{}
	auth, release, err := m.authMethods(store.Server{Auth: store.AuthAgent}, w)
	if err != nil || len(auth) != 0 || !w.noKeys {
		t.Fatalf("authMethods = %v, %v, noKeys %v", auth, err, w.noKeys)
	}
	release()

	dial := func(addr string) error {
		c, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{User: "u", Auth: auth,
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second}) //nolint:gosec // a test server
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	if err := dial(serveOnce(t, &ssh.ServerConfig{NoClientAuth: true})); err != nil {
		t.Fatalf("a server that lets anyone in on the network refused: %v", err)
	}
	wantsKey := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
		return nil, errors.New("no")
	}}
	if err := dial(serveOnce(t, wantsKey)); err == nil || !strings.Contains(err.Error(), "unable to authenticate") {
		t.Fatalf("a server that wants a key: %v", err)
	}
}
