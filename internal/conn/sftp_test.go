package conn

import (
	"bytes"
	"context"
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
	"davish/internal/fakessh"
	"davish/internal/store"
)

// refuseSFTP is a server with SFTP turned off, as QNAP QTS ships (#344):
// sshd turns the subsystem request down.
func refuseSFTP(ch ssh.Channel, req *ssh.Request) {
	if req.WantReply {
		req.Reply(false, nil) //nolint:errcheck,gosec // the client may be gone
	}
	if req.Type == "exec" {
		fakessh.Exit(ch, 127)
	}
}

// A server that refuses the sftp subsystem is connected: Files must say
// SFTP is off, not that the server is not connected (#344).
func TestOpenSFTPWhenTheServerRefusesTheSubsystem(t *testing.T) {
	client := fakessh.Start(t, refuseSFTP).Dial(t)

	_, err := openSFTP(client, 5*time.Second, true)
	if got := code(err); got != apperr.SFTPUnavailable {
		t.Fatalf("code = %q (%v), want %q", got, err, apperr.SFTPUnavailable)
	}
}

// A subsystem that starts and ends at once, without speaking SFTP, is the
// same for the user: there is no SFTP on that server.
func TestOpenSFTPWhenTheSubsystemIsNotSFTP(t *testing.T) {
	client := fakessh.Start(t, func(ch ssh.Channel, req *ssh.Request) {
		if req.WantReply {
			req.Reply(true, nil) //nolint:errcheck,gosec // the client may be gone
		}
		if req.Type == "subsystem" {
			fakessh.Exit(ch, 1)
		}
	}).Dial(t)

	_, err := openSFTP(client, 5*time.Second, true)
	if got := code(err); got != apperr.SFTPUnavailable {
		t.Fatalf("code = %q (%v), want %q", got, err, apperr.SFTPUnavailable)
	}
}

// A refused subsystem leaves its session closed. Files retries, and sshd
// allows 10 sessions per connection: leaked ones would end up blocking
// every app on that server.
func TestOpenSFTPClosesTheSessionItCouldNotUse(t *testing.T) {
	closed := make(chan struct{}, 1)
	client := fakessh.Start(t, func(ch ssh.Channel, req *ssh.Request) {
		refuseSFTP(ch, req)
		if req.Type == "subsystem" {
			go func() {
				// Reading ends when the client closes the channel.
				_, _ = io.Copy(io.Discard, ch)
				closed <- struct{}{}
			}()
		}
	}).Dial(t)

	if _, err := openSFTP(client, 5*time.Second, true); err == nil {
		t.Fatal("openSFTP succeeded on a server without SFTP")
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the session of the refused subsystem was left open")
	}
}

// A connection that is gone still reads as not connected.
func TestOpenSFTPOnAClosedConnection(t *testing.T) {
	client := fakessh.Start(t, refuseSFTP).Dial(t)
	client.Close() //nolint:errcheck,gosec // closed on purpose

	_, err := openSFTP(client, 5*time.Second, true)
	if got := code(err); got != apperr.ConnNotConnected {
		t.Fatalf("code = %q (%v), want %q", got, err, apperr.ConnNotConnected)
	}
}

type passwordOnly string

func (p passwordOnly) Get(_ string, kind store.SecretKind) (string, error) {
	if kind == store.SecretPassword {
		return string(p), nil
	}
	return "", store.ErrNoSecret
}

// syncBuffer is a log destination the manager's goroutines can share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// The support log says why SFTP did not open, so a report like #344 shows
// it: Files used to fail without a line in davish.log.
func TestManagerLogsWhySFTPIsUnavailable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")

	srv := fakessh.Start(t, refuseSFTP)
	host, portStr, _ := net.SplitHostPort(srv.Addr)
	port, _ := strconv.Atoi(portStr)
	hk := NewHostKeys(filepath.Join(t.TempDir(), "known_hosts"))
	if err := hk.Add(srv.Addr, srv.HostKey); err != nil {
		t.Fatal(err)
	}
	var logBuf syncBuffer
	m := NewManager(oneServer{ID: "s", Host: host, Port: port, User: "u", Auth: store.AuthPassword},
		passwordOnly("pw"), hk, &statusLog{}, slog.New(slog.NewTextHandler(&logBuf, nil)), Options{})
	t.Cleanup(m.Close)
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatal(err)
	}

	_, err := m.SFTP("s")
	if got := code(err); got != apperr.SFTPUnavailable {
		t.Fatalf("code = %q (%v), want %q", got, err, apperr.SFTPUnavailable)
	}
	if log := logBuf.String(); !strings.Contains(log, "sftp unavailable") || !strings.Contains(log, "server=s") {
		t.Fatalf("support log has no line for the refused sftp:\n%s", log)
	}
}
