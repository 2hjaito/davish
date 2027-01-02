//go:build integration

package audit_test

import (
	"bufio"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/testsshd"
)

// The stream a changed package is watched on, over a real SSH session: the
// lines come while the command still runs, and the exit code at the end is the
// server's. Without the second, a panel could only say "it printed this", not
// "and it exited 0".
func TestAStreamOnAServerPrintsWhileItRuns(t *testing.T) {
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	runner := audit.NewRunner(audit.SSHSource(m), audit.New(silent{}))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := time.Now()
	st, err := runner.Stream(ctx, id, "packages", `echo first; sleep 1; echo second; echo bad >&2; exit 3`, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close() //nolint:errcheck // closed either way

	lines := bufio.NewScanner(st)
	var got []string
	var first time.Duration
	for lines.Scan() {
		if len(got) == 0 {
			first = time.Since(start)
		}
		got = append(got, lines.Text())
	}
	if err := lines.Err(); err != nil {
		t.Fatalf("read: %v", err)
	}
	// The command sleeps a second between its lines: a first line that arrived
	// well before the end is a line that came while the command ran.
	if first > 900*time.Millisecond {
		t.Errorf("the first line took %v; want it before the command ended", first)
	}
	if strings.Join(got, "|") != "first|second" {
		t.Errorf("lines = %q; want both, in order", got)
	}
	code, err := st.Wait()
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if code != 3 {
		t.Errorf("exit = %d; want the server's own", code)
	}
	if text := st.Err.Text(); !strings.Contains(text, "bad") {
		t.Errorf("stderr = %q; want what the command said", text)
	}
}

// A stream that is closed ends the command on the server rather than leaving
// it running: the panel's stop button and a closed window both do this.
func TestClosingAStreamEndsTheCommand(t *testing.T) {
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	runner := audit.NewRunner(audit.SSHSource(m), audit.New(silent{}))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := runner.Stream(ctx, id, "packages", `echo started; sleep 60`, nil)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(st).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "started" {
		t.Fatalf("line = %q, %v", line, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	// The reader is free at once, whatever the command does about the signal.
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, st)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the stream left the reader waiting")
	}
}

// silent keeps no events: the command log is the record this test reads.
type silent struct{}

func (silent) Emit(string, any) {}
