package term

import (
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

)

// A tab's shell prints its process ID once, before its first prompt, in an
// OSC sequence of its own (7762, beside the deploy marks of 7761) that the
// terminal swallows. With that ID the tab can be asked whether its shell is
// still the program in front of the terminal, which is what makes a tab safe
// to type into again (issue #670).
//
// The mark is printed by the command the session starts, so its PID is the
// one that survives any exec: "printf …$$; exec bash" keeps the same process.
const (
	pidMarkStart = "\x1b]7762;pid="
	pidMarkEnd   = "\a"
)

// pidMarkCommand prints the mark; $$$$ is the shell's own PID, and the quotes
// keep it one POSIX printf.
const pidMarkCommand = `printf '\033]7762;pid=%d\007' $$`

// pidScan takes the mark out of the first output of a session and keeps the
// number. Until it has seen the mark (or given up on it) it holds the bytes,
// so that no half a sequence reaches the terminal.
type pidScan struct {
	buf  []byte
	done bool
	pid  int
}

// pidScanLimit is how much output is held while looking for the mark. The
// shell prints it before anything else; a login shell that never does (a
// banner, another shell) is not held for long.
const pidScanLimit = 512

// feed returns the bytes to pass on (nil while the mark is still possible)
// and sets pid once it has been read.
func (p *pidScan) feed(chunk []byte) []byte {
	if p.done {
		return chunk
	}
	p.buf = append(p.buf, chunk...)
	head := string(p.buf)
	i := strings.Index(head, pidMarkStart)
	if i < 0 {
		if len(p.buf) > pidScanLimit {
			p.done = true
			out := p.buf
			p.buf = nil
			return out
		}
		return nil
	}
	j := strings.Index(head[i:], pidMarkEnd)
	if j < 0 {
		if len(p.buf) > pidScanLimit {
			p.done = true
			out := p.buf
			p.buf = nil
			return out
		}
		return nil
	}
	if n, err := strconv.Atoi(strings.TrimSpace(head[i+len(pidMarkStart) : i+j])); err == nil && n > 0 {
		p.pid = n
	}
	cut := i + j + len(pidMarkEnd)
	rest := make([]byte, 0, len(p.buf))
	rest = append(rest, p.buf[:i]...)
	if cut < len(p.buf) {
		rest = append(rest, p.buf[cut:]...)
	}
	p.buf = nil
	p.done = true
	return rest
}

// stop gives up on the mark and hands back what was held, so that a shell
// which never prints one (fish, csh, a banner first) still shows its prompt.
func (p *pidScan) stop() []byte {
	if p.done {
		return nil
	}
	p.done = true
	out := p.buf
	p.buf = nil
	return out
}

// pidMarkWait is how long a shell's first output is held while the mark is
// possible. The mark comes before the prompt, on the first read.
const pidMarkWait = 400 * time.Millisecond

// setPid records the shell's PID for a session, if it still exists.
func (s *Service) setPid(id string, pid int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.sessions[id]; sess != nil {
		sess.pid = pid
	}
}

// localPid is the shell's PID on this computer, when the platform knows it.
func localPid(p localProc) int {
	if lp, ok := p.(interface{ pid() int }); ok {
		return lp.pid()
	}
	return 0
}

// ShellAtPrompt reports whether the session's shell is the program in front of
// its terminal: its process group is the terminal's foreground group
// (`ps -o pgid,tpgid`, as a person would check). A shell that is not, or whose
// ID is unknown, is false: the caller then opens a new tab rather than typing
// into a tab that runs vim, a REPL or an ssh session of its own.
func (s *Service) ShellAtPrompt(id string) (bool, error) {
	sess, err := s.get(id)
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	pid, serverID := sess.pid, sess.serverID
	s.mu.Unlock()
	if pid == 0 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out []byte
	if serverID == "" {
		out, err = localPS(ctx, pid)
	} else {
		out, err = serverPS(ctx, s, serverID, pid)
	}
	if err != nil {
		return false, err
	}
	return foregroundIsShell(out), nil
}

// foregroundIsShell reads "pgid tpgid" and answers whether they are the same
// process group. Anything else — one number, none, a sentence — is false.
func foregroundIsShell(out []byte) bool {
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return false
	}
	pgid, err1 := strconv.Atoi(fields[0])
	tpgid, err2 := strconv.Atoi(fields[1])
	if err1 != nil || err2 != nil || pgid <= 0 || tpgid <= 0 {
		return false
	}
	return pgid == tpgid
}

// localPS asks this computer about a shell of this computer.
func localPS(ctx context.Context, pid int) ([]byte, error) {
	if runtime.GOOS == "windows" {
		return nil, nil
	}
	return exec.CommandContext(ctx, "ps", "-o", "pgid=,tpgid=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // a number
}

// serverPS asks the server over the connection the shell already runs on.
func serverPS(ctx context.Context, s *Service, serverID string, pid int) ([]byte, error) {
	client, err := s.clients.Client(serverID)
	if err != nil {
		return nil, err
	}
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	defer sess.Close() //nolint:errcheck // a probe
	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := sess.Output("ps -o pgid=,tpgid= -p " + strconv.Itoa(pid))
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		return r.out, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
