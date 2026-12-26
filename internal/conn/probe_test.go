package conn

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/store"
)

type probeServers map[string]store.Server

func (s probeServers) Server(_ context.Context, id string) (store.Server, error) {
	if srv, ok := s[id]; ok {
		return srv, nil
	}
	return store.Server{}, errors.New("no such server")
}

// probeClient connects to a loopback SSH server that answers global
// requests when answer is set, and leaves them unanswered otherwise, as a
// connection over a network that went away does.
func probeClient(t *testing.T, answer bool) *ssh.Client {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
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
		_, chans, reqs, err := ssh.NewServerConn(c, cfg)
		if err != nil {
			return
		}
		go func() {
			for ch := range chans {
				_ = ch.Reject(ssh.Prohibited, "test")
			}
		}()
		for r := range reqs {
			if answer {
				_ = r.Reply(false, nil)
			}
		}
	}()
	client, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{User: "u",
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second}) //nolint:gosec // a test server
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func closedSoon(c *ssh.Client) bool {
	done := make(chan struct{})
	go func() {
		_ = c.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(3 * time.Second):
		return false
	}
}

// Probe closes the connection that no longer answers, so it reconnects at
// once, and leaves the one that answers and the one through a control
// socket (which cannot take keepalives, #301) alone.
func TestProbeClosesOnlyAConnectionThatDoesNotAnswer(t *testing.T) {
	alive, dead, viaControl := probeClient(t, true), probeClient(t, false), probeClient(t, false)
	m := &Manager{
		servers: probeServers{"viaControl": {ControlPath: "/tmp/ctl"}},
		log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		root:    context.Background(),
		conns: map[string]*link{
			"alive":      {state: StateConnected, client: alive},
			"dead":       {state: StateConnected, client: dead},
			"viaControl": {state: StateConnected, client: viaControl},
			"failed":     {state: StateFailed},
		},
	}
	m.Probe(300 * time.Millisecond)
	if !closedSoon(dead) {
		t.Fatal("a connection that did not answer was left open")
	}
	m.wg.Wait()
	for name, c := range map[string]*ssh.Client{"alive": alive, "viaControl": viaControl} {
		if _, _, err := c.SendRequest("keepalive@openssh.com", false, nil); err != nil {
			t.Fatalf("%s was closed: %v", name, err)
		}
	}
}
