// Package term runs interactive shells on a PTY over the server's shared
// SSH connection and streams their output to the frontend.
package term

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/events"
	"davish/internal/platform"
	"davish/internal/shellx"
)

//go:embed prompt.bash
var promptScript string

// tmuxName is a tmux session name Davish gives (davish-1…), safe on a
// command line and to tmux, which reads "." and ":" as targets.
var tmuxName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// promptCommand starts bash with Davish's prompt. The script travels as one
// quoted argument and bash reads it through process substitution, so nothing
// is written on the server (.claude/docs/adr/0004). The login shell runs this line,
// which is why it is only used when that shell is bash.
var promptCommand = "exec bash --rcfile <(printf '%s\\n' " + shellx.Quote(promptScript) + ") -i"

// ClientSource hands out the live SSH client of a server and tells what OS
// it runs. WaitPlatform waits (a few seconds at most) for the detection that
// follows a connect.
type ClientSource interface {
	Client(serverID string) (*ssh.Client, error)
	WaitPlatform(ctx context.Context, serverID string) platform.OS
}

// Emitter pushes events to the frontend.
type Emitter interface {
	Emit(name string, payload any)
}

// Data is the term:data payload. Output is base64 because a PTY can emit
// bytes that are not valid UTF-8, or split a character across reads.
type Data struct {
	ID  string `json:"id"`
	B64 string `json:"b64"`
}

// Exit is the term:exit payload; Code is -1 when the shell died without one.
type Exit struct {
	ID   string `json:"id"`
	Code int    `json:"code"`
}

// flushEvery batches output so `cat bigfile` does not flood the webview.
const flushEvery = 16 * time.Millisecond

// Service owns every terminal session.
type Service struct {
	clients ClientSource
	emit    Emitter
	log     *slog.Logger

	// mu guards sessions.
	mu       sync.Mutex
	sessions map[string]*session
	wg       sync.WaitGroup
}

type session struct {
	serverID string // '' for a shell on this computer (ADR 0034)
	ctl      control

	// writeMu serializes writes to stdin. Each Wails call runs on its own
	// goroutine, and x/crypto/ssh builds every data packet of a channel in
	// one shared buffer: two keys written at once could send a corrupt
	// packet, and the server then drops the whole connection.
	writeMu sync.Mutex
	stdin   io.WriteCloser

	// pid is the shell's process ID, read from the mark it prints before its
	// first prompt (foreground.go). 0 while unknown, and on servers where the
	// mark never came.
	pid int
}

// control is what Resize, Close and CloseAll need from a session: an SSH
// session on a server, or a PTY on this computer.
type control interface {
	resize(cols, rows int) error
	// hangup ends the shell as a closed terminal window would.
	hangup()
	// kill ends it at once, on shutdown.
	kill()
}

// sshControl drives a session on a server.
type sshControl struct{ sess *ssh.Session }

func (c sshControl) resize(cols, rows int) error { return c.sess.WindowChange(rows, cols) }

func (c sshControl) hangup() {
	// Closing alone hangs up the PTY, which a command that has not yet
	// taken it as its terminal can miss; the server then waits for the
	// command. A signal goes to the process itself. Old servers ignore it.
	c.sess.Signal(ssh.SIGHUP) //nolint:errcheck,gosec // best effort
	c.sess.Close()            //nolint:errcheck,gosec // ends the session either way
}

func (c sshControl) kill() { c.sess.Close() } //nolint:errcheck,gosec // shutting down

// New creates the service; call Close on shutdown.
func New(clients ClientSource, emit Emitter, log *slog.Logger) *Service {
	return &Service{clients: clients, emit: emit, log: log, sessions: map[string]*session{}}
}

// Start opens a login shell on serverID sized cols×rows and returns its ID.
// With prompt, a bash login shell gets Davish's powerline prompt; other
// shells open untouched. A non-empty dir is where the shell starts; if it
// cannot be entered the shell starts in the home directory instead.
func (s *Service) Start(ctx context.Context, serverID string, cols, rows int, prompt bool, dir string) (string, error) {
	return s.StartIn(ctx, serverID, cols, rows, prompt, dir, "")
}

