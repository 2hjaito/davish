package media

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/pkg/sftp"

	"davish/internal/conn"
	"davish/internal/events"
	"davish/internal/lock"
)

// conns hands every server the same in-memory SFTP client.
type conns struct{ c *sftp.Client }

func (o conns) SFTP(string) (*sftp.Client, error) { return o.c, nil }

type noConn struct{}

func (noConn) SFTP(string) (*sftp.Client, error) { return nil, errors.New("not connected") }

type gate struct{ locked bool }

func (g *gate) Check() error {
	if g.locked {
		return errors.New("locked")
	}
	return nil
}

// memSFTP is an SFTP client on an in-memory server holding files.
func memSFTP(t *testing.T, files map[string]string) *sftp.Client {
	t.Helper()
	a, b := net.Pipe()
	srv := sftp.NewRequestServer(a, sftp.InMemHandler())
	go func() { _ = srv.Serve() }()
	c, err := sftp.NewClientPipe(b, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(); _ = srv.Close() })
	for name, body := range files {
		if body == "<dir>" {
			if err := c.Mkdir(name); err != nil {
				t.Fatal(err)
			}
			continue
		}
		f, err := c.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func newServer(t *testing.T, files map[string]string) (*Server, *gate) {
	t.Helper()
	g := &gate{}
	return New(conns{memSFTP(t, files)}, g, slog.New(slog.DiscardHandler)), g
}

func get(s *Server, method, url string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(method, url, nil))
	return w
}

func mustURL(t *testing.T, s *Server, serverID, p string) string {
	t.Helper()
	u, err := s.URL(serverID, p)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// token is the part of url that picks the file.
func token(url string) string {
	tok, _, _ := strings.Cut(strings.TrimPrefix(url, Prefix), "/")
	return tok
}

func TestServeServesTheOneFile(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	u := mustURL(t, s, "a", "/p.png")
	if !strings.HasPrefix(u, Prefix) || !strings.HasSuffix(u, "/p.png") || len(token(u)) != 32 {
		t.Fatalf("url %q", u)
	}
	w := get(s, http.MethodGet, u)
	if w.Code != http.StatusOK || w.Body.String() != "picture" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	for k, v := range map[string]string{
		"Content-Type":            "image/png",
		"Cache-Control":           "no-store",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox",
	} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestTokensDiffer(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "x"})
	first, second := mustURL(t, s, "a", "/p.png"), mustURL(t, s, "a", "/p.png")
	if token(first) == token(second) {
		t.Fatal("two URLs share a token")
	}
}

func TestNameDoesNotPickTheFile(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture", "/other.png": "other"})
	tok := token(mustURL(t, s, "a", "/p.png"))
	for _, name := range []string{"other.png", "../other.png", "..%2Fother.png", ""} {
		w := get(s, http.MethodGet, Prefix+tok+"/"+name)
		if w.Code != http.StatusOK || w.Body.String() != "picture" {
			t.Errorf("name %q: got %d %q", name, w.Code, w.Body.String())
		}
	}
	if w := get(s, http.MethodGet, Prefix+strings.Repeat("0", 32)+"/p.png"); w.Code != http.StatusNotFound {
		t.Errorf("unknown token: %d", w.Code)
	}
	if w := get(s, http.MethodGet, "/other/"+tok+"/p.png"); w.Code != http.StatusNotFound {
		t.Errorf("outside the prefix: %d", w.Code)
	}
}

func TestURLEscapesName(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/a b%#?é.png": "odd"})
	u := mustURL(t, s, "a", "/a b%#?é.png")
	if strings.Count(strings.TrimPrefix(u, Prefix), "/") != 1 || strings.ContainsAny(u, " %#?") {
		t.Fatalf("url %q", u)
	}
	if w := get(s, http.MethodGet, u); w.Code != http.StatusOK || w.Body.String() != "odd" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
}

