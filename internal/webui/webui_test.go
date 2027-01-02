package webui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const password = "correct horse"

// token is the one start got for its server; the tests here do not run in
// parallel.
var token string

type calls struct {
	mu   sync.Mutex
	seen []string
}

func (c *calls) Call(method string, args []byte) ([]byte, error) {
	c.mu.Lock()
	c.seen = append(c.seen, method+string(args))
	c.mu.Unlock()
	switch method {
	case "Fail":
		return nil, errors.New(`{"code":"X","message":"no"}`)
	case "Slow":
		time.Sleep(300 * time.Millisecond)
	}
	return []byte(`"ok"`), nil
}

func start(t *testing.T) (*Server, *calls, *httptest.Server) {
	t.Helper()
	c := &calls{}
	s := shut(t, c)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(s.Close)
	token = knock(t, ts, "/api/session", 200, map[string]string{"new": password}).Token
	return s, c, ts
}

func send(t *testing.T, method, url string, edit func(*http.Request)) *http.Response {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(`[1]`))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+token)
	if edit != nil {
		edit(r)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func TestCallNeedsTokenAndLocalPage(t *testing.T) {
	_, c, ts := start(t)
	port := ts.URL[strings.LastIndex(ts.URL, ":"):]
	for _, tc := range []struct {
		name string
		edit func(*http.Request)
		want int
	}{
		{"no token", func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		{"wrong token", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token[1:]+"x") }, 401},
		{"token without Bearer", func(r *http.Request) { r.Header.Set("Authorization", token) }, 401},
		{"rebound name", func(r *http.Request) { r.Host = "evil.example" + port }, 421},
		{"name that starts like localhost", func(r *http.Request) { r.Host = "localhost.evil.example" + port }, 421},
		{"LAN address", func(r *http.Request) { r.Host = "192.168.1.5" + port }, 421},
		{"no host", func(r *http.Request) { r.Host = port }, 421},
		{"another site", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403},
		{"another port of localhost", func(r *http.Request) { r.Header.Set("Origin", "http://localhost:1") }, 403},
		{"sandboxed page", func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		{"cross-site without Origin", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := send(t, "POST", ts.URL+"/api/call/Do", tc.edit).StatusCode; got != tc.want { //nolint:bodyclose // send closes it
				t.Errorf("status = %d, want %d", got, tc.want)
			}
		})
	}
	if len(c.seen) != 0 {
		t.Fatalf("refused requests ran %q", c.seen)
	}
	res := send(t, "POST", ts.URL+"/api/call/Do", func(r *http.Request) { //nolint:bodyclose // send closes it
		r.Host = "localhost" + port
		r.Header.Set("Origin", "http://localhost"+port)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	})
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || string(b) != `"ok"` || c.seen[0] != "Do[1]" {
		t.Errorf("own page: %d %s %q", res.StatusCode, b, c.seen)
	}
	if send(t, "GET", ts.URL+"/api/call/Do", nil).StatusCode == 200 { //nolint:bodyclose // send closes it
		t.Error("a call ran on GET")
	}
}

func TestFailedCallCarriesItsError(t *testing.T) {
	_, _, ts := start(t)
	res := send(t, "POST", ts.URL+"/api/call/Fail", nil) //nolint:bodyclose // send closes it
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusUnprocessableEntity || string(b) != `{"code":"X","message":"no"}` {
		t.Errorf("%d %s", res.StatusCode, b)
	}
}

func TestPagesCarryThePolicyAndNotTheToken(t *testing.T) {
	_, _, ts := start(t)
	for _, p := range []string{"/", "/signin", "/signin.js"} {
		res := send(t, "GET", ts.URL+p, func(r *http.Request) { r.Header.Del("Authorization") }) //nolint:bodyclose // send closes it
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || strings.Contains(string(b), token) {
			t.Errorf("%s: %d %s", p, res.StatusCode, b)
		}
		if !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s: no policy", p)
		}
	}
}

