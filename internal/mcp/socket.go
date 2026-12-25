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

// Host serves MCP on the local socket. Each connection must first send a
// token, and the token decides the Gate its tools go through: the token in
// TokenName, written while the feature is on, opens the user's allow list
// for outside agents; a token from Grant opens one server, for the
// assistant's own agent (ADR 0049). Anything else is closed.
type Host struct {
	dir    string
	server func(Gate) *Server
	log    *slog.Logger

	mu     sync.Mutex
	ln     net.Listener
	cancel context.CancelFunc
	// gates holds every live token; global is the one in TokenName, or "".
	gates  map[string]Gate
	global string
	conns  map[net.Conn]string
}

// NewHost serves in dir, building the Server for each connection with the
// Gate its token opens.
func NewHost(dir string, server func(Gate) *Server, log *slog.Logger) *Host {
	return &Host{dir: dir, server: server, log: log, gates: map[string]Gate{}, conns: map[net.Conn]string{}}
}

// Running tells whether outside agents can connect: the feature is on and
// the socket open.
func (h *Host) Running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.global != ""
}

func newToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("mcp token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// open starts listening unless it is already; h.mu is held.
func (h *Host) open() error {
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
	ln, err := net.Listen("unix", path)
	if err != nil {
		return fmt.Errorf("mcp socket: %w", err)
	}
	// Only this user may connect; on Windows the user's profile folder
	// already keeps others out, and the token is checked either way.
	_ = os.Chmod(path, 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	h.ln, h.cancel = ln, cancel
	go h.accept(ctx, ln)
	return nil
}

// closeIfIdle stops listening once no token is left; h.mu is held.
func (h *Host) closeIfIdle() {
	if h.ln == nil || len(h.gates) > 0 {
		return
	}
	h.cancel()
	_ = h.ln.Close()
	h.ln, h.cancel = nil, nil
	_ = os.Remove(filepath.Join(h.dir, SocketName))
}

// drop forgets a token and closes the connections that used it; h.mu is held.
func (h *Host) drop(token string) {
	delete(h.gates, token)
	for c, t := range h.conns {
		if t == token {
			_ = c.Close()
		}
	}
}

// Start lets outside agents in through gate: it opens the socket if need be
// and writes a fresh token to TokenName. It does nothing when already
// started, and returns ErrBusy when another app holds the socket.
func (h *Host) Start(gate Gate) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.global != "" {
		return nil
	}
	if err := h.open(); err != nil {
		return err
	}
	token, err := newToken()
	if err == nil {
		err = writePrivate(filepath.Join(h.dir, TokenName), token)
	}
	if err != nil {
		h.closeIfIdle()
		return err
	}
	h.gates[token], h.global = gate, token
	return nil
}

// Stop shuts outside agents out: their token goes, with its file and every
// bridge using it. The socket stays open while a Grant is live.
func (h *Host) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.global != "" {
		h.drop(h.global)
		h.global = ""
		_ = os.Remove(filepath.Join(h.dir, TokenName))
	}
	h.closeIfIdle()
}

// Grant opens the socket for one more token, whose connections go through
// gate, whether or not outside agents are let in. The token is written
// nowhere: the caller hands it to the agent it starts. revoke forgets it and
// closes what used it.
func (h *Host) Grant(gate Gate) (token string, revoke func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.open(); err != nil {
		return "", nil, err
	}
	if token, err = newToken(); err != nil {
		h.closeIfIdle()
		return "", nil, err
	}
	h.gates[token] = gate
	var once sync.Once
	return token, func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.drop(token)
			h.closeIfIdle()
		})
	}, nil
}

func (h *Host) accept(ctx context.Context, ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return // closed
		}
		h.mu.Lock()
		if h.ln != ln {
			h.mu.Unlock()
			_ = c.Close()
			return
		}
		h.conns[c] = ""
		h.mu.Unlock()
		go h.serve(ctx, c)
	}
}

// gateFor finds the gate of a token, comparing every live one in constant time.
func (h *Host) gateFor(token string) (Gate, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var found Gate
	ok := false
	for t, g := range h.gates {
		if subtle.ConstantTimeCompare([]byte(token), []byte(t)) == 1 {
			found, ok = g, true
		}
	}
	return found, ok
}

func (h *Host) serve(ctx context.Context, c net.Conn) {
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
	var gate Gate
	ok := json.Unmarshal([]byte(strings.TrimSpace(line)), &hi) == nil && hi.Token != ""
	if ok {
		gate, ok = h.gateFor(hi.Token)
	}
	if ok {
		h.mu.Lock()
		// The token may have been revoked between the check and here.
		if _, live := h.gates[hi.Token]; live {
			h.conns[c] = hi.Token
		} else {
			ok = false
		}
		h.mu.Unlock()
	}
	if !ok {
		h.log.Warn("mcp: a connection without the right token was closed", "op", "mcp")
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	h.log.Info("mcp: an agent connected", "op", "mcp")
	if err := h.server(gate).Serve(ctx, r, c); err != nil && ctx.Err() == nil {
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

// TokenEnv names the variable that carries a granted token to the bridge
// the assistant's agent starts; without it the bridge reads TokenName.
const TokenEnv = "DAVISH_MCP_TOKEN" //nolint:gosec // the name of a variable, not a secret

func dial(dir string) (net.Conn, error) {
	token := []byte(os.Getenv(TokenEnv))
	if len(token) == 0 {
		var err error
		token, err = os.ReadFile(filepath.Join(dir, TokenName)) //nolint:gosec // this computer's config folder
		if err != nil {
			return nil, err
		}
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