func TestURLRefusesUnknownTypes(t *testing.T) {
	s, _ := newServer(t, nil)
	for _, p := range []string{"/x.txt", "/x.heic", "/noext", "rel.png", "/a/../b.png", "/.png", "/.mp4"} {
		if _, err := s.URL("a", p); err == nil {
			t.Errorf("%q: no error", p)
		}
	}
	for _, p := range []string{"/A/B.JPG", "/v.mp4", "/s.mp3", "/V.MKV"} {
		if _, err := s.URL("a", p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
}

func TestContentTypeMedia(t *testing.T) {
	for p, want := range map[string]string{
		"/v.mp4": "video/mp4", "/v.m4v": "video/mp4", "/v.mov": "video/quicktime",
		"/v.webm": "video/webm", "/v.ogv": "video/ogg", "/v.mkv": "video/x-matroska",
		"/a.mp3": "audio/mpeg", "/a.m4a": "audio/mp4", "/a.aac": "audio/aac",
		"/a.wav": "audio/wav", "/a.ogg": "audio/ogg", "/a.oga": "audio/ogg",
		"/a.opus": "audio/ogg", "/a.flac": "audio/flac",
		"/X.MP4": "video/mp4", "/.mp4": "", "/x.heic": "", "/x.avi": "",
	} {
		if got := ContentType(p); got != want {
			t.Errorf("%s: got %q, want %q", p, got, want)
		}
	}
}

func TestCapRange(t *testing.T) {
	for in, want := range map[string]string{
		"":                "",
		"bytes=0-":        "bytes=0-8388607",
		"bytes=100-":      "bytes=100-8388707",
		"bytes=0-99":      "bytes=0-99",
		"bytes=0-8388607": "bytes=0-8388607",
		"bytes=0-9999999": "bytes=0-8388607",
		"bytes=5-9999999": "bytes=5-8388612",
		"bytes=-500":      "bytes=-500",
		"bytes=0-1,5-9":   "bytes=0-1,5-9",
		"bytes=x-":        "bytes=x-",
		"bytes=9-3":       "bytes=9-3",
		"items=0-":        "items=0-",
	} {
		r := httptest.NewRequest(http.MethodGet, "/media/t/v.mp4", nil)
		if in != "" {
			r.Header.Set("Range", in)
		}
		capRange(r)
		if got := r.Header.Get("Range"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// big is a video longer than one Chunk.
const bigLen = 9 << 20

func bigServer(t *testing.T) (*Server, string) {
	t.Helper()
	s, _ := newServer(t, map[string]string{"/v.mp4": strings.Repeat("v", bigLen)})
	return s, mustURL(t, s, "a", "/v.mp4")
}

func rangeGet(s *Server, url, rng string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, url, nil)
	if rng != "" {
		r.Header.Set("Range", rng)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestServeCapsOpenRange(t *testing.T) {
	s, u := bigServer(t)
	w := rangeGet(s, u, "bytes=0-")
	if w.Code != http.StatusPartialContent {
		t.Fatalf("code %d", w.Code)
	}
	if got := w.Header().Get("Content-Range"); got != "bytes 0-8388607/9437184" {
		t.Errorf("Content-Range %q", got)
	}
	if w.Body.Len() != Chunk {
		t.Errorf("body %d bytes", w.Body.Len())
	}
	if got := w.Header().Get("Content-Type"); got != "video/mp4" {
		t.Errorf("Content-Type %q", got)
	}
}

func TestServeLastByte(t *testing.T) {
	s, u := bigServer(t)
	w := rangeGet(s, u, "bytes=9437183-")
	if w.Code != http.StatusPartialContent || w.Body.Len() != 1 {
		t.Fatalf("got %d, %d bytes", w.Code, w.Body.Len())
	}
}

func TestServeWholeWithoutRange(t *testing.T) {
	s, u := bigServer(t)
	w := rangeGet(s, u, "")
	if w.Code != http.StatusOK || w.Body.Len() != bigLen {
		t.Fatalf("got %d, %d bytes", w.Code, w.Body.Len())
	}
}

func TestServeExactlyOneChunk(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/v.mp4": strings.Repeat("v", Chunk)})
	u := mustURL(t, s, "a", "/v.mp4")
	w := rangeGet(s, u, "bytes=0-")
	if w.Code != http.StatusPartialContent || w.Body.Len() != Chunk {
		t.Fatalf("got %d, %d bytes", w.Code, w.Body.Len())
	}
	if got := w.Header().Get("Content-Range"); got != "bytes 0-8388607/8388608" {
		t.Errorf("Content-Range %q", got)
	}
}

func TestHeadTellsTheWholeLength(t *testing.T) {
	s, u := bigServer(t)
	w := get(s, http.MethodHead, u)
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("got %d, %d bytes", w.Code, w.Body.Len())
	}
	if got := w.Header().Get("Content-Length"); got != strconv.Itoa(bigLen) {
		t.Errorf("Content-Length %q", got)
	}
	if got := w.Header().Get("Accept-Ranges"); got != "bytes" {
		t.Errorf("Accept-Ranges %q", got)
	}
}

func TestMethods(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	u := mustURL(t, s, "a", "/p.png")
	if w := get(s, http.MethodPost, u); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	if w := get(s, http.MethodHead, u); w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Errorf("HEAD: %d %q", w.Code, w.Body.String())
	}
}

func TestLockedRefuses(t *testing.T) {
	s, g := newServer(t, map[string]string{"/p.png": "picture"})
	u := mustURL(t, s, "a", "/p.png")
	g.locked = true
	if _, err := s.URL("a", "/p.png"); err == nil {
		t.Error("URL while locked: no error")
	}
	if w := get(s, http.MethodGet, u); w.Code != http.StatusForbidden || w.Body.Len() != 0 {
		t.Errorf("GET while locked: %d %q", w.Code, w.Body.String())
	}
}

func TestForgetOnDisconnect(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	ua, ub := mustURL(t, s, "a", "/p.png"), mustURL(t, s, "b", "/p.png")
	s.Observe(events.ConnStatus, conn.Status{ServerID: "a", State: conn.StateConnected})
	if w := get(s, http.MethodGet, ua); w.Code != http.StatusOK {
		t.Fatalf("connected status forgot a: %d", w.Code)
	}
	s.Observe(events.ConnStatus, conn.Status{ServerID: "a", State: conn.StateReconnecting})
	if w := get(s, http.MethodGet, ua); w.Code != http.StatusNotFound {
		t.Errorf("a after disconnect: %d", w.Code)
	}
	if w := get(s, http.MethodGet, ub); w.Code != http.StatusOK {
		t.Errorf("b after a's disconnect: %d", w.Code)
	}
}

func TestForgetOnLock(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	ua, ub := mustURL(t, s, "a", "/p.png"), mustURL(t, s, "b", "/p.png")
	s.Observe(events.LockState, lock.State{Locked: false})
	if w := get(s, http.MethodGet, ua); w.Code != http.StatusOK {
		t.Fatalf("unlocked state forgot a: %d", w.Code)
	}
	s.Observe(events.LockState, lock.State{Locked: true})
	for _, u := range []string{ua, ub} {
		if w := get(s, http.MethodGet, u); w.Code != http.StatusNotFound {
			t.Errorf("%s after lock: %d", u, w.Code)
		}
	}
}

func TestObserveIgnoresOtherEvents(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	u := mustURL(t, s, "a", "/p.png")
	s.Observe(events.ConnStatus, "not a status")
	s.Observe("other:event", lock.State{Locked: true})
	if w := get(s, http.MethodGet, u); w.Code != http.StatusOK {
		t.Fatalf("got %d", w.Code)
	}
}

func TestRelease(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	u, keep := mustURL(t, s, "a", "/p.png"), mustURL(t, s, "a", "/p.png")
	s.Release(u)
	if w := get(s, http.MethodGet, u); w.Code != http.StatusNotFound {
		t.Errorf("released: %d", w.Code)
	}
	if w := get(s, http.MethodGet, keep); w.Code != http.StatusOK {
		t.Errorf("other token: %d", w.Code)
	}
}

func TestMissingAndDirectory(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/d.png": "<dir>"})
	if w := get(s, http.MethodGet, mustURL(t, s, "a", "/d.png")); w.Code != http.StatusNotFound {
		t.Errorf("directory: %d", w.Code)
	}
	if w := get(s, http.MethodGet, mustURL(t, s, "a", "/gone.png")); w.Code != http.StatusNotFound {
		t.Errorf("missing: %d", w.Code)
	}
}

func TestNoConnection(t *testing.T) {
	s := New(noConn{}, &gate{}, slog.New(slog.DiscardHandler))
	if w := get(s, http.MethodGet, mustURL(t, s, "a", "/p.png")); w.Code != http.StatusBadGateway {
		t.Errorf("got %d", w.Code)
	}
}

func TestRangeStillWorks(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "0123456789"})
	r := httptest.NewRequest(http.MethodGet, mustURL(t, s, "a", "/p.png"), nil)
	r.Header.Set("Range", "bytes=2-4")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	body, _ := io.ReadAll(w.Body)
	if w.Code != http.StatusPartialContent || string(body) != "234" {
		t.Fatalf("got %d %q", w.Code, body)
	}
}

// lockingGate locks the app while URL is between its lock check and
// registering the token, the way a lock from another goroutine could.
type lockingGate struct{ s *Server }

func (g *lockingGate) Check() error {
	if g.s != nil {
		s := g.s
		g.s = nil
		s.Observe(events.LockState, lock.State{Locked: true})
	}
	return nil
}

func TestLockDuringURLForgetsTheNewToken(t *testing.T) {
	g := &lockingGate{}
	s := New(conns{memSFTP(t, map[string]string{"/p.png": "picture"})}, g, slog.New(slog.DiscardHandler))
	g.s = s
	u, err := s.URL("a", "/p.png")
	if err == nil {
		if w := get(s, http.MethodGet, u); w.Code != http.StatusNotFound {
			t.Fatalf("token made across a lock still serves: %d", w.Code)
		}
	}
}

func TestMiddlewareRoutesMediaFirst(t *testing.T) {
	s, _ := newServer(t, map[string]string{"/p.png": "picture"})
	assets := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "index.html")
	})
	h := s.Middleware(assets)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, mustURL(t, s, "a", "/p.png"), nil))
	if w.Body.String() != "picture" {
		t.Errorf("/media/ went to %q", w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if w.Body.String() != "index.html" {
		t.Errorf("other paths went to %q", w.Body.String())
	}
}
