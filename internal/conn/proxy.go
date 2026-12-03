// ssh's ProxyCommand: the transport of an SSH connection carried by a
// command's stdin and stdout instead of a TCP socket. This is what reaches
// servers hidden behind a WebSocket relay, an HTTP tunnel or a host an ssh
// client cannot route to directly.

package conn

import (
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/store"
)

// safeProxyValue tells whether a host, login or port may be put into a shell
// command as it is: letters, digits and . _ : @ - only. store.validate already
// holds the host and login to a hostname or IP and a plain login, but this is
// the place that builds the shell line, so it does not rely on that: OpenSSH
// had to add the same check (CVE-2023-51385).
func safeProxyValue(v string) bool {
	if v == "" {
		return false
	}
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == ':', r == '@', r == '-':
		default:
			return false
		}
	}
	return true
}

// expandProxyTokens applies the substitution OpenSSH does on a ProxyCommand:
// %h and %n are the host, %r the login, %p the port and %% a literal percent.
// A token this build cannot compute yet is left as typed: the command then
// fails in the user's own shell, visibly, instead of connecting elsewhere.
// It refuses a host or login that is not safe to put in a shell command.
func expandProxyTokens(cmd string, srv store.Server) (string, error) {
	var b strings.Builder
	put := func(v string) error {
		if !safeProxyValue(v) {
			return apperr.New(apperr.InvalidInput, "the host or login has a character that is not safe in a proxy command")
		}
		b.WriteString(v)
		return nil
	}
	for i := 0; i < len(cmd); i++ {
		if cmd[i] != '%' || i+1 >= len(cmd) {
			b.WriteByte(cmd[i])
			continue
		}
		i++
		var err error
		switch cmd[i] {
		case '%':
			b.WriteByte('%')
		case 'h', 'n':
			err = put(srv.Host)
		case 'r':
			err = put(srv.User)
		case 'p':
			err = put(strconv.Itoa(srv.Port))
		default:
			b.WriteByte('%')
			b.WriteByte(cmd[i])
		}
		if err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

// ProxyPlan is what a server's proxy command will run, for the user to
// confirm before it does (ADR 0031).
type ProxyPlan struct {
	// Command is the line the shell gets, tokens expanded.
	Command string `json:"command"`
	// Hash is store.ProxyHash of the command as stored: what a confirmation
	// covers, so a command that changed afterwards is asked about again.
	Hash string `json:"hash"`
}

// PlanProxy works out what srv's proxy command runs.
func PlanProxy(srv store.Server) (ProxyPlan, error) {
	line, err := expandProxyTokens(srv.ProxyCommand, srv)
	if err != nil {
		return ProxyPlan{}, err
	}
	return ProxyPlan{Command: line, Hash: store.ProxyHash(srv.ProxyCommand)}, nil
}

// ProxyConfirmed tells whether srv may run its proxy command: it has none,
// or the user typed or confirmed this very command.
func ProxyConfirmed(srv store.Server) bool {
	return srv.ProxyCommand == "" || srv.ProxyTrust == store.ProxyHash(srv.ProxyCommand)
}

// killProxyGroup is killGroup; tests replace it to see when it is called.
var killProxyGroup = killGroup

// proxyError is a handshake error with what the proxy command said about its
// own death. The text is for the person looking at the error dialog; a proxy
// may print an access token or a login URL there, so the log gets err alone
// (see forLog).
type proxyError struct {
	err error
	why string
}

func (e *proxyError) Error() string { return e.err.Error() + " (" + e.why + ")" }
func (e *proxyError) Unwrap() error { return e.err }

// forLog is text, which describes err, without what a proxy command printed.
// The dialog and "Copy report" get the whole text; the log, which people send
// for support, gets this.
func forLog(err error, text string) string {
	var pe *proxyError
	if errors.As(err, &pe) {
		return strings.ReplaceAll(text, " ("+pe.why+")", "")
	}
	return text
}

// maxStderr keeps a proxy's dying words small; tunnel clients rarely say
// more than a line before exiting, and nothing is ever read after that.
const maxStderr = 2048

// dialProxy starts srv's ProxyCommand and returns its stdin/stdout as a
// connection, ready for the SSH handshake. The command runs unconfined and
// as the user, exactly as ssh would run it from ~/.ssh/config. The process
// lives until Close, which is how the handshake timeout and every
// reconnect end a tunnel nobody needs any more.
func dialProxy(srv store.Server) (*proxyConn, error) {
	// Never run a command the user has not typed or confirmed (ADR 0031),
	// whoever calls this.
	if !ProxyConfirmed(srv) {
		return nil, apperr.New(apperr.ConnProxyUnconfirmed, "the proxy command has not been confirmed")
	}
	line, err := expandProxyTokens(srv.ProxyCommand, srv)
	if err != nil {
		return nil, err
	}
	name, flag := proxyShell()
	cmd := exec.Command(name, flag, line) //nolint:gosec // the user's own or confirmed ProxyCommand, as ssh runs it
	pc := &proxyConn{target: net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port)), done: make(chan struct{})}

	// Handled pipes, not StdinPipe/StdoutPipe: those are closed by Wait,
	// racing the reads of a proxy that is still alive.
	inR, inW, err := os.Pipe() // we write to inW, the command reads inR
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe() // the command writes outW, we read outR
	if err != nil {
		inR.Close() //nolint:errcheck,gosec // already failing
		inW.Close() //nolint:errcheck,gosec // already failing
		return nil, err
	}
	cmd.Stdin, cmd.Stdout = inR, outW
	detach(cmd)
	// Wait also waits for stderr to be copied, which a program the shell left
	// running keeps open; do not wait for that for ever.
	cmd.WaitDelay = 2 * time.Second
	pc.cmd, pc.w, pc.r, pc.errs = cmd, inW, outR, &stderrBuffer{}
	cmd.Stderr = pc.errs
	if err := cmd.Start(); err != nil {
		inR.Close()  //nolint:errcheck,gosec // already failing
		inW.Close()  //nolint:errcheck,gosec // already failing
		outR.Close() //nolint:errcheck,gosec // already failing
		outW.Close() //nolint:errcheck,gosec // already failing
		return nil, err
	}
	// The command has its own copies of these two ends. Ours must go, or the
	// proxy's death never reaches the reader as EOF (we would be holding the
	// write end of its stdout) and each connection would leak two descriptors.
	inR.Close()  //nolint:errcheck,gosec // the child's end
	outW.Close() //nolint:errcheck,gosec // the child's end
	go pc.wait()
	return pc, nil
}

