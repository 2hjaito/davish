package term

import (
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// overlapWriter fails the test when two Writes run at the same time.
type overlapWriter struct {
	t      *testing.T
	busy   atomic.Bool
	mu     sync.Mutex
	got    int
	closed bool
}

func (w *overlapWriter) Write(p []byte) (int, error) {
	if !w.busy.CompareAndSwap(false, true) {
		w.t.Error("two writes to the same session ran at once")
	}
	time.Sleep(time.Millisecond)
	w.mu.Lock()
	w.got += len(p)
	w.mu.Unlock()
	w.busy.Store(false)
	return len(p), nil
}

func (w *overlapWriter) Close() error { w.closed = true; return nil }

var _ io.WriteCloser = (*overlapWriter)(nil)

func TestWritesToOneSessionDoNotOverlap(t *testing.T) {
	w := &overlapWriter{t: t}
	s := New(nil, nil, slog.New(slog.DiscardHandler))
	s.sessions["a"] = &session{serverID: "srv", stdin: w}

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := s.Write("a", "\x7f"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if w.got != 20 {
		t.Fatalf("wrote %d bytes, want 20", w.got)
	}
}
