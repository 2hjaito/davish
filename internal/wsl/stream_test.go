package wsl

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// localStream is a StreamFunc that runs the command on this machine with sh
// instead of in a distribution: what a test has, since no test on Linux has
// wsl.exe. It records the arguments wsl.exe would have been given.
type localStream struct {
	mu    sync.Mutex
	args  [][]string
	stdin [][]byte
	// script, when set, is run instead of the line wsl.exe would run: it is
	// how a test gives the command a behaviour of its own.
	script string
}

func (l *localStream) fn() StreamFunc {
	return func(ctx context.Context, args []string, stdin []byte, errOut io.Writer) (io.ReadCloser, func() int, error) {
		l.mu.Lock()
		l.args = append(l.args, args)
		l.stdin = append(l.stdin, stdin)
		script := l.script
		l.mu.Unlock()
		if script == "" {
			script = args[len(args)-1]
		}
		ctx, cancel := context.WithCancel(ctx)
		cmd := exec.CommandContext(ctx, "sh", "-c", script) //nolint:gosec // the script comes from the test
		if stdin != nil {
			cmd.Stdin = bytes.NewReader(stdin)
		}
		cmd.Stderr = errOut
		pr, pw := io.Pipe()
		cmd.Stdout = pw
		if err := cmd.Start(); err != nil {
			cancel()
			return nil, nil, err
		}
		code := make(chan int, 1)
		go func() {
			err := cmd.Wait()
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
		// The context ends the process, as it does for wsl.exe.
		return pr, func() int {
			select {
			case c := <-code:
				return c
			case <-time.After(10 * time.Second):
				cancel()
				return <-code
			}
		}, nil
	}
}

// A stream is given the line Run would be given, in exec mode and as one
// argument, with the script on stdin: a collector has to run what a command
// runs, or the PATH it sees would differ between the two.
func TestStreamPassesTheSameLineAsRun(t *testing.T) {
	needSh(t)
	l := &localStream{}
	sh := testShell("Ubuntu-22.04")
	sh.stream = l.fn()
	line := `printf '%s\0' --a--; df -kP -- /`
	st, err := sh.Stream(context.Background(), line, []byte("script\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // closed either way

	l.mu.Lock()
	args, stdin := l.args[0], l.stdin[0]
	l.mu.Unlock()
	want := []string{"-d", "Ubuntu-22.04", "--exec", "sh", "-c", audit.WithPath(line)}
	if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", args, want)
	}
	if string(stdin) != "script\n" {
		t.Errorf("stdin = %q, want the caller's", stdin)
	}
}

// The collector prints as it goes: what it read must arrive before it ends,
// or a reading would only show up once the command it runs is over.
func TestStreamReadsWhileTheCommandRuns(t *testing.T) {
	needSh(t)
	sh := testShell("Ubuntu")
	sh.stream = (&localStream{script: `echo first; sleep 5; echo second`}).fn()
	st, err := sh.Stream(context.Background(), "sh -s", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // closed either way

	got := make(chan string, 1)
	go func() {
		buf := make([]byte, 64)
		n, _ := st.Read(buf)
		got <- string(buf[:n])
	}()
	select {
	case s := <-got:
		if !strings.Contains(s, "first") {
			t.Errorf("read %q, want the first line", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing arrived while the command was running")
	}
}

// A command's error text is kept, since it is usually why a collector showed
// nothing at all, and it is kept short: it ends up in a message.
func TestStreamKeepsTheErrorText(t *testing.T) {
	needSh(t)
	sh := testShell("Ubuntu")
	sh.stream = (&localStream{script: "echo 'sh: systemctl: not found' >&2; exit 127"}).fn()
	st, err := sh.Stream(context.Background(), "sh -s", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // closed either way
	// Reading to EOF waits for the command; it ends with its exit code, so
	// the last read may report that rather than a plain end of output.
	if _, err := io.Copy(io.Discard, st); err != nil && !strings.Contains(err.Error(), "exit status") {
		t.Fatalf("read: %v", err)
	}
	if got := st.Err.String(); !strings.Contains(got, "systemctl: not found") {
		t.Errorf("err tail = %q, want the command's own words", got)
	}
}

func TestStreamWithoutWSL(t *testing.T) {
	sh := &Shell{distro: "Ubuntu", able: false}
	if _, err := sh.Stream(context.Background(), "true", nil); codeOf(err) != apperr.WSLUnavailable {
		t.Errorf("err = %v; want WSL_UNAVAILABLE", err)
	}
}

// A change watched on a WSL host is not a special case: wsl.exe's own note
// about this computer stays out of the command's error output, and the exit
// code the panel shows is wsl.exe's. The split is wsl.exe's own, applied while
// the command runs (audit.Split), so what the user sees live and what is kept
// at the end are the same two streams Run gives.
func TestStreamKeepsWSLsOwnWordsApartAndTellsTheExit(t *testing.T) {
	needSh(t)
	sh := testShell("Ubuntu")
	sh.stream = (&localStream{script: `echo 'wsl: Localhost proxy detected' >&2; echo 'E: Unable to locate package nope' >&2; exit 100`}).fn()
	st, err := sh.Stream(context.Background(), "sh -s", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // closed either way

	if _, err := io.Copy(io.Discard, st); err != nil && !strings.Contains(err.Error(), "exit status") {
		t.Fatalf("read: %v", err)
	}
	if code, err := st.Wait(); code != 100 || err != nil {
		t.Errorf("wait = %d, %v; want wsl.exe's exit code", code, err)
	}
	if got, want := st.Err.Text(), "E: Unable to locate package nope\n"; got != want {
		t.Errorf("err = %q; want the command's own line %q", got, want)
	}
	if notes := st.Notes(); len(notes) != 1 || notes[0] != "wsl: Localhost proxy detected" {
		t.Errorf("notes = %q; want wsl.exe's own words", notes)
	}
}

func TestShellStreamsForAudit(_ *testing.T) {
	// The seam Monitor keeps a collector running on.
	var _ audit.Streamer = NewShell("Ubuntu")
}

// testShell is NewShell as this machine can be a distribution: able, with this
// machine's sh in place of wsl.exe. Only a Windows build of the app can be
// asked for the real one, so no test here does.
func testShell(distro string) *Shell {
	sh := NewShell(distro)
	sh.able = true
	return sh
}

// needSh skips a test that stands a local sh in for wsl.exe: a Windows CI
// machine has none, and no test here has wsl.exe.
func needSh(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on this machine")
	}
}
