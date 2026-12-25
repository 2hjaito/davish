package assistant

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"davish/internal/events"
	"davish/internal/lock"
	"davish/internal/mcp"
)

// tokenEnv is the bridge's variable, kept out of the agent's own
// environment (Env) and set only for the MCP server it starts.
const tokenEnv = mcp.TokenEnv

// Prompt is appended to Claude Code's system prompt. A constant: nothing
// the user or a server wrote goes on the command line.
const Prompt = "You run inside Davish, a desktop app that manages Linux servers over SSH. " +
	"You can only read one server, through the davish tools; you cannot change anything, " +
	"run commands of your own, or read files. Look before you answer: call the tools you need, " +
	"then explain what you found in plain words and in the language the user writes in. " +
	"When a command would help, put it in a fenced code block for the user to run in their own terminal, " +
	"and say what it changes. Never ask for passwords or keys."

// Args are the switches the agent always runs with: print mode reading and
// writing stream JSON, no built-in tool, only the MCP servers in mcpConfig
// (Davish's), no settings, hooks or slash commands of the user's, nothing
// saved to disk, and every Davish tool allowed without asking. The
// question never goes here: it is written to stdin.
func Args(mcpConfig string) []string {
	return []string{
		"--print",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--verbose",
		"--tools", "",
		"--mcp-config", mcpConfig,
		"--strict-mcp-config",
		"--allowedTools", "mcp__davish",
		"--permission-mode", "dontAsk",
		"--setting-sources", "",
		"--no-session-persistence",
		"--disable-slash-commands",
		"--append-system-prompt", Prompt,
	}
}

// MaxQuestion bounds one question, in bytes.
const MaxQuestion = 32 << 10

// maxLine bounds one stream-json line; a longer one ends the session.
const maxLine = 8 << 20

// stopWait is how long a stopped agent gets to exit before it is killed.
const stopWait = 3 * time.Second

// Granter lets one agent read one server (mcp.Controller.Grant).
type Granter interface {
	Grant(serverID string) (token string, revoke func(), err error)
}

// Config is what the Manager needs from the app.
type Config struct {
	// Dir holds the work folder and each conversation's MCP config, in this
	// computer's own config folder.
	Dir string
	// Home is the user's home folder, for Places.
	Home string
	// Self is the Davish program, which the agent starts as `Davish mcp`.
	Self  string
	Grant Granter
	Emit  func(Event)
	Log   *slog.Logger
	// LookPath and Environ default to exec.LookPath and os.Environ.
	LookPath func(string) (string, error)
	Environ  func() []string
}

// Info is what the Assistant window shows before a conversation.
type Info struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	// Problem is "", "notFound", "unsupported" or "broken".
	Problem string `json:"problem"`
	Detail  string `json:"detail,omitempty"`
}

// Manager runs the conversations, one agent process each.
type Manager struct {
	cfg Config

	mu       sync.Mutex
	sessions map[string]*session
	checked  map[string]string // program path + mod time → version, once Check passed
}

// New returns a Manager; nothing runs until Start.
func New(cfg Config) *Manager {
	if cfg.LookPath == nil {
		cfg.LookPath = exec.LookPath
	}
	if cfg.Environ == nil {
		cfg.Environ = os.Environ
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Manager{cfg: cfg, sessions: map[string]*session{}, checked: map[string]string{}}
}

// Find looks for Claude Code and checks it, for the window.
func (m *Manager) Find(ctx context.Context, override string) Info {
	exe, version, err := m.program(ctx, override)
	info := Info{Path: exe, Version: version}
	switch {
	case err == nil:
	case errors.Is(err, ErrNotFound):
		info.Problem = "notFound"
	case errors.Is(err, ErrUnsupported):
		info.Problem, info.Detail = "unsupported", err.Error()
	default:
		info.Problem, info.Detail = "broken", err.Error()
	}
	return info
}

func (m *Manager) program(ctx context.Context, override string) (exe, version string, err error) {
	exe, err = Find(override, m.cfg.Home, m.cfg.LookPath)
	if err != nil {
		return "", "", err
	}
	key := exe
	if fi, err := os.Stat(exe); err == nil {
		key += "@" + fi.ModTime().String()
	}
	m.mu.Lock()
	version, ok := m.checked[key]
	m.mu.Unlock()
	if ok {
		return exe, version, nil
	}
	version, err = Check(ctx, exe, Env(m.cfg.Environ(), exe, m.cfg.Home))
	if err != nil {
		return exe, version, err
	}
	m.mu.Lock()
	m.checked[key] = version
	m.mu.Unlock()
	return exe, version, nil
}

// session is one running agent.
type session struct {
	id       string
	serverID string
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	revoke   func()
	config   string
	done     chan struct{}

	mu    sync.Mutex
	asked bool
}

func newID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Start begins a conversation about serverID and returns its id; events
// come through Config.Emit until KindExit.
func (m *Manager) Start(ctx context.Context, serverID, override string) (string, error) {
	if serverID == "" {
		return "", errors.New("assistant: no server")
	}
	exe, _, err := m.program(ctx, override)
	if err != nil {
		return "", err
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	work := filepath.Join(m.cfg.Dir, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		return "", fmt.Errorf("assistant: %w", err)
	}
	token, revoke, err := m.cfg.Grant.Grant(serverID)
	if err != nil {
		return "", fmt.Errorf("assistant: %w", err)
	}
	config := filepath.Join(m.cfg.Dir, id+".mcp.json")
	if err := writeConfig(config, m.cfg.Self, token); err != nil {
		revoke()
		return "", err
	}
	cmd := exec.Command(exe, Args(config)...) //nolint:gosec // the user's own Claude Code; constant switches, the question goes to stdin
	cmd.Dir = work
	cmd.Env = Env(m.cfg.Environ(), exe, m.cfg.Home)
	hide(cmd)
	stdin, err1 := cmd.StdinPipe()
	stdout, err2 := cmd.StdoutPipe()
	tail := &tailBuffer{}
	cmd.Stderr = tail
	if err := errors.Join(err1, err2); err != nil {
		revoke()
		_ = os.Remove(config)
		return "", fmt.Errorf("assistant: %w", err)
	}
	if err := cmd.Start(); err != nil {
		revoke()
		_ = os.Remove(config)
		return "", fmt.Errorf("assistant: %w", err)
	}
	s := &session{id: id, serverID: serverID, cmd: cmd, stdin: stdin, revoke: revoke, config: config, done: make(chan struct{})}
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	m.cfg.Log.Info("assistant: conversation started", "op", "assistant", "session", id, "server", serverID)
	go m.read(s, stdout, tail)
	return id, nil
}

// writeConfig writes the MCP config that starts `Davish mcp` with the
// granted token, readable by this user only.
func writeConfig(path, self, token string) error {
	b, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"davish": map[string]any{
				"command": self,
				"args":    []string{"mcp"},
				"env":     map[string]string{tokenEnv: token},
			},
		},
	})
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("assistant: %w", err)
	}
	return nil
}

