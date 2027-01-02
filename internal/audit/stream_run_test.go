package audit

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
)

// A change Davish runs is watched: the shell that can say how it ended answers
// the exit code, and what was registered for the end — the command log, a
// password to wipe — runs once, with that code.
func TestStreamWaitAnswersTheExitCodeAndRunsWhatWasKept(t *testing.T) {
	pr, pw := io.Pipe()
	st := NewStream(pr, NewTail(64), func() {}).WithExit(func() (int, error) { return 7, nil })
	t.Cleanup(func() { pw.Close() }) //nolint:errcheck,gosec // nothing is read

	var (
		mu    sync.Mutex
		calls []int
	)
	st.AfterEnd(func(code int, _ error) {
		mu.Lock()
		calls = append(calls, code)
		mu.Unlock()
	})
	for range 2 {
		if code, err := st.Wait(); code != 7 || err != nil {
			t.Fatalf("wait = %d, %v; want the exit code once", code, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 1 || calls[0] != 7 {
		t.Errorf("what was kept for the end ran with %v; want once, with 7", calls)
	}
}

// A stream whose shell cannot tell how the command ended says -1 rather than
// inventing a success.
func TestStreamWaitWithoutAnExitCode(t *testing.T) {
	pr, _ := io.Pipe()
	st := NewStream(pr, NewTail(64), func() {})
	if code, err := st.Wait(); code != -1 || err == nil {
		t.Errorf("wait = %d, %v; want -1 and a reason", code, err)
	}
}

// The host's own messages are shown as it said them, each once: wsl.exe
// repeats its note about the proxy, and a panel does not need it twice.
func TestStreamNotesAreTheHostsOwnWordsOnce(t *testing.T) {
	own := NewTail(256)
	pr, _ := io.Pipe()
	st := NewStream(pr, NewTail(64), func() {}).WithOwn(own)
	_, _ = own.Write([]byte("wsl: Localhost proxy detected\nwsl: Localhost proxy detected\n"))

	notes := st.Notes()
	if len(notes) != 1 || notes[0] != "wsl: Localhost proxy detected" {
		t.Errorf("notes = %q; want the host's line once", notes)
	}
	// The error tail is the command's: nothing of the host's is in it.
	if got := st.Err.Text(); got != "" {
		t.Errorf("err = %q; the host's own words are not the command's", got)
	}
}

// streamShell is a host whose shell keeps a command running: the stream prints
// what the test gives it, then ends with a code.
type streamShell struct {
	fakeShell
	code int
	// out is what the command prints; errText is its error output.
	out     string
	errText string
	own     string
}

func (s *streamShell) Stream(_ context.Context, line string, stdin []byte) (*Stream, error) {
	s.lines = append(s.lines, line)
	s.stdins = append(s.stdins, stdin)
	pr, pw := io.Pipe()
	go func() {
		_, _ = io.WriteString(pw, s.out)
		pw.Close() //nolint:errcheck,gosec // the command's output is over
	}()
	tail, own := NewTail(1024), NewTail(1024)
	_, _ = tail.Write([]byte(s.errText))
	_, _ = own.Write([]byte(s.own))
	return NewStream(pr, tail, func() {}).
		WithOwn(own).
		WithExit(func() (int, error) { return s.code, nil }), nil
}

type streamShells struct{ shell *streamShell }

func (s streamShells) Shell(string) (Shell, error) { return s.shell, nil }

// The command a change runs is in the command log with its exit, as a one-shot
// command is — the log is the record of what Davish ran either way, and it is
// written when the command ends, not when it starts.
func TestRunnerStreamRecordsTheCommandWhenItEnds(t *testing.T) {
	sh := &streamShell{out: "line one\nline two\n", errText: "E: nope\n", own: "wsl: note\n", code: 100}
	log := New(&recorder{})
	r := NewRunner(streamShells{sh}, log)

	st, err := r.Stream(context.Background(), "s", "packages", "apt-get upgrade", nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := log.Entries(); len(e) != 0 {
		t.Fatalf("log = %+v; a command still running is not recorded as finished", e)
	}
	body, err := io.ReadAll(st)
	if err != nil {
		t.Fatal(err)
	}
	if code, err := st.Wait(); code != 100 || err != nil {
		t.Fatalf("wait = %d, %v; want the exit code", code, err)
	}
	if string(body) != sh.out {
		t.Errorf("output = %q; want what the command printed", body)
	}
	if got := st.Err.Text(); got != sh.errText {
		t.Errorf("err = %q; want the command's error output", got)
	}
	if notes := st.Notes(); len(notes) != 1 || notes[0] != "wsl: note" {
		t.Errorf("notes = %q; want the host's own words", notes)
	}
	e := log.Entries()
	if len(e) != 1 || e[0].Command != "apt-get upgrade" || e[0].Exit != 100 || e[0].App != "packages" {
		t.Errorf("log = %+v; want one entry with the line and exit 100", e)
	}
}

// A host whose shell only runs a command to its end cannot stream: the caller
// is told so, and runs the command the one-shot way.
func TestRunnerStreamRefusesAHostThatCannot(t *testing.T) {
	r := NewRunner(fakeShells{shell: &fakeShell{}}, New(&recorder{}))
	_, err := r.Stream(context.Background(), "s", "packages", "apt-get upgrade", nil)
	if err == nil || !strings.Contains(err.Error(), "keep a command running") {
		t.Errorf("err = %v; want the host named as unable to keep a command running", err)
	}
}
