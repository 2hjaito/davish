package ollama

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/events"
)

// pulls is every pull event recorded so far.
func (r *recorder) pulls() []PullProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []PullProgress
	for _, e := range r.events {
		if e.name == events.OllamaPull {
			out = append(out, e.payload.(PullProgress))
		}
	}
	return out
}

// waitPullDone waits for the final event of a pull.
func waitPullDone(t *testing.T, r *recorder) PullProgress {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range r.pulls() {
			if p.Done {
				return p
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the pull never ended")
	return PullProgress{}
}

// streamLines writes each line of NDJSON and flushes it.
func streamLines(w http.ResponseWriter, lines ...string) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	for _, l := range lines {
		io.WriteString(w, l+"\n") //nolint:errcheck,gosec // test server
		w.(http.Flusher).Flush()
	}
}

func TestPullAggregatesLayers(t *testing.T) {
	var body atomic.Value
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/pull" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		body.Store(string(b))
		streamLines(w,
			`{"status":"pulling manifest"}`,
			`{"status":"pulling a1","digest":"sha256:a1","total":1000,"completed":0}`,
			`{"status":"pulling a1","digest":"sha256:a1","total":1000,"completed":1000}`,
			`{"status":"pulling b2","digest":"sha256:b2","total":500,"completed":250}`,
			`{"status":"verifying sha256 digest"}`,
			`{"status":"success"}`,
		)
	})
	s, _, log, rec := newTestService(t, h, Options{PullEvery: time.Nanosecond})
	p, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	if p.Key != "srv1|127.0.0.1:11435|gemma3:12b" || p.Model != "gemma3:12b" || p.Done {
		t.Fatalf("started %+v", p)
	}
	last := waitPullDone(t, rec)
	if last.Error != nil || last.Canceled || last.Status != "success" {
		t.Fatalf("last %+v", last)
	}
	saw := false
	for _, e := range rec.pulls() {
		if e.Completed == 1250 && e.Total == 1500 {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("no event summed the layers: %+v", rec.pulls())
	}
	if got := body.Load(); got != `{"model":"gemma3:12b"}` {
		t.Fatalf("body %v", got)
	}
	e := log.Entries()
	want := `curl http://127.0.0.1:11435/api/pull -d '{"model":"gemma3:12b"}'`
	if len(e) != 1 || e[0].Exit != 0 || !e[0].Mutating || e[0].Command != want {
		t.Fatalf("entries %+v", e)
	}
	if n := len(s.Pulls("srv1")); n != 0 {
		t.Fatalf("%d pulls still listed", n)
	}
}

// blockingPull answers with one progress line and waits until released or
// the client goes away.
type blockingPull struct {
	requests atomic.Int32
	release  chan struct{}
	ended    chan struct{}
	once     sync.Once
}

func newBlockingPull() *blockingPull {
	return &blockingPull{release: make(chan struct{}), ended: make(chan struct{})}
}

func (b *blockingPull) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.requests.Add(1)
	// As Ollama does: the server only notices the client leaving once the
	// body has been read.
	io.Copy(io.Discard, r.Body) //nolint:errcheck,gosec // test server
	streamLines(w, `{"status":"pulling a1","digest":"sha256:a1","total":1000,"completed":10}`)
	select {
	case <-b.release:
		streamLines(w, `{"status":"success"}`)
	case <-r.Context().Done():
		b.once.Do(func() { close(b.ended) })
	}
}

func TestPullTwiceIsOnePull(t *testing.T) {
	b := newBlockingPull()
	s, _, _, rec := newTestService(t, b, Options{})
	p1, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	if p1.Key != p2.Key {
		t.Fatalf("keys %q %q", p1.Key, p2.Key)
	}
	close(b.release)
	waitPullDone(t, rec)
	if n := b.requests.Load(); n != 1 {
		t.Fatalf("%d requests", n)
	}
}

