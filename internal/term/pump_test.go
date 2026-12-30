package term

import (
	"encoding/base64"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

// collected keeps what a session emitted, for the pump tests.
type collected struct {
	mu   sync.Mutex
	data []string
}

func (c *collected) Emit(name string, payload any) {
	d, ok := payload.(Data)
	if name != "term:data" || !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, err := base64.StdEncoding.DecodeString(d.B64)
	if err == nil {
		c.data = append(c.data, string(raw))
	}
}

func (c *collected) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.data, "")
}

func testService() (*Service, *collected) {
	out := &collected{}
	return New(nil, out, slog.New(slog.NewTextHandler(io.Discard, nil))), out
}

// A command on a PTY (a fleet run) prints no mark, so nothing of it may be
// held back while one is looked for: TestRunOnThreeServers caught this once.
func TestPumpDoesNotHoldACommandWithoutAMark(t *testing.T) {
	s, out := testService()
	s.pump("cmd", strings.NewReader("hello\n"), &pidScan{done: true})
	if got := out.String(); got != "hello\n" {
		t.Errorf("output %q, want %q", got, "hello\n")
	}
}

// A shell that prints no mark still shows its prompt: what was held while the
// mark was possible goes on when the session ends.
func TestPumpReleasesWhatItHeldWhenTheSessionEnds(t *testing.T) {
	s, out := testService()
	s.pump("shell", strings.NewReader("$ "), &pidScan{})
	if got := out.String(); got != "$ " {
		t.Errorf("output %q, want %q", got, "$ ")
	}
}

// A shell's mark is taken out of the stream before the terminal sees it.
func TestPumpTakesThePidMarkOut(t *testing.T) {
	s, out := testService()
	s.pump("shell", strings.NewReader("\x1b]7762;pid=4711\auser@host:~$ "), &pidScan{})
	if got := out.String(); got != "user@host:~$ " {
		t.Errorf("output %q, want the prompt alone", got)
	}
}
