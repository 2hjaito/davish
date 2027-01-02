package wsl

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// call is what a fake wsl.exe was asked to do.
type call struct {
	args  []string
	stdin []byte
}

// fake is a wsl.exe that does not exist: it records its calls and answers
// with what the test decides.
type fake struct {
	mu    sync.Mutex
	calls []call
	out   []byte
	err   []byte
	code  int
	err2  error
	block bool
}

func (f *fake) runner() Runner {
	return func(ctx context.Context, args []string, stdin []byte) ([]byte, []byte, int, error) {
		f.mu.Lock()
		f.calls = append(f.calls, call{args: args, stdin: stdin})
		f.mu.Unlock()
		if f.block {
			<-ctx.Done()
			return nil, nil, -1, ctx.Err()
		}
		return f.out, f.err, f.code, f.err2
	}
}

func newTestShell(distro string, f *fake) *Shell {
	return &Shell{distro: distro, run: f.runner(), able: true}
}

func TestListReadsOneNamePerLine(t *testing.T) {
	f := &fake{out: []byte("Ubuntu-22.04\r\nDebian\r\n\r\nUbuntu-22.04\r\n")}
	got, err := listWith(context.Background(), true, f.runner())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Debian", "Ubuntu-22.04"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("List() = %v, want %v", got, want)
	}
	if len(f.calls) != 1 || strings.Join(f.calls[0].args, " ") != "-l -q" {
		t.Errorf("asked wsl.exe %v, want -l -q", f.calls)
	}
}

// A build that ignores WSL_UTF8 answers in UTF-16LE: the NUL bytes are
// dropped, and the names still read.
func TestListReadsUTF16Output(t *testing.T) {
	var out []byte
	for _, r := range "Ubuntu\nDebian\n" {
		out = append(out, byte(r), 0) //nolint:gosec // ASCII names, one UTF-16LE unit each
	}
	got, err := listWith(context.Background(), true, (&fake{out: out}).runner())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "Debian" || got[1] != "Ubuntu" {
		t.Errorf("List() = %q, want [Debian Ubuntu]", got)
	}
}

func TestListWithoutWSL(t *testing.T) {
	f := &fake{err: []byte("Windows Subsystem for Linux has no installed distributions."), code: 1}
	_, err := listWith(context.Background(), true, f.runner())
	if code := codeOf(err); code != apperr.WSLUnavailable {
		t.Errorf("err = %v (code %q), want WSL_UNAVAILABLE", err, code)
	}
	// Not Windows at all: nothing to ask, and the same answer.
	if _, err := listWith(context.Background(), false, f.runner()); codeOf(err) != apperr.WSLUnavailable {
		t.Errorf("err = %v; want WSL_UNAVAILABLE", err)
	}
}

func TestRunPassesTheLineAsOneArgument(t *testing.T) {
	f := &fake{out: []byte("ok\n"), code: 3}
	sh := newTestShell("Ubuntu-22.04", f)
	line := `echo "$HOME" | grep -q 'x y' && ls *.txt 2>/dev/null; rm -f -- 'a b'`
	res, err := sh.Run(context.Background(), line, []byte("input\n"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Exit != 3 || string(res.Stdout) != "ok\n" {
		t.Errorf("res = %+v; want exit 3 and the output", res)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(f.calls))
	}
	// Exec mode and a non-login sh: without --exec wsl.exe would hand the
	// line to the default shell as '$SHELL -c "<line>"' and expand $HOME,
	// $1 and $(…) in it itself (#705).
	want := []string{"-d", "Ubuntu-22.04", "--exec", "sh", "-c", audit.WithPath(line)}
	got := f.calls[0].args
	if len(got) != len(want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("args[%d] = %q, want %q (args %q)", i, got[i], want[i], got)
		}
	}
	if string(f.calls[0].stdin) != "input\n" {
		t.Errorf("stdin = %q, want the caller's", f.calls[0].stdin)
	}
}