func TestPullCancel(t *testing.T) {
	b := newBlockingPull()
	s, _, log, rec := newTestService(t, b, Options{})
	p, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(rec.pulls()) > 0 })
	s.CancelPull(p.Key)
	last := waitPullDone(t, rec)
	if !last.Canceled || last.Error != nil {
		t.Fatalf("last %+v", last)
	}
	select {
	case <-b.ended:
	case <-time.After(2 * time.Second):
		t.Fatal("the server never saw the request end")
	}
	if e := log.Entries(); len(e) != 1 || e[0].Exit != -1 {
		t.Fatalf("entries %+v", e)
	}
}

func TestPullErrorInStream(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		streamLines(w, `{"status":"pulling manifest"}`, `{"error":"pull model manifest: file does not exist"}`)
	})
	s, _, log, rec := newTestService(t, h, Options{})
	if _, err := s.Pull("srv1", "127.0.0.1", 11435, "nosuch:1b"); err != nil {
		t.Fatal(err)
	}
	last := waitPullDone(t, rec)
	if last.Error == nil || last.Error.Code != apperr.OllamaFailed || !strings.Contains(last.Error.Message, "file does not exist") {
		t.Fatalf("last %+v", last)
	}
	if e := log.Entries(); len(e) != 1 || e[0].Exit != 1 {
		t.Fatalf("entries %+v", e)
	}
}

func TestPullConnectionLost(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		streamLines(w, `{"status":"pulling a1","digest":"sha256:a1","total":1000,"completed":10}`)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close() //nolint:errcheck,gosec // the point of the test
		}
	})
	s, _, _, rec := newTestService(t, h, Options{})
	if _, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b"); err != nil {
		t.Fatal(err)
	}
	last := waitPullDone(t, rec)
	if last.Error == nil || last.Error.Code != apperr.OllamaUnreachable || last.Canceled {
		t.Fatalf("last %+v", last)
	}
	if n := len(s.Pulls("srv1")); n != 0 {
		t.Fatalf("%d pulls still listed", n)
	}
}

func TestPullThrottles(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		lines := make([]string, 0, 51)
		for i := range 50 {
			lines = append(lines, `{"status":"pulling a1","digest":"sha256:a1","total":5000,"completed":`+strconv.Itoa(i*100)+`}`)
		}
		streamLines(w, append(lines, `{"status":"success"}`)...)
	})
	s, _, _, rec := newTestService(t, h, Options{PullEvery: time.Hour})
	if _, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b"); err != nil {
		t.Fatal(err)
	}
	waitPullDone(t, rec)
	if n := len(rec.pulls()); n != 2 {
		t.Fatalf("%d events", n)
	}
}

func TestPullsListsRunning(t *testing.T) {
	b := newBlockingPull()
	s, _, _, rec := newTestService(t, b, Options{})
	if _, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(rec.pulls()) > 0 })
	got := s.Pulls("srv1")
	if len(got) != 1 || got[0].Model != "gemma3:12b" || got[0].Completed != 10 {
		t.Fatalf("pulls %+v", got)
	}
	if n := len(s.Pulls("other")); n != 0 {
		t.Fatalf("%d pulls for another server", n)
	}
	close(b.release)
	waitPullDone(t, rec)
}

func TestCloseCancelsPulls(t *testing.T) {
	b := newBlockingPull()
	s, _, _, rec := newTestService(t, b, Options{})
	if _, err := s.Pull("srv1", "127.0.0.1", 11435, "gemma3:12b"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(rec.pulls()) > 0 })
	s.Close()
	if last := waitPullDone(t, rec); !last.Canceled {
		t.Fatalf("last %+v", last)
	}
}

func TestPullRejectsBadName(t *testing.T) {
	b := newBlockingPull()
	s, _, log, _ := newTestService(t, b, Options{})
	if _, err := s.Pull("srv1", "127.0.0.1", 11435, "a b"); code(err) != apperr.InvalidInput {
		t.Fatalf("got %v", err)
	}
	if b.requests.Load() != 0 || len(log.Entries()) != 0 {
		t.Fatal("a bad name reached the server or the log")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
