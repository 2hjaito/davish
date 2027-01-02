// Package wsl runs command lines in a Windows Subsystem for Linux
// distribution on this computer, through wsl.exe.
//
// A distribution is a Linux system next door, not a host on the network: it
// has a shell and nothing else Davish needs. There is no sshd, so there is no
// SFTP (Files, the editor, transfers), no port forwarding or tunnel, and no
// PTY for a terminal. What works is what a command line can do, so every app
// built on internal/audit's Runner runs there unchanged.
//
// A line runs as
//
//	wsl.exe -d <distro> --exec sh -c <line>
//
// with the line as one argument, so nothing of it is read by a shell on the
// way, and the exit code and both streams come back through the process.
//
// Two parts of that are not cosmetic (#705):
//
//   - --exec (exec mode) is what keeps the line whole. Without it wsl.exe
//     joins the remaining command line and hands it to the user's default
//     shell as '$SHELL -c "<line>"' (see WslClient.cpp), so the line is
//     parsed twice and $m, $1 or $(awk …) inside it are expanded by that
//     first shell, with nothing set yet. In exec mode wsl.exe parses the
//     rest with CommandLineToArgvW (which Go's escaping feeds) and runs it
//     directly: our line reaches sh exactly as written.
//   - sh -c, never sh -l. A login shell reads /etc/profile and ~/.profile
//     before running anything, and whatever they print — a motd, a greeting
//     from a distribution, a message from a broken profile.d script — goes
//     to the same stdout the command's own records come back on, in front
//     of the first NUL-terminated record and glued to it. The folders a
//     profile would add to PATH come from audit.WithPath instead.
//
// wsl.exe also writes about itself — most often that a localhost proxy is
// configured on this computer and cannot be mirrored into a NAT-mode
// distribution — on the same error stream as the command. Those lines, which
// start with "wsl:", go to Result.Notes instead of Result.Stderr (SplitOwn):
// they are about this computer, and beside a command's own error they read as
// its cause.
package wsl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// exe is the program that reaches a distribution. It lives in System32 and
// resolves through PATH like any other program.
const exe = "wsl.exe"

// Env makes wsl.exe print UTF-8 instead of UTF-16LE. It is set for the list
// and for the commands: the list is read here, and a command's own error
// text is passed on to the user as it came.
const Env = "WSL_UTF8=1"

// Available reports whether this computer can run wsl.exe at all. Only
// Windows can: elsewhere a WSL server is a saved record with nothing behind
// it.
func Available() bool { return runtime.GOOS == "windows" }

// List returns the names of the installed distributions, as wsl.exe -l -q
// prints them. Sorted, without duplicates, so a dropdown does not move
// between visits.
func List(ctx context.Context) ([]string, error) {
	return listWith(ctx, Available(), execRunner)
}

// listWith is List with the platform and the process opened to a test.
func listWith(ctx context.Context, able bool, run Runner) ([]string, error) {
	if !able {
		return nil, apperr.New(apperr.WSLUnavailable, "WSL needs Windows, and this is "+runtime.GOOS)
	}
	out, errOut, code, err := run(ctx, []string{"-l", "-q"}, nil)
	if err != nil {
		return nil, apperr.Wrap(apperr.WSLUnavailable, "wsl.exe could not run", err)
	}
	names := parseList(out)
	if code != 0 && len(names) == 0 {
		// WSL is not installed or enabled, or no distribution is: wsl.exe
		// says which on its own error stream.
		return nil, apperr.Wrap(apperr.WSLUnavailable, "wsl.exe listed no distribution: "+oneLine(errOut), fmt.Errorf("exit code %d", code))
	}
	return names, nil
}

