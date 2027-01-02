package audit

import (
	"io"
	"strings"
	"testing"
)

// A command that prints for as long as it runs must not grow a watcher's
// memory, and the line that says what went wrong has to survive: the tail
// keeps the end, squashed to one line for a message.
func TestTailKeepsTheEnd(t *testing.T) {
	tail := NewTail(48)
	if _, err := tail.Write([]byte("first line\n")); err != nil {
		t.Fatal(err)
	}
	_, _ = tail.Write([]byte("sh: 1: systemctl: not found\nFor details: systemctl --help\n"))
	got := tail.String()
	if !strings.Contains(got, "For details") {
		t.Errorf("tail = %q; want the end of it", got)
	}
	if strings.Contains(got, "first") {
		t.Errorf("tail = %q; the start should have been dropped", got)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("tail = %q; want one line", got)
	}
	if n := len(NewTail(48).String()); n != 0 {
		t.Errorf("empty tail = %d bytes, want nothing", n)
	}
}

// Closing a stream ends the command once and unblocks a reader that stopped
// reading: a watcher that goes must not wait for the command it left behind.
func TestStreamCloseEndsItOnce(t *testing.T) {
	pr, pw := io.Pipe()
	stopped := 0
	st := NewStream(pr, NewTail(16), func() { stopped++ })
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if stopped != 1 {
		t.Errorf("stop called %d times, want 1", stopped)
	}
	if _, err := st.Read(make([]byte, 8)); err == nil {
		t.Error("a closed stream still reads")
	}
	// The command's own side is freed, so whatever copies into it ends too.
	if _, err := pw.Write([]byte("late\n")); err == nil {
		t.Error("the writing side is still open")
	}
}
