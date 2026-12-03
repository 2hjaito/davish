package ollama

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"davish/internal/apperr"
)

const tagsJSON = `{"models":[
 {"name":"qwen2.5-coder:7b","model":"qwen2.5-coder:7b","modified_at":"2026-11-20T10:00:00.000000+01:00","size":4683087332,
  "digest":"aa","details":{"format":"gguf","family":"qwen2","parameter_size":"7.6B","quantization_level":"Q4_K_M"}},
 {"name":"llama3.2:3b","model":"llama3.2:3b","modified_at":"2026-11-28T09:30:00.000000+01:00","size":2019393189,
  "digest":"bb","details":{"format":"gguf","family":"llama","parameter_size":"3.2B","quantization_level":"Q4_K_M"}}
]}`

const psJSON = `{"models":[{"name":"llama3.2:3b","model":"llama3.2:3b","size":3400000000,"size_vram":2400000000,
 "expires_at":"2026-12-02T10:05:00+01:00"}]}`

// api answers each path with a fixed status and body.
func api(routes map[string]struct {
	status int
	body   string
},
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rt.status)
		io.WriteString(w, rt.body) //nolint:errcheck,gosec // test server
	})
}

type route = struct {
	status int
	body   string
}

func TestModelsMergesLoaded(t *testing.T) {
	s, _, _, _ := newTestService(t, api(map[string]route{
		"GET /api/tags": {200, tagsJSON},
		"GET /api/ps":   {200, psJSON},
	}), Options{})
	got, err := s.Models(context.Background(), "srv1", "127.0.0.1", 11435)
	if err != nil {
		t.Fatal(err)
	}
	want := []Model{
		{
			Name: "llama3.2:3b", Size: 2019393189, Modified: "2026-11-28T09:30:00.000000+01:00",
			Family: "llama", Params: "3.2B", Quant: "Q4_K_M", Loaded: true, VRAM: 2400000000,
		},
		{
			Name: "qwen2.5-coder:7b", Size: 4683087332, Modified: "2026-11-20T10:00:00.000000+01:00",
			Family: "qwen2", Params: "7.6B", Quant: "Q4_K_M",
		},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d models: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("model %d\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestModelsWithoutPS(t *testing.T) {
	s, _, _, _ := newTestService(t, api(map[string]route{"GET /api/tags": {200, tagsJSON}}), Options{})
	got, err := s.Models(context.Background(), "srv1", "127.0.0.1", 11435)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Loaded || got[1].Loaded {
		t.Fatalf("got %+v", got)
	}
}

func TestModelsEmpty(t *testing.T) {
	s, _, _, _ := newTestService(t, api(map[string]route{
		"GET /api/tags": {200, `{"models":[]}`},
		"GET /api/ps":   {200, `{"models":[]}`},
	}), Options{})
	got, err := s.Models(context.Background(), "srv1", "127.0.0.1", 11435)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	if string(b) != "[]" {
		t.Fatalf("got %s", b)
	}
}

func TestModelsNotOllama(t *testing.T) {
	s, _, _, _ := newTestService(t, http.NotFoundHandler(), Options{})
	_, err := s.Models(context.Background(), "srv1", "127.0.0.1", 8080)
	if code(err) != apperr.OllamaNotOllama {
		t.Fatalf("got %v", err)
	}
}

// deleteServer records the delete requests it gets.
type deleteServer struct {
	mu     sync.Mutex
	got    []string
	status int
	body   string
}

func (d *deleteServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	d.mu.Lock()
	d.got = append(d.got, r.Method+" "+r.URL.Path+" "+string(b))
	d.mu.Unlock()
	w.WriteHeader(d.status)
	io.WriteString(w, d.body) //nolint:errcheck,gosec // test server
}

func (d *deleteServer) requests() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.got...)
}

func TestDeleteSendsRequestAndLogs(t *testing.T) {
	ds := &deleteServer{status: 200}
	s, _, log, _ := newTestService(t, ds, Options{})
	if err := s.Delete(context.Background(), "srv1", "127.0.0.1", 11435, "llama3.2:3b"); err != nil {
		t.Fatal(err)
	}
	if got := ds.requests(); len(got) != 1 || got[0] != `DELETE /api/delete {"model":"llama3.2:3b"}` {
		t.Fatalf("requests %q", got)
	}
	e := log.Entries()
	if len(e) != 1 {
		t.Fatalf("%d log entries", len(e))
	}
	want := `curl -X DELETE http://127.0.0.1:11435/api/delete -d '{"model":"llama3.2:3b"}'`
	if e[0].App != "ollama" || !e[0].Mutating || e[0].Exit != 0 || e[0].Command != want || e[0].ServerID != "srv1" {
		t.Fatalf("entry %+v", e[0])
	}
}

func TestDeleteUnknownModel(t *testing.T) {
	ds := &deleteServer{status: 404, body: `{"error":"model 'x' not found"}`}
	s, _, log, _ := newTestService(t, ds, Options{})
	err := s.Delete(context.Background(), "srv1", "127.0.0.1", 11435, "x")
	if code(err) != apperr.OllamaFailed || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("got %v", err)
	}
	if e := log.Entries(); len(e) != 1 || e[0].Exit != 1 {
		t.Fatalf("entries %+v", e)
	}
}

func TestDeleteRejectsBadName(t *testing.T) {
	ds := &deleteServer{status: 200}
	s, _, log, _ := newTestService(t, ds, Options{})
	if err := s.Delete(context.Background(), "srv1", "127.0.0.1", 11435, "a b"); code(err) != apperr.InvalidInput {
		t.Fatalf("got %v", err)
	}
	if len(ds.requests()) != 0 || len(log.Entries()) != 0 {
		t.Fatal("a bad name reached the server or the log")
	}
}