// read returns the next n events as "id name data".
func read(t *testing.T, r *bufio.Reader, n int) []string {
	t.Helper()
	var out []string
	for len(out) < n {
		var ev []string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatalf("after %q: %v", out, err)
			}
			if line = strings.TrimSpace(line); line == "" {
				break
			}
			_, v, _ := strings.Cut(line, ": ")
			ev = append(ev, v)
		}
		out = append(out, strings.Join(ev, " "))
	}
	return out
}

func TestEventsResumeWhereTheyStopped(t *testing.T) {
	s, _, ts := start(t)
	s.Emit("old", 1)
	r := bufio.NewReader(send(t, "GET", ts.URL+"/api/events", nil).Body) //nolint:bodyclose // send closes it
	if got := read(t, r, 1)[0]; got != "1 hello null" {
		t.Fatalf("first = %q", got)
	}
	s.Emit("term:data", map[string]string{"b64": "a\nb"})
	s.Emit("x", 2)
	if got := read(t, r, 2); got[0] != `2 term:data {"b64":"a\nb"}` || got[1] != "3 x 2" {
		t.Fatalf("got %q", got)
	}
	r = bufio.NewReader(send(t, "GET", ts.URL+"/api/events?after=2", nil).Body) //nolint:bodyclose // send closes it
	if got := read(t, r, 2); got[1] != "3 x 2" {
		t.Errorf("resumed with %q", got)
	}
	// A number from before a restart.
	r = bufio.NewReader(send(t, "GET", ts.URL+"/api/events?after=99", nil).Body) //nolint:bodyclose // send closes it
	if got := read(t, r, 2); got[1] != "0 reset null" {
		t.Errorf("unknown number: %q", got)
	}
}

func TestHubForgetsTheOldest(t *testing.T) {
	h := newHub(10)
	for i := range 5 {
		h.add("e", fmt.Appendf(nil, "%04d", i))
	}
	if _, _, ok := h.after(1); ok {
		t.Error("forgotten events were not reported")
	}
	evs, _, ok := h.after(3)
	if !ok || len(evs) != 2 || string(evs[1].data) != "0004" {
		t.Errorf("evs = %v, ok = %v", evs, ok)
	}
}

func TestShutdownDoesNotWaitForStreams(t *testing.T) {
	s := shut(t, &calls{})
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	token = knock(t, ts, "/api/session", 200, map[string]string{"new": password}).Token
	read(t, bufio.NewReader(send(t, "GET", ts.URL+"/api/events", nil).Body), 1) //nolint:bodyclose // send closes it
	s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := ts.Config.Shutdown(ctx); err != nil {
		t.Error(err)
	}
}

// A call that takes long must not hold its connection.
func TestSlowCallIsFetchedWhenDone(t *testing.T) {
	_, _, ts := start(t)
	ev := bufio.NewReader(send(t, "GET", ts.URL+"/api/events", nil).Body) //nolint:bodyclose // send closes it
	read(t, ev, 1)
	res := send(t, "POST", ts.URL+"/api/call/Slow", nil) //nolint:bodyclose // send closes it
	id, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusAccepted || len(id) < 20 {
		t.Fatalf("%d %q", res.StatusCode, id)
	}
	if got := read(t, ev, 1)[0]; got != `1 web:done "`+string(id)+`"` {
		t.Fatalf("event = %q", got)
	}
	url := ts.URL + "/api/result/" + string(id)
	if got := send(t, "GET", url, func(r *http.Request) { r.Header.Del("Authorization") }).StatusCode; got != 401 { //nolint:bodyclose // send closes it
		t.Errorf("without the token: %d", got)
	}
	res = send(t, "GET", url, nil) //nolint:bodyclose // send closes it
	if b, _ := io.ReadAll(res.Body); res.StatusCode != 200 || string(b) != `"ok"` {
		t.Errorf("result: %d %s", res.StatusCode, b)
	}
	if got := send(t, "GET", url, nil).StatusCode; got != 404 { //nolint:bodyclose // send closes it
		t.Errorf("fetched twice: %d", got)
	}
}

func TestResultNobodyFetchesIsForgotten(t *testing.T) {
	p := newPending()
	p.put("a", result{}, time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	if _, ok := p.take("a"); ok {
		t.Error("still there")
	}
}
