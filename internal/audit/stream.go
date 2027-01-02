package audit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
)

// Streamer is a Shell that can keep one command running and hand its output
// back while it runs. A collector needs that: it reads a reading every couple
// of seconds from a command that stays up, and Shell.Run would hold
// everything back until the command ended.
type Streamer interface {
	Shell
	Stream(ctx context.Context, line string, stdin []byte) (*Stream, error)
}

// Stream is a command that is still running: Read gives what it prints,
// Close ends it. The caller decides when — a cancelled context, a new
// collection pace, the last window that watched — so a Stream never guards a
// context of its own.
//
// A shell that knows how the command ended adds that with WithExit, so a
// caller that shows how its command ended gets that code; a watcher that only
// reads (Monitor) leaves it out.
type Stream struct {
	rc   io.ReadCloser
	stop func()
	exit func() (int, error)
	once sync.Once

	// Err keeps the end of what the command printed on its error stream,
	// which is usually the reason it printed nothing else ("sh: 1: …").
	// Read it after the stream ended.
	Err *Tail
	// Own keeps what the host's own program said about itself instead of
	// what the command said — wsl.exe's "wsl: " lines (wsl.SplitOwn). It is
	// nil when the host has no such thing, as an SSH server has not.
	Own *Tail

	// ended are what runs once the command ended and its exit code is known:
	// the command log, a password to wipe.
	mu       sync.Mutex
	ended    []func(code int, err error)
	waited   bool
	code     int
	werr     error
	waitOnce sync.Once
}

// NewStream is a stream over rc whose error output is kept in errTail; stop
// ends the command behind it. It is what a shell that is not an SSH session
// (wsl.exe) builds.
func NewStream(rc io.ReadCloser, errTail *Tail, stop func()) *Stream {
	return &Stream{rc: rc, stop: stop, Err: errTail}
}

// WithExit adds what waits for the command to end and answers its exit code.
// Without it, Wait answers -1 and says the shell cannot tell.
func (s *Stream) WithExit(wait func() (int, error)) *Stream {
	s.exit = wait
	return s
}

// WithOwn adds what the host's own program said about itself, kept apart from
// the command's error output. Call it before anyone reads Own.
func (s *Stream) WithOwn(own *Tail) *Stream {
	s.Own = own
	return s
}

// Read reads what the command printed.
func (s *Stream) Read(p []byte) (int, error) { return s.rc.Read(p) }

// Close ends the command and unblocks readers at once, without waiting for
// the far end: the command may be in a sleep, and a watcher must not. Calling
// it twice changes nothing.
func (s *Stream) Close() error {
	s.once.Do(func() {
		// Closing this side first frees whatever copies into it, so the
		// command's own output cannot hold a reader that stopped reading.
		s.rc.Close() //nolint:errcheck,gosec // closed either way
		s.stop()
	})
	return nil
}

// AfterEnd runs f once the command has ended and its exit code is known. F
// runs in Wait, so register it before the command ends; a stream nobody waits
// for never runs it.
func (s *Stream) AfterEnd(f func(code int, err error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.waited {
		// Nothing is left to wait for: say now rather than never.
		go f(s.code, s.werr)
		return
	}
	s.ended = append(s.ended, f)
}

// Wait waits for the command to end and answers its exit code, then runs what
// AfterEnd kept. A command Davish stopped itself (Close, or the end of its
// context) answers -1: a killed process has no exit code of its own. Wait may
// be called more than once; only the first waits.
func (s *Stream) Wait() (int, error) {
	s.waitOnce.Do(func() {
		if s.exit == nil {
			s.code, s.werr = -1, errors.New("this shell cannot tell how the command ended")
		} else {
			s.code, s.werr = s.exit()
		}
		s.mu.Lock()
		s.waited = true
		fs := s.ended
		s.ended = nil
		s.mu.Unlock()
		for _, f := range fs {
			f(s.code, s.werr)
		}
	})
	return s.code, s.werr
}

// Notes is what the host's own program said about itself, each message once,
// in the order it said them. Read it after the stream ended.
func (s *Stream) Notes() []string {
	if s.Own == nil {
		return nil
	}
	seen := map[string]bool{}
	var notes []string
	for _, line := range strings.Split(s.Own.Text(), "\n") {
		text := strings.TrimSpace(line)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		notes = append(notes, text)
	}
	return notes
}

// StreamErrBytes is how much of a command's error stream is kept: a reason,
// not a log. A panel that shows a change's error output gets these bytes as
// they were written (Tail.Text), so it is a screenful rather than a line.
const StreamErrBytes = 16 * 1024

// Tail keeps the last bytes written to it, so a command that prints for as
// long as it runs cannot grow the memory of a watcher, and the line that says
// what went wrong is still there at the end.
type Tail struct {
	mu  sync.Mutex
	buf []byte
	max int
}

// NewTail returns a tail of at most size bytes.
func NewTail(size int) *Tail { return &Tail{max: size} }

// Write keeps the end of p.
func (t *Tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

// String is what it kept, as one short line: an error text is a line or two,
// and it ends up in a message the user reads.
func (t *Tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return squash(t.buf)
}

// Text is what it kept, as it was written: the error stream's own end, lines
// and all, for a panel that shows it rather than a message that quotes it.
// Everything written is there while it fits; past that, the last bytes are,
// which is where a failing command says why.
func (t *Tail) Text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// squash makes an error stream fit one, short line for a message.
func squash(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

// Stream runs line on the server and hands back its output as it comes, so a
// collector reads a reading every couple of seconds from one shell instead of
// opening a session for each.
func (s sshShell) Stream(ctx context.Context, line string, stdin []byte) (*Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sess, err := s.client.NewSession()
	if err != nil {
		return nil, apperr.Session(err)
	}
	if stdin != nil {
		sess.Stdin = bytes.NewReader(stdin)
	}
	out, err := sess.StdoutPipe()
	if err != nil {
		sess.Close() //nolint:errcheck,gosec // nothing was started
		return nil, apperr.Wrap(apperr.ConnNotConnected, "could not read the command's output", err)
	}
	tail := NewTail(StreamErrBytes)
	sess.Stderr = tail
	if err := sess.Start(RemoteLine(line)); err != nil {
		sess.Close() //nolint:errcheck,gosec // nothing was started
		return nil, apperr.Wrap(apperr.ConnNotConnected, "could not start the command", err)
	}
	// The reader of this pipe is this side's, so Close frees it at once: a
	// watcher that stops must not wait for a command that is asleep.
	pr, pw := io.Pipe()
	copied := make(chan struct{})
	go func() {
		_, err := io.Copy(pw, out)
		pw.CloseWithError(err) //nolint:errcheck,gosec // nil unless the pipe broke
		close(copied)
	}()
	// The exit code is known once the output has ended: Wait must not run
	// beside a reader of the session's own pipe.
	exit := func() (int, error) {
		<-copied
		err := sess.Wait()
		var gone *ssh.ExitError
		switch {
		case err == nil:
			return 0, nil
		case errors.As(err, &gone):
			return gone.ExitStatus(), nil
		}
		return -1, apperr.Wrap(apperr.ConnNotConnected, "command did not finish", err)
	}
	return NewStream(pr, tail, func() {
		sess.Signal(ssh.SIGTERM) //nolint:errcheck,gosec // older sshd ignore it; a write to a closed channel ends it
		// Closing a session waits for the command on the server, so it goes
		// its own way rather than holding the watcher that stopped.
		go sess.Close() //nolint:errcheck,gosec // nobody waits for it
	}).WithExit(exit), nil
}
