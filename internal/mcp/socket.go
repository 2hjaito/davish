package mcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The socket and its token live in the computer's own config folder
// (store.LocalDir), never in a portable data folder: they belong to the app
// running here.
const (
	SocketName = "mcp.sock"
	TokenName  = "mcp.token"
)

// ErrBusy means another Davish on this computer already serves MCP.
var ErrBusy = errors.New("another Davish already serves MCP on this computer")

// helloTimeout bounds how long a connection may take to present its token.
const helloTimeout = 5 * time.Second

type hello struct {
	Token string `json:"token"`
}

// Host serves MCP on the local socket while the feature is on. A bridge
// must first send the token from TokenName; anything else is closed.
type Host struct {
	dir    string
	server func() *Server
	log    *slog.Logger

	mu     sync.Mutex
	ln     net.Listener
	token  string
	cancel context.CancelFunc
	conns  map[net.Conn]struct{}
}

// NewHost serves in dir, building the Server for each connection.
func NewHost(dir string, server func() *Server, log *slog.Logger) *Host {
	return &Host{dir: dir, server: server, log: log, conns: map[net.Conn]struct{}{}}
}

// Running tells whether the socket is open.
func (h *Host) Running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ln != nil
}

// Start opens the socket and writes a fresh token. It does nothing when
// already running, and returns ErrBusy when another app holds the socket.
func (h *Host) Start() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ln != nil {
		return nil
	}
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	path := filepath.Join(h.dir, SocketName)
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = c.Close()
		return ErrBusy
	}
	_ = os.Remove(path) // a socket left by a Davish that did not close
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Errorf("mcp token: %w", err)
	}
	token := hex.EncodeToString(raw[:])
	ln, err := net.Listen("unix", path)
	if err != nil {
		return fmt.Errorf("mcp socket: %w", err)
	}
	// Only this user may connect; on Windows the user's profile folder
	// already keeps others out, and the token is checked either way.
	_ = os.Chmod(path, 0o600)
	if err := writePrivate(filepath.Join(h.dir, TokenName), token); err != nil {
		_ = ln.Close()
		_ = os.Remove(path)
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.ln, h.token, h.cancel = ln, token, cancel
	go h.accept(ctx, ln, token)
	return nil
}

// Stop closes the socket and every bridge on it, and removes the token.
func (h *Host) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ln == nil {
		return
	}
	h.cancel()
	_ = h.ln.Close()
	for c := range h.conns {
		_ = c.Close()
	}
	h.ln, h.token, h.cancel = nil, "", nil
	_ = os.Remove(filepath.Join(h.dir, SocketName))
	_ = os.Remove(filepath.Join(h.dir, TokenName))
}

func (h *Host) accept(ctx context.Context, ln net.Listener, token string) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return // closed by Stop
		}
		h.mu.Lock()
		if h.ln != ln {
			h.mu.Unlock()
			_ = c.Close()
			return
		}
		h.conns[c] = struct{}{}
		h.mu.Unlock()
		go h.serve(ctx, c, token)
	}
}

func (h *Host) serve(ctx context.Context, c net.Conn, token string) {
	defer func() {
		h.mu.Lock()
		delete(h.conns, c)
		h.mu.Unlock()
		_ = c.Close()
	}()
	_ = c.SetReadDeadline(time.Now().Add(helloTimeout))
	r := bufio.NewReaderSize(c, 64<<10)
	line, err := r.ReadString('\n')
	if err != nil {
		return
	}
	var hi hello
	if json.Unmarshal([]byte(strings.TrimSpace(line)), &hi) != nil ||
		subtle.ConstantTimeCompare([]byte(hi.Token), []byte(token)) != 1 {
		h.log.Warn("mcp: a connection without the right token was closed", "op", "mcp")
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	h.log.Info("mcp: an agent connected", "op", "mcp")
	if err := h.server().Serve(ctx, r, c); err != nil && ctx.Err() == nil {
		h.log.Warn("mcp: session ended", "op", "mcp", "err", err)
	}
}

func writePrivate(path, text string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o600); err != nil {
		return fmt.Errorf("mcp token: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("mcp token: %w", err)
	}
	return nil
}

// NotRunning is what the bridge answers when it cannot reach the app.
const NotRunning = "Davish is not open, or MCP is off. Open Davish and turn on Settings → AI agents (MCP), then try again."

// Bridge relays MCP between the agent (in, out) and the app's socket in
// dir. When the app cannot be reached it still answers, so the agent shows
// why instead of hanging. It returns the process's exit status.
func Bridge(dir string, in io.Reader, out io.Writer) int {
	c, err := dial(dir)
	if err != nil {
		refuse(in, out, NotRunning)
		return 1
	}
	defer c.Close() //nolint:errcheck // done either way
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(out, c)
		close(done)
	}()
	_, _ = io.Copy(c, in)
	if uc, ok := c.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	<-done
	return 0
}

func dial(dir string) (net.Conn, error) {
	token, err := os.ReadFile(filepath.Join(dir, TokenName)) //nolint:gosec // this computer's config folder
	if err != nil {
		return nil, err
	}
	c, err := net.DialTimeout("unix", filepath.Join(dir, SocketName), 3*time.Second)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(hello{Token: strings.TrimSpace(string(token))})
	if _, err := c.Write(append(b, '\n')); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

// refuse answers every request with msg, until in ends.
func refuse(in io.Reader, out io.Writer, msg string) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	for sc.Scan() {
		var req request
		if json.Unmarshal(sc.Bytes(), &req) != nil || len(req.ID) == 0 {
			continue
		}
		b, _ := json.Marshal(fail(req.ID, codeInvalidRequest, msg))
		_, _ = out.Write(append(b, '\n'))
	}
}