// parseList reads the output of wsl.exe -l -q. Names arrive one per line,
// already without bullets; a build that ignores WSL_UTF8 answers in UTF-16LE,
// whose NUL bytes are dropped so the ASCII names survive.
func parseList(out []byte) []string {
	seen := map[string]bool{}
	var names []string
	for _, line := range strings.Split(string(bytes.ReplaceAll(out, []byte{0}, nil)), "\n") {
		name := strings.TrimSpace(strings.Trim(strings.TrimSpace(line), "\ufeff"))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Shell runs command lines in one distribution.
type Shell struct {
	distro string
	run    Runner
	// stream starts a long-running command with its output on a pipe; nil
	// uses execStream. A test sets it, since no test on Linux has wsl.exe.
	stream StreamFunc
	// able is whether this computer can run wsl.exe; NewShell asks, and a
	// test sets it, since no test on Linux has one.
	able bool
}

// NewShell returns the shell of distro. It runs nothing until it is asked
// to; List says which distributions exist.
func NewShell(distro string) *Shell {
	return &Shell{distro: distro, run: execRunner, stream: execStream, able: Available()}
}

// Distro is the distribution the shell runs in.
func (s *Shell) Distro() string { return s.distro }

// Run runs line in the distribution as a non-login `sh -c`, the same shell
// an SSH server gets, so the line sees the PATH audit.WithPath builds rather
// than one from a profile that would also print to the command's output. A
// non-zero exit is in Result.Exit; the error is set only when the command
// could not run or finish. Ending ctx ends wsl.exe, and the distribution's
// own process with it where WSL passes the termination on.
func (s *Shell) Run(ctx context.Context, line string, stdin []byte) (audit.Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, audit.DefaultTimeout)
		defer cancel()
	}
	if !s.able {
		return audit.Result{}, apperr.New(apperr.WSLUnavailable, "WSL needs Windows, and this is "+runtime.GOOS)
	}
	out, errOut, code, err := s.run(ctx, s.args(line), stdin)
	// wsl.exe writes about itself on the same error stream as the command,
	// marked "wsl: "; it is not the command's failure, so it goes to Notes
	// instead of Stderr (SplitOwn).
	kept, own := SplitOwn(errOut)
	res := audit.Result{Stdout: out, Stderr: kept, Exit: code, Notes: own}
	switch {
	// The context first: a wsl.exe killed at the deadline exits with a
	// signal, which execRunner reports as exit -1 and no error, so what came
	// back before the kill is kept and the timeout is still named.
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return res, apperr.Wrap(apperr.CmdTimeout, "the distribution did not finish the command in time", ctx.Err())
	case ctx.Err() != nil:
		return res, ctx.Err()
	case err != nil:
		return res, apperr.Wrap(apperr.CmdFailed, "wsl.exe did not finish the command", err)
	}
	return res, nil
}

