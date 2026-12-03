package ollama

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/fakessh"
)

// fakeConns hands out one SSH client, or an error.
type fakeConns struct {
	c   *ssh.Client
	err error
}

func (f fakeConns) Client(string) (*ssh.Client, error) { return f.c, f.err }

// recorder keeps every event emitted.
type recorder struct {
	mu     sync.Mutex
	events []event
}

type event struct {
	name    string
	payload any
}

func (r *recorder) Emit(name string, payload any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event{name, payload})
}

// dialTo sends every connection to srv, whatever address was asked for,
// and records the addresses asked for.
type dialTo struct {
	srv   *httptest.Server
	mu    sync.Mutex
	asked []string
}

func (d *dialTo) dial(ctx context.Context, _, addr string) (net.Conn, error) {
	d.mu.Lock()
	d.asked = append(d.asked, addr)
	d.mu.Unlock()
	var nd net.Dialer
	return nd.DialContext(ctx, "tcp", d.srv.Listener.Addr().String())
}

func (d *dialTo) addrs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.asked...)
}

// newTestService serves h as the Ollama API.
func newTestService(t *testing.T, h http.Handler, opt Options) (*Service, *dialTo, *audit.Log, *recorder) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	d := &dialTo{srv: srv}
	if opt.Dial == nil {
		opt.Dial = d.dial
	}
	rec := &recorder{}
	log := audit.New(rec)
	s := New(fakeConns{err: errors.New("no ssh in this test")}, nil, log, rec, opt)
	t.Cleanup(s.Close)
	return s, d, log, rec
}

func versionHandler(v string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"version":"`+v+`"}`) //nolint:errcheck,gosec // test server
	})
}

func noHandler(ssh.Channel, *ssh.Request) {}

// overSSH runs a fake SSH server whose forwarded connections go to dial.
func overSSH(t *testing.T, dial func(host string, port uint32) (net.Conn, error)) *Service {
	t.Helper()
	srv := fakessh.StartForward(t, noHandler, dial)
	rec := &recorder{}
	s := New(fakeConns{c: srv.Dial(t)}, nil, audit.New(rec), rec, Options{})
	t.Cleanup(s.Close)
	return s
}

func TestVersionThroughSSH(t *testing.T) {
	api := httptest.NewServer(versionHandler("0.12.3"))
	t.Cleanup(api.Close)
	var mu sync.Mutex
	var asked string
	s := overSSH(t, func(host string, port uint32) (net.Conn, error) {
		mu.Lock()
		asked = net.JoinHostPort(host, strconv.Itoa(int(port)))
		mu.Unlock()
		return net.Dial("tcp", api.Listener.Addr().String())
	})
	v, err := s.Version(context.Background(), "srv1", "127.0.0.1", 11435)
	if err != nil {
		t.Fatal(err)
	}
	if v != "0.12.3" {
		t.Fatalf("version %q", v)
	}
	mu.Lock()
	defer mu.Unlock()
	if asked != "127.0.0.1:11435" {
		t.Fatalf("forwarded to %q", asked)
	}
}

func TestVersionForwardingRefused(t *testing.T) {
	s := overSSH(t, func(string, uint32) (net.Conn, error) { return nil, fakessh.ErrProhibited })
	_, err := s.Version(context.Background(), "srv1", "127.0.0.1", 11434)
	if code(err) != apperr.OllamaNoForwarding {
		t.Fatalf("got %v", err)
	}
}

func TestVersionNothingListens(t *testing.T) {
	s := overSSH(t, func(string, uint32) (net.Conn, error) { return nil, errors.New("connection refused") })
	_, err := s.Version(context.Background(), "srv1", "127.0.0.1", 11434)
	if code(err) != apperr.OllamaUnreachable {
		t.Fatalf("got %v", err)
	}
}

func TestVersionNotOllama(t *testing.T) {
	s, _, _, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, "<h1>nginx</h1>") //nolint:errcheck,gosec // test server
	}), Options{})
	_, err := s.Version(context.Background(), "srv1", "127.0.0.1", 8080)
	if code(err) != apperr.OllamaNotOllama {
		t.Fatalf("got %v", err)
	}
}

func TestVersionNotOllamaJSON(t *testing.T) {
	s, _, _, _ := newTestService(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"status":"ok"}`) //nolint:errcheck,gosec // test server
	}), Options{})
	_, err := s.Version(context.Background(), "srv1", "127.0.0.1", 8080)
	if code(err) != apperr.OllamaNotOllama {
		t.Fatalf("got %v", err)
	}
}

func TestVersionTimesOut(t *testing.T) {
	s, _, _, _ := newTestService(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}), Options{ReadTimeout: 100 * time.Millisecond})
	start := time.Now()
	_, err := s.Version(context.Background(), "srv1", "127.0.0.1", 11434)
	if took := time.Since(start); took > time.Second {
		t.Fatalf("took %v", took)
	}
	if code(err) != apperr.OllamaUnreachable {
		t.Fatalf("got %v", err)
	}
}

func TestVersionBadAddress(t *testing.T) {
	s, d, _, _ := newTestService(t, versionHandler("0.12.3"), Options{})
	for _, c := range []struct {
		host string
		port int
	}{{"example.com", 11434}, {"127.0.0.1", 0}, {"127.0.0.1", 70000}, {"", 11434}} {
		if _, err := s.Version(context.Background(), "srv1", c.host, c.port); code(err) != apperr.InvalidInput {
			t.Errorf("%s:%d: %v", c.host, c.port, err)
		}
	}
	if n := len(d.addrs()); n != 0 {
		t.Fatalf("dialed %d times", n)
	}
}

func TestVersionNotConnected(t *testing.T) {
	rec := &recorder{}
	notConn := apperr.New(apperr.ConnNotConnected, "server not connected")
	s := New(fakeConns{err: notConn}, nil, audit.New(rec), rec, Options{})
	t.Cleanup(s.Close)
	_, err := s.Version(context.Background(), "srv1", "127.0.0.1", 11434)
	if code(err) != apperr.ConnNotConnected {
		t.Fatalf("got %v", err)
	}
}
