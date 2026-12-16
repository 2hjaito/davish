package conn

import (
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

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/fakessh"
	"davish/internal/store"
)

// commandLog is a server that serves SFTP and records every exec or shell
// request. An SFTP-only connection must not send either.
type commandLog struct {
	mu    sync.Mutex
	execs []string
}

func (c *commandLog) handler(ch ssh.Channel, req *ssh.Request) {
	switch req.Type {
	case "exec", "shell":
		line := req.Type + " " + fakessh.Command(req)
		c.mu.Lock()
		c.execs = append(c.execs, line)
		c.mu.Unlock()
		if req.WantReply {
			req.Reply(true, nil) //nolint:errcheck,gosec // the client may be gone
		}
		if req.Type == "exec" {
			_, _ = io.WriteString(ch, "Linux\n")
			fakessh.Exit(ch, 0)
		}
		return
	case "subsystem":
		var name struct{ Name string }
		if ssh.Unmarshal(req.Payload, &name) != nil || name.Name != "sftp" {
			if req.WantReply {
				req.Reply(false, nil) //nolint:errcheck,gosec // the client may be gone
			}
			return
		}
		if req.WantReply {
			req.Reply(true, nil) //nolint:errcheck,gosec // the client may be gone
		}
		go func() {
			srv := sftp.NewRequestServer(ch, sftp.InMemHandler())
			srv.Serve() //nolint:errcheck,gosec // ends when the client closes
			ch.Close()  //nolint:errcheck,gosec // session over
		}()
		return
	}
	if req.WantReply {
		req.Reply(true, nil) //nolint:errcheck,gosec // the client may be gone
	}
}

func (c *commandLog) commands() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.execs))
	copy(out, c.execs)
	return out
}

func connectFake(t *testing.T, proto store.Protocol, h fakessh.Handler) *Manager {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")

	fs := fakessh.Start(t, h)
	host, portStr, err := net.SplitHostPort(fs.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	hk := NewHostKeys(filepath.Join(t.TempDir(), "known_hosts"))
	if err := hk.Add(fs.Addr, fs.HostKey); err != nil {
		t.Fatal(err)
	}
	m := NewManager(oneServer{
		ID: "s", Host: host, Port: port, User: "u", Auth: store.AuthPassword, Protocol: proto,
	}, passwordOnly("pw"), hk, &statusLog{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{})
	t.Cleanup(m.Close)
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatal(err)
	}
	return m
}

// An SFTP-only server is reachable, Files can use the subsystem, and nothing
// asks for a shell. Client is the gate every command goes through.
func TestSFTPOnlyOpensNoCommand(t *testing.T) {
	log := &commandLog{}
	m := connectFake(t, store.ProtocolSFTP, log.handler)

	sc, err := m.SFTP("s")
	if err != nil {
		t.Fatal(err)
	}
	f, err := sc.Create("/note.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := sc.Open("/note.txt")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(got)
	got.Close() //nolint:errcheck,gosec // test read
	if err != nil || string(body) != "hello" {
		t.Fatalf("read %q, %v", body, err)
	}

	if _, err := m.Client("s"); code(err) != apperr.SFTPOnly {
		t.Fatalf("Client = %v, want SFTP_ONLY", err)
	}
	// Detection would have run uname by now on a full login. Give it the
	// same moment, then check it did not.
	time.Sleep(200 * time.Millisecond)
	if cmds := log.commands(); len(cmds) != 0 {
		t.Fatalf("remote commands on an SFTP-only server: %v", cmds)
	}
	if m.Platform("s") != "unknown" {
		t.Fatalf("platform = %s, want unknown without a probe", m.Platform("s"))
	}
}

// A full login still asks the server what it runs. The SFTP-only path must
// not have turned that off for everyone else.
func TestFullSSHStillProbesTheOS(t *testing.T) {
	log := &commandLog{}
	connectFake(t, "", log.handler)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, c := range log.commands() {
			if strings.Contains(c, "uname") {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("a full SSH login never ran uname, commands: %v", log.commands())
}