// StartIn is Start, and with a tmux session name the shell opens in that
// tmux session: made if it does not exist, joined again if it does, so a
// phone that lost its connection finds its work where it left it. A
// server without tmux gets the shell Start gives.
func (s *Service) StartIn(ctx context.Context, serverID string, cols, rows int, prompt bool, dir, tmux string) (string, error) {
	if tmux != "" && !tmuxName.MatchString(tmux) {
		return "", apperr.New(apperr.InvalidInput, "not a tmux session name")
	}
	if err := checkSize(cols, rows); err != nil {
		return "", err
	}
	if dir != "" && !path.IsAbs(dir) {
		return "", apperr.New(apperr.InvalidInput, "start directory must be absolute")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// A terminal opened right after connecting waits for the OS to be known,
	// or it would choose before detection has finished. The OS first, then
	// the client: a reconnect during the wait must not leave a closed client
	// in hand.
	os := s.clients.WaitPlatform(ctx, serverID)
	client, err := s.clients.Client(serverID)
	if err != nil {
		return "", err
	}
	// The prompt and start directory are POSIX shell lines; a Windows
	// server gets its plain login shell (cmd.exe or PowerShell).
	command := ""
	if os != platform.Windows {
		command = shellCommand(prompt && loginShellIsBash(client), dir, tmux)
		// The shell says its PID first, so its tab can be asked whether the
		// shell is still in front of the terminal (issue #670). A tmux
		// session is left out: tmux's client is in front there, not the
		// shell inside it.
		if tmux == "" {
			command = pidMarkCommand + "; " + command
		}
	}
	id, _, err := s.open(serverID, client, cols, rows, command, true, nil)
	return id, err
}

// Run runs command on a PTY, as `ssh -t host command` would, for a run
// on several servers at once (.claude/docs/adr/0021). It shares term:data,
// term:exit and Write/Resize/Close with the terminal. onStart, when set,
// gets the session ID before any output is sent; the channel yields the
// exit code (-1 when the connection dropped) once the session ends.
func (s *Service) Run(ctx context.Context, serverID string, cols, rows int, command string, onStart func(id string)) (string, <-chan int, error) {
	if err := checkSize(cols, rows); err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(command) == "" {
		return "", nil, apperr.New(apperr.InvalidInput, "empty command")
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	client, err := s.clients.Client(serverID)
	if err != nil {
		return "", nil, err
	}
	return s.open(serverID, client, cols, rows, command, false, onStart)
}

// open starts command (the login shell when empty) on a new PTY session
// and pumps its output until it ends.
func (s *Service) open(serverID string, client *ssh.Client, cols, rows int, command string, shell bool, onStart func(string)) (string, <-chan int, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", nil, apperr.Session(err)
	}
	// Some servers answer a shell request with a sentence instead of a shell:
	// github.com says "Hi …! You've successfully authenticated, but GitHub
	// does not provide shell access." That sentence is the whole answer, and
	// dropping it leaves a dialog that explains nothing.
	early := &earlyText{}
	var earlyDone chan struct{}
	if r, serr := sess.StderrPipe(); serr == nil {
		earlyDone = make(chan struct{})
		go func() {
			defer close(earlyDone)
			_, _ = io.Copy(early, r) //nolint:errcheck // the text is a courtesy
		}()
	}
	finishEarly := func() string {
		if earlyDone == nil {
			return ""
		}
		select {
		case <-earlyDone:
		case <-time.After(500 * time.Millisecond):
		}
		return strings.TrimSpace(early.String())
	}
	stdin, stdout, err := startShell(sess, cols, rows, command)
	if err != nil {
		// Read what the server said before closing: closing first could
		// cut the channel before its stderr arrived, and the sentence was
		// lost now and then (TestRefusedShellKeepsTheServerWords, on CI).
		said := finishEarly()
		sess.Close() //nolint:errcheck,gosec // failed to start
		if said != "" {
			return "", nil, apperr.Wrap(apperr.ConnNotConnected, strings.SplitN(said, "\n", 2)[0], err)
		}
		return "", nil, err
	}

	id, err := newID()
	if err != nil {
		sess.Close() //nolint:errcheck,gosec // failed to start
		return "", nil, err
	}
	s.mu.Lock()
	s.sessions[id] = &session{serverID: serverID, ctl: sshControl{sess}, stdin: stdin}
	s.mu.Unlock()
	if onStart != nil {
		onStart(id)
	}

	done := make(chan int, 1)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		scan := &pidScan{}
		if !shell {
			// A command on a PTY prints no mark: nothing to look for, and its
			// output must not wait for one.
			scan.done = true
		}
		s.pump(id, stdout, scan)
		code := exitCode(sess.Wait())
		s.mu.Lock()
		delete(s.sessions, id)
		s.mu.Unlock()
		s.emit.Emit(events.TermExit, Exit{ID: id, Code: code})
		s.log.Info("terminal closed", "server", serverID, "code", code)
		done <- code
	}()
	s.log.Info("terminal opened", "server", serverID)
	return id, done, nil
}

// loginShellIsBash asks the server for the user's login shell. Any failure
// counts as no, which falls back to the plain shell.
func loginShellIsBash(client *ssh.Client) bool {
	sess, err := client.NewSession()
	if err != nil {
		return false
	}
	defer sess.Close() //nolint:errcheck // probe only
	out, err := sess.Output(`printf %s "$SHELL"`)
	return err == nil && path.Base(strings.TrimSpace(string(out))) == "bash"
}