// Stream runs line in the distribution and hands its output back as it comes,
// which is how Monitor reads a reading every couple of seconds from one
// command that stays up, the same way it does on a server. The line is passed
// exactly as Run passes it, so the PATH a command sees is the same either way.
//
// Close ends wsl.exe at once. What wsl.exe started in the distribution ends
// with it at its next write: nothing reads the pipe any more, and a write to
// a closed pipe ends a non-interactive sh. A command that prints nothing at
// all could outlive its wsl.exe, which is the same limit an SSH session has
// without a PTY. Wait answers wsl.exe's own exit code, -1 when it was killed.
func (s *Shell) Stream(ctx context.Context, line string, stdin []byte) (*audit.Stream, error) {
	if !s.able {
		return nil, apperr.New(apperr.WSLUnavailable, "WSL needs Windows, and this is "+runtime.GOOS)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The stream gets a context of its own, so Close ends wsl.exe without
	// ending whatever else the caller's context covers.
	ctx, cancel := context.WithCancel(ctx)
	tail := audit.NewTail(audit.StreamErrBytes)
	own := audit.NewTail(audit.StreamErrBytes)
	// wsl.exe's own lines go to own, not beside the command's errors, the
	// same way Run splits them (SplitOwn).
	errOut := audit.NewSplit(isOwn, tail, own)
	start := s.stream
	if start == nil {
		start = execStream
	}
	out, wait, err := start(ctx, s.args(line), stdin, errOut)
	if err != nil {
		cancel()
		return nil, apperr.Wrap(apperr.CmdFailed, "wsl.exe did not start the command", err)
	}
	// Reaped whatever happens, so a command that ends by itself does not
	// leave a process behind; Close ends the other one. The code is kept and
	// said once, whoever asks first.
	code := make(chan int, 1)
	go func() { code <- wait() }()
	exit := func() (int, error) {
		// Flushed first: a last error line without a newline belongs to the
		// command, not to nobody.
		errOut.Flush() //nolint:errcheck,gosec // the writers are tails, which never fail
		return <-code, nil
	}
	return audit.NewStream(out, tail, cancel).WithExit(exit).WithOwn(own), nil
}

// args is the command line that runs line in the distribution (see the
// package comment for why exec mode and a non-login sh).
func (s *Shell) args(line string) []string {
	return []string{"-d", s.distro, "--exec", "sh", "-c", audit.WithPath(line)}
}

// StreamFunc starts a command in the distribution with its output on a pipe
// and its error stream going to errOut, and says how to wait for it: the real
// wsl.exe here, a stand-in in tests, since no test on Linux has wsl.exe. The
// process ends with ctx.
type StreamFunc func(ctx context.Context, args []string, stdin []byte, errOut io.Writer) (out io.ReadCloser, wait func() int, err error)

// execStream starts wsl.exe with its output on a pipe instead of in a buffer.
// The command is reaped as it ends, and the reader gets EOF then, never
// before: the copier is finished by the time Wait returns.
func execStream(ctx context.Context, args []string, stdin []byte, errOut io.Writer) (io.ReadCloser, func() int, error) {
	cmd := exec.CommandContext(ctx, exe, args...) //nolint:gosec // a constant program, and a distribution name already checked by store.ValidWSLDistro
	cmd.Env = append(os.Environ(), Env)
	hide(cmd)
	// A killed wsl.exe can hold its pipes through the child it started; do
	// not wait on them past this, or a timeout would never return.
	cmd.WaitDelay = 5 * time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	cmd.Stderr = errOut
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	if err := cmd.Start(); err != nil {
		pw.Close() //nolint:errcheck,gosec // nothing was started
		return nil, nil, err
	}
	code := make(chan int, 1)
	go func() {
		err := cmd.Wait()
		// The reader's EOF: the command is done, and its exit code says how.
		pw.CloseWithError(err) //nolint:errcheck,gosec // EOF, or why it broke
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			code <- exit.ExitCode()
		case err != nil:
			code <- -1
		default:
			code <- 0
		}
	}()
	return pr, func() int { return <-code }, nil
}

// Runner runs wsl.exe and reports what it printed and how it exited: the
// real process here, a fake in tests, since no test on Linux has wsl.exe.
type Runner func(ctx context.Context, args []string, stdin []byte) (stdout, stderr []byte, code int, err error)

// execRunner starts wsl.exe with the caller's environment plus WSL_UTF8.
func execRunner(ctx context.Context, args []string, stdin []byte) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, exe, args...) //nolint:gosec // a constant program, and a distribution name already checked by store.ValidWSLDistro
	cmd.Env = append(os.Environ(), Env)
	hide(cmd)
	// A killed wsl.exe can hold its pipes through the child it started; do
	// not wait on them past this, or a timeout would never return.
	cmd.WaitDelay = 5 * time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
		err = nil // the command ran: its exit code says how it went
	}
	if err != nil {
		return out.Bytes(), errOut.Bytes(), -1, err
	}
	return out.Bytes(), errOut.Bytes(), code, nil
}

// oneLine makes an error stream fit one, short line for a message.
func oneLine(b []byte) string {
	s := strings.Join(strings.Fields(string(b)), " ")
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	if s == "" {
		return "no reason given"
	}
	return s
}