// proxyConn adapts a living ProxyCommand process to net.Conn, the shape the
// SSH handshake needs.
type proxyConn struct {
	cmd       *exec.Cmd
	target    string   // the server's host:port, what the library reports it as
	w         *os.File // to the process's stdin
	r         *os.File // from the process's stdout
	closeOnce sync.Once

	// mu guards exited and waitErr.
	mu      sync.Mutex
	exited  bool
	waitErr error
	// groupGone: no process is left in the command's group; never signal it.
	groupGone bool
	// done is closed once the shell has been reaped and exited is set.
	done chan struct{}
	errs *stderrBuffer
}

// wait runs in its own goroutine: it reaps the process and remembers how it
// ended, so a command that dies before the handshake can say why.
func (pc *proxyConn) wait() {
	err := pc.cmd.Wait()
	pc.mu.Lock()
	pc.exited, pc.waitErr = true, err
	// The shell is reaped, so its number is free unless something it started
	// still runs in its group. Decided here, a moment after the reaping, and
	// not in Close, which may come much later (see groupEmpty).
	pc.groupGone = groupEmpty(pc.cmd)
	pc.mu.Unlock()
	close(pc.done)
}

// explainAfter is explain for a handshake that failed with err. When the
// connection ended, the proxy has most likely just exited and wait has not
// recorded it yet, so it gets a moment to. The handshake sees that end as
// EOF when it reads first, or as a broken pipe when it writes its version
// first: which one comes first is a race, and missing the second left the
// error without the proxy's words. Any other error means the proxy is
// alive and has nothing to say, and nothing is waited for.
func (pc *proxyConn) explainAfter(err error) string {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || pipeGone(err) {
		select {
		case <-pc.done:
		case <-time.After(time.Second):
		}
	}
	return pc.explain()
}

// explain reports why a proxy that exited before answering cannot; a
// process that is still running has nothing to say.
func (pc *proxyConn) explain() string {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	if !pc.exited {
		return ""
	}
	if said := pc.errs.String(); said != "" {
		return "the proxy command said on stderr: " + said
	}
	var exit *exec.ExitError
	switch {
	case errors.As(pc.waitErr, &exit):
		return "the proxy command exited with " + exit.String()
	case pc.waitErr != nil:
		return "the proxy command could not run: " + pc.waitErr.Error()
	}
	return "the proxy command exited before the server answered"
}

func (pc *proxyConn) Read(b []byte) (int, error)  { return pc.r.Read(b) }
func (pc *proxyConn) Write(b []byte) (int, error) { return pc.w.Write(b) }

// Close ends the process and both pipes. Closing stdin first lets a proxy
// that follows ssh's convention (exit on EOF) finish writing; the kill
// then collects one that ignored it, with everything the shell started.
func (pc *proxyConn) Close() error {
	pc.closeOnce.Do(func() {
		pc.w.Close() //nolint:errcheck,gosec // the only writer
		pc.r.Close() //nolint:errcheck,gosec // the only reader
		pc.mu.Lock()
		if !pc.groupGone {
			killProxyGroup(pc.cmd)
		}
		pc.mu.Unlock()
		// Go knows whether the shell was reaped, so this one cannot hit a
		// number that was given to someone else.
		pc.cmd.Process.Kill() //nolint:errcheck,gosec // ErrProcessDone is fine
	})
	return nil
}

// RemoteAddr reports the server's host:port — what the known-hosts check
// matches on — and LocalAddr says how the machine really talks: through the
// proxy, not through the network address it stands for.
func (pc *proxyConn) RemoteAddr() net.Addr { return proxyAddr{pc.target} }
func (pc *proxyConn) LocalAddr() net.Addr  { return proxyAddr{"proxy command"} }

// The SSH handshake does not use deadlines: its timeouts come from the
// manager, which closes the whole connection instead.
func (pc *proxyConn) SetDeadline(_ time.Time) error      { return nil }
func (pc *proxyConn) SetReadDeadline(_ time.Time) error  { return nil }
func (pc *proxyConn) SetWriteDeadline(_ time.Time) error { return nil }

// proxyAddr is the network the proxy connection claims: "proxy", with the
// address itself naming what it stands for.
type proxyAddr struct{ addr string }

func (proxyAddr) Network() string  { return "proxy" }
func (a proxyAddr) String() string { return a.addr }

// stderrBuffer keeps a proxy's last words for the connection error, but
// caps them, so a chatty proxy cannot outgrow its welcome.
type stderrBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *stderrBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := maxStderr - len(b.buf); room > 0 {
		b.buf = append(b.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (b *stderrBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.buf))
}

// the handshake takes a net.Conn; prove the adapter is one.
var _ net.Conn = (*proxyConn)(nil)