// shellCommand is what the session runs: empty for the plain login shell.
func shellCommand(prompt bool, dir, tmux string) string {
	command := ""
	if prompt {
		command = promptCommand
	}
	if command == "" {
		// sshd runs a command through the login shell with -c, which is not
		// a login shell; exec one so profiles load as usual.
		command = `exec "${SHELL:-/bin/sh}" -l`
	}
	if tmux != "" {
		// tmux when the server has it; the shell above when it does not.
		// Mouse on for Davish's session only (never -g: the person's own
		// sessions keep their settings), so a swipe scrolls its history
		// on a phone, as a wheel does.
		command = "if command -v tmux >/dev/null 2>&1; then exec " +
			shellx.Cmd("tmux", "new-session", "-A", "-s", tmux, ";", "set-option", "-t", tmux, "mouse", "on").String() +
			"; fi; " + command
	}
	if dir != "" {
		command = shellx.Cmd("cd", "--", dir).String() + " 2>/dev/null; " + command
	}
	return command
}

// startShell runs command on a PTY, or the login shell when it is empty.
func startShell(sess *ssh.Session, cols, rows int, command string) (io.WriteCloser, io.Reader, error) {
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		return nil, nil, apperr.Wrap(apperr.ConnNotConnected, "cannot allocate a PTY", err)
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("stdin pipe: %w", err)
	}
	// With a PTY the shell's stderr arrives on stdout too.
	stdout, err := sess.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("stdout pipe: %w", err)
	}
	start := sess.Shell
	if command != "" {
		start = func() error { return sess.Start(command) }
	}
	if err := start(); err != nil {
		return nil, nil, apperr.Wrap(apperr.ConnNotConnected, "cannot start the shell", err)
	}
	return stdin, stdout, nil
}

// earlyText keeps the first few kilobytes a server says before the shell
// starts, and is written by one goroutine and read by another.
type earlyText struct {
	mu  sync.Mutex
	buf []byte
}

const earlyLimit = 4 << 10

func (e *earlyText) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if room := earlyLimit - len(e.buf); room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		e.buf = append(e.buf, p...)
	}
	return len(p), nil
}

func (e *earlyText) String() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return string(e.buf)
}

// pump forwards output in batches of at most flushEvery until EOF.
func (s *Service) pump(id string, r io.Reader, scan *pidScan) {
	chunks := make(chan []byte, 64)
	go func() {
		defer close(chunks)
		buf := make([]byte, 32*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				chunks <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()

	var pending []byte
	flush := func() {
		if len(pending) > 0 {
			s.emit.Emit(events.TermData, Data{ID: id, B64: base64.StdEncoding.EncodeToString(pending)})
			pending = pending[:0]
		}
	}
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	// A shell that never prints the mark must not have its prompt held back:
	// once the wait is over, what came goes on.
	markWait := time.NewTimer(pidMarkWait)
	defer markWait.Stop()
	for {
		select {
		case chunk, ok := <-chunks:
			if !ok {
				if rest := scan.stop(); len(rest) > 0 {
					pending = append(pending, rest...)
				}
				flush()
				return
			}
			out := scan.feed(chunk)
			if scan.pid != 0 {
				s.setPid(id, scan.pid)
				scan.pid = 0
			}
			if len(out) > 0 {
				pending = append(pending, out...)
			}
		case <-tick.C:
			flush()
		case <-markWait.C:
			if rest := scan.stop(); len(rest) > 0 {
				pending = append(pending, rest...)
				flush()
			}
		}
	}
}

func (s *Service) get(id string) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		return nil, apperr.New(apperr.TermClosed, "terminal session is closed")
	}
	return sess, nil
}

// Write sends keystrokes or pasted text to the shell.
func (s *Service) Write(id, data string) error {
	sess, err := s.get(id)
	if err != nil {
		return err
	}
	sess.writeMu.Lock()
	_, err = io.WriteString(sess.stdin, data)
	sess.writeMu.Unlock()
	if err != nil {
		return apperr.Wrap(apperr.TermClosed, "terminal session is closed", err)
	}
	return nil
}

// Resize tells the remote PTY the new window size.
func (s *Service) Resize(id string, cols, rows int) error {
	if err := checkSize(cols, rows); err != nil {
		return err
	}
	sess, err := s.get(id)
	if err != nil {
		return err
	}
	if err := sess.ctl.resize(cols, rows); err != nil {
		return apperr.Wrap(apperr.TermClosed, "terminal session is closed", err)
	}
	return nil
}

// Close ends the session; term:exit follows.
func (s *Service) Close(id string) error {
	sess, err := s.get(id)
	if err != nil {
		return err
	}
	sess.ctl.hangup()
	return nil
}

// CloseAll ends every session and waits for their goroutines.
func (s *Service) CloseAll() {
	s.mu.Lock()
	for _, sess := range s.sessions {
		sess.ctl.kill()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func checkSize(cols, rows int) error {
	if cols < 1 || cols > 1000 || rows < 1 || rows > 1000 {
		return apperr.New(apperr.InvalidInput, "terminal size out of range")
	}
	return nil
}

func exitCode(err error) int {
	var ee *ssh.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ee):
		return ee.ExitStatus()
	}
	return -1
}

func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate session id: %w", err)
	}
	return hex.EncodeToString(b), nil
}
