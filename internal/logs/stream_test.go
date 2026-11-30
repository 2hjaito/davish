package logs

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/fakessh"
)

type oneClient struct{ c *ssh.Client }

func (o oneClient) Client(string) (*ssh.Client, error) { return o.c, nil }

// ends hands each logs:end to the test.
type ends chan End

func (e ends) Emit(name string, payload any) {
	if end, ok := payload.(End); ok && name == events.LogsEnd {
		e <- end
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// A server without journald, such as QNAP QTS (#344): the stream runs with
// the same PATH as every other command, and the support log says which
// command ended and why, not only that a stream ended.
func TestStreamOnAServerWithoutTheProgram(t *testing.T) {
	var (
		mu   sync.Mutex
		sent string
	)
	srv := fakessh.Start(t, func(ch ssh.Channel, req *ssh.Request) {
		if req.WantReply {
			req.Reply(req.Type == "exec", nil) //nolint:errcheck,gosec // the client may be gone
		}
		if req.Type == "exec" {
			mu.Lock()
			sent = fakessh.Command(req)
			mu.Unlock()
			fakessh.Exit(ch, 127)
		}
	})
	var logBuf syncBuffer
	got := make(ends, 1)
	s := New(oneClient{srv.Dial(t)}, audit.New(got), got, slog.New(slog.NewTextHandler(&logBuf, nil)))
	t.Cleanup(s.Close)

	if _, err := s.Start(context.Background(), "s", Source{Kind: KindJournal}); err != nil {
		t.Fatal(err)
	}
	var end End
	select {
	case end = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream never ended")
	}
	if end.Error == nil || end.Error.Code != apperr.CmdMissing {
		t.Fatalf("end = %+v, want CMD_MISSING", end)
	}

	mu.Lock()
	defer mu.Unlock()
	line := "journalctl -f -n 200 -o short-iso --no-pager"
	if want := audit.RemoteLine(line); sent != want {
		t.Errorf("sent %q, want %q", sent, want)
	}
	log := logBuf.String()
	for _, want := range []string{"log stream ended", "CMD_MISSING", "journalctl -f"} {
		if !strings.Contains(log, want) {
			t.Errorf("support log lacks %q:\n%s", want, log)
		}
	}
}
