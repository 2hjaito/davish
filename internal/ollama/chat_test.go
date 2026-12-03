package ollama

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/events"
)

func (r *recorder) chats() []ChatEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ChatEvent
	for _, e := range r.events {
		if e.name == events.OllamaChat {
			out = append(out, e.payload.(ChatEvent))
		}
	}
	return out
}

// waitChatDone waits for the last event of a chat stream.
func waitChatDone(t *testing.T, r *recorder) ChatEvent {
	t.Helper()
	var last ChatEvent
	waitFor(t, func() bool {
		for _, e := range r.chats() {
			if e.Done {
				last = e
				return true
			}
		}
		return false
	})
	return last
}

var twoTurns = []ChatMessage{
	{Role: "user", Content: "Say hello"},
	{Role: "assistant", Content: "Hello!"},
}

func TestChatStreamsReply(t *testing.T) {
	var got atomic.Value
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Model    string        `json:"model"`
			Messages []ChatMessage `json:"messages"`
			Stream   bool          `json:"stream"`
		}
		json.NewDecoder(r.Body).Decode(&body) //nolint:errcheck,gosec // checked below
		got.Store(body.Model + "|" + strconv.Itoa(len(body.Messages)) + "|" + strconv.FormatBool(body.Stream))
		streamLines(w,
			`{"message":{"role":"assistant","content":"Hel"},"done":false}`,
			`{"message":{"role":"assistant","content":"lo"},"done":false}`,
			`{"message":{"role":"assistant","content":""},"done":true,"eval_count":42,"eval_duration":2000000000}`,
		)
	})
	s, _, log, rec := newTestService(t, h, Options{ChatEvery: time.Hour})
	id, err := s.Chat("srv1", "127.0.0.1", 11435, "llama3.2:3b", twoTurns)
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 32 {
		t.Fatalf("stream id %q", id)
	}
	last := waitChatDone(t, rec)
	if got.Load() != "llama3.2:3b|2|true" {
		t.Fatalf("request %v", got.Load())
	}
	var reply strings.Builder
	for _, e := range rec.chats() {
		if e.StreamID != id {
			t.Fatalf("event for stream %q", e.StreamID)
		}
		reply.WriteString(e.Delta)
	}
	if reply.String() != "Hello" {
		t.Fatalf("reply %q", reply.String())
	}
	if last.Error != nil || last.Canceled || last.EvalCount != 42 || last.EvalDurationNs != 2_000_000_000 {
		t.Fatalf("last %+v", last)
	}
	if n := len(rec.chats()); n > 2 {
		t.Fatalf("%d events", n)
	}
	if n := len(log.Entries()); n != 0 {
		t.Fatalf("a chat reached the Command log: %d entries", n)
	}
}

func TestChatThinking(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) //nolint:errcheck,gosec // test server
		streamLines(w,
			`{"message":{"role":"assistant","content":"","thinking":"Let "}}`,
			`{"message":{"role":"assistant","content":"","thinking":"me"}}`,
			`{"message":{"role":"assistant","content":"Hi"}}`,
			`{"message":{"role":"assistant","content":""},"done":true}`,
		)
	})
	s, _, _, rec := newTestService(t, h, Options{ChatEvery: time.Hour})
	if _, err := s.Chat("srv1", "127.0.0.1", 11435, "qwen3:4b", twoTurns[:1]); err != nil {
		t.Fatal(err)
	}
	waitChatDone(t, rec)
	var thinking, reply strings.Builder
	for _, e := range rec.chats() {
		thinking.WriteString(e.Thinking)
		reply.WriteString(e.Delta)
	}
	if thinking.String() != "Let me" || reply.String() != "Hi" {
		t.Fatalf("thinking %q reply %q", thinking.String(), reply.String())
	}
}

func TestChatStop(t *testing.T) {
	ended := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) //nolint:errcheck,gosec // test server
		streamLines(w, `{"message":{"role":"assistant","content":"Once upon"}}`)
		<-r.Context().Done()
		close(ended)
	})
	s, _, log, rec := newTestService(t, h, Options{ChatEvery: time.Millisecond})
	id, err := s.Chat("srv1", "127.0.0.1", 11435, "llama3.2:3b", twoTurns[:1])
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(rec.chats()) > 0 })
	s.StopChat(id)
	last := waitChatDone(t, rec)
	if !last.Canceled || last.Error != nil {
		t.Fatalf("last %+v", last)
	}
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("the server never saw the request end")
	}
	if n := len(log.Entries()); n != 0 {
		t.Fatalf("%d log entries", n)
	}
}

func TestChatModelMissing(t *testing.T) {
	s, _, _, rec := newTestService(t, api(map[string]route{
		"POST /api/chat": {404, `{"error":"model \"x\" not found, try pulling it first"}`},
	}), Options{})
	if _, err := s.Chat("srv1", "127.0.0.1", 11435, "x", twoTurns[:1]); err != nil {
		t.Fatal(err)
	}
	last := waitChatDone(t, rec)
	if last.Error == nil || last.Error.Code != apperr.OllamaFailed || !strings.Contains(last.Error.Message, "not found") {
		t.Fatalf("last %+v", last)
	}
}

func TestChatErrorInStream(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) //nolint:errcheck,gosec // test server
		streamLines(w, `{"message":{"role":"assistant","content":"Hi"}}`, `{"error":"model runner has unexpectedly stopped"}`)
	})
	s, _, _, rec := newTestService(t, h, Options{})
	if _, err := s.Chat("srv1", "127.0.0.1", 11435, "llama3.2:3b", twoTurns[:1]); err != nil {
		t.Fatal(err)
	}
	last := waitChatDone(t, rec)
	if last.Error == nil || last.Error.Code != apperr.OllamaFailed {
		t.Fatalf("last %+v", last)
	}
}

func TestChatRejectsBadInput(t *testing.T) {
	var requests atomic.Int32
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) })
	s, _, _, _ := newTestService(t, h, Options{})
	for name, msgs := range map[string][]ChatMessage{
		"tool role": {{Role: "tool", Content: "x"}},
		"empty":     {},
	} {
		if _, err := s.Chat("srv1", "127.0.0.1", 11435, "llama3.2:3b", msgs); code(err) != apperr.InvalidInput {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := s.Chat("srv1", "127.0.0.1", 11435, "a b", twoTurns); code(err) != apperr.InvalidInput {
		t.Errorf("bad model: %v", err)
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("%d requests", n)
	}
}