// read turns the agent's output into events until it exits, then cleans up.
func (m *Manager) read(s *session, stdout io.Reader, tail *tailBuffer) {
	emit := func(e Event) {
		e.Session = s.id
		m.cfg.Emit(e)
	}
	r := bufio.NewReaderSize(stdout, 64<<10)
	stopped := false
	for {
		raw, err := readLine(r)
		if len(raw) > 0 && !stopped {
			for _, e := range Parse(raw) {
				emit(e)
				if e.Kind == KindError {
					// The switches did not hold: stop before any question.
					stopped = true
					m.cfg.Log.Warn("assistant: agent stopped", "op", "assistant", "session", s.id, "why", e.Text)
					go m.Stop(s.id)
				}
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !stopped {
				emit(Event{Kind: KindError, Text: err.Error()})
			}
			break
		}
	}
	err := s.cmd.Wait()
	m.mu.Lock()
	delete(m.sessions, s.id)
	m.mu.Unlock()
	s.revoke()
	_ = os.Remove(s.config)
	close(s.done)
	exit := Event{Kind: KindExit}
	if err != nil {
		exit.Failed = true
		exit.Text = tail.last()
	}
	m.cfg.Log.Info("assistant: conversation ended", "op", "assistant", "session", s.id, "err", err)
	emit(exit)
}

// readLine reads one line, refusing one longer than maxLine.
func readLine(r *bufio.Reader) ([]byte, error) {
	var out []byte
	for {
		chunk, err := r.ReadSlice('\n')
		out = append(out, chunk...)
		if len(out) > maxLine {
			return nil, errors.New("assistant: a line from the agent was too long")
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return out, err
		}
	}
}

// Send asks the next question. The first one also says which server the
// conversation is about, by its ID only.
func (m *Manager) Send(id, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("assistant: empty question")
	}
	if len(text) > MaxQuestion {
		return fmt.Errorf("assistant: the question is longer than %d bytes", MaxQuestion)
	}
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return errors.New("assistant: the conversation has ended")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.asked {
		text = fmt.Sprintf("[Davish: this conversation is about the server with id %q; call list_servers to see it.]\n\n%s", s.serverID, text)
		s.asked = true
	}
	b, err := userLine(text)
	if err != nil {
		return err
	}
	if _, err := s.stdin.Write(b); err != nil {
		return fmt.Errorf("assistant: %w", err)
	}
	return nil
}

// Stop ends a conversation: stdin closes, and the process is killed if it
// has not exited after stopWait. It returns once the process is gone.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return
	}
	s.revoke() // no more tool calls, whatever the agent does next
	_ = s.stdin.Close()
	select {
	case <-s.done:
	case <-time.After(stopWait):
		_ = s.cmd.Process.Kill()
		<-s.done
	}
}

// StopAll ends every conversation, for the lock and for quitting.
func (m *Manager) StopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Stop(id)
		}()
	}
	wg.Wait()
}

// Observe ends every conversation when the app locks. The app passes every
// event it emits.
func (m *Manager) Observe(name string, payload any) {
	if name != events.LockState {
		return
	}
	if st, ok := payload.(lock.State); ok && st.Locked {
		go m.StopAll()
	}
}

// tailBuffer keeps the end of the agent's stderr, for why it exited.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

const tailSize = 2 << 10

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailSize {
		t.buf = t.buf[len(t.buf)-tailSize:]
	}
	return len(p), nil
}

// last is the last non-empty line, cut short.
func (t *tailBuffer) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	return clip(strings.TrimSpace(lines[len(lines)-1]), 300)
}
