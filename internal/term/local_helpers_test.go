package term

import (
	"encoding/base64"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/events"
)

// recorder collects what a Service emits.
type recorder struct {
	mu   sync.Mutex
	out  strings.Builder
	exit chan Exit
}

func newRecorder() *recorder { return &recorder{exit: make(chan Exit, 1)} }

func (r *recorder) Emit(name string, payload any) {
	switch name {
	case events.TermData:
		b, _ := base64.StdEncoding.DecodeString(payload.(Data).B64)
		r.mu.Lock()
		r.out.Write(b)
		r.mu.Unlock()
	case events.TermExit:
		r.exit <- payload.(Exit)
	}
}

func (r *recorder) output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

// waitFor waits until the output holds want.
func (r *recorder) waitFor(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(r.output(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("output never had %q; got %q", want, r.output())
}

func (r *recorder) waitExit(t *testing.T) Exit {
	t.Helper()
	select {
	case e := <-r.exit:
		return e
	case <-time.After(10 * time.Second):
		t.Fatalf("no exit; output %q", r.output())
		return Exit{}
	}
}

func newLocalService(r *recorder) *Service {
	return New(nil, r, slog.New(slog.NewTextHandler(io.Discard, nil)))
}