// A line goes to sh as a script, never as something a login shell is asked
// to read: -lc would run /etc/profile and ~/.profile first, and their output
// would arrive in front of the command's own records (#705).
func TestRunUsesANonLoginShell(t *testing.T) {
	f := &fake{}
	line := `printf '%s\0' --df--; df -kP -- /`
	if _, err := newTestShell("Debian", f).Run(context.Background(), line, nil); err != nil {
		t.Fatal(err)
	}
	args := f.calls[0].args
	for _, a := range args {
		if a == "-lc" || a == "-l" || a == "--" {
			t.Fatalf("args = %q; a login shell or the non-exec-mode separator leaked in", args)
		}
	}
	// The line is one argument, quotes and all, and it is what sh -c runs.
	if args[len(args)-1] != audit.WithPath(line) {
		t.Errorf("script = %q, want the line with the PATH setup", args[len(args)-1])
	}
	if !strings.Contains(args[len(args)-1], "/usr/local/bin") {
		t.Errorf("script = %q; a profile no longer builds PATH, so the setup must", args[len(args)-1])
	}
}

func TestRunReportsStderrAndExit(t *testing.T) {
	f := &fake{err: []byte("sh: 1: systemctl: not found\n"), code: 127}
	res, err := newTestShell("Debian", f).Run(context.Background(), "systemctl status", nil)
	if err != nil {
		t.Fatalf("a non-zero exit is not an error: %v", err)
	}
	if res.Exit != 127 || !strings.Contains(string(res.Stderr), "not found") {
		t.Errorf("res = %+v; want exit 127 and the error text", res)
	}
}

func TestRunTimeout(t *testing.T) {
	f := &fake{block: true}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := newTestShell("Ubuntu", f).Run(ctx, "sleep 60", nil)
	if code := codeOf(err); code != apperr.CmdTimeout {
		t.Errorf("err = %v (code %q), want CMD_TIMEOUT", err, code)
	}
}

// A command killed at the deadline is not a command that printed nothing:
// what reached the pipes before the kill comes back with the timeout, and a
// half-written record is the parser's problem, not a reason to throw the
// rest away (#705).
func TestRunTimeoutKeepsWhatWasPrinted(t *testing.T) {
	partial := func(ctx context.Context, _ []string, _ []byte) ([]byte, []byte, int, error) {
		<-ctx.Done()
		// What wsl.exe left in the pipe: two whole records, the third cut.
		return []byte("as:user\x00--df--\x00Filesystem 1024-blocks"), []byte("wsl: terminated"), -1, ctx.Err()
	}
	sh := &Shell{distro: "Ubuntu", run: partial, able: true}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	res, err := sh.Run(ctx, "du -x /", nil)
	if code := codeOf(err); code != apperr.CmdTimeout {
		t.Fatalf("err = %v (code %q), want CMD_TIMEOUT", err, code)
	}
	if string(res.Stdout) != "as:user\x00--df--\x00Filesystem 1024-blocks" {
		t.Errorf("stdout = %q; want what arrived before the deadline", res.Stdout)
	}
	// wsl.exe's own words are kept too, where it said them: they are its note
	// about the kill, not the command's error (SplitOwn).
	if string(res.Stderr) != "" {
		t.Errorf("stderr = %q; want nothing from the command itself", res.Stderr)
	}
	if len(res.Notes) != 1 || res.Notes[0] != "wsl: terminated" {
		t.Errorf("notes = %q; want wsl.exe's own words", res.Notes)
	}
}

func TestRunWhenWSLIsMissing(t *testing.T) {
	f := &fake{err2: errors.New("wsl.exe not found")}
	sh := &Shell{distro: "Ubuntu", run: f.runner(), able: false}
	if _, err := sh.Run(context.Background(), "true", nil); codeOf(err) != apperr.WSLUnavailable {
		t.Errorf("err = %v; want WSL_UNAVAILABLE", err)
	}
	sh.able = true
	if _, err := sh.Run(context.Background(), "true", nil); codeOf(err) != apperr.CmdFailed {
		t.Errorf("err = %v; want CMD_FAILED", err)
	}
}

func TestShellIsAnAuditShell(_ *testing.T) {
	// The seam the rest of the app uses: wsl.Shell is what audit.Runner runs
	// its commands on.
	var _ audit.Shell = NewShell("Ubuntu")
}

func codeOf(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}
