package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"davish/internal/filevault"
)

// shut is a server nobody has given a password yet.
func shut(t *testing.T, c Caller) *Server {
	t.Helper()
	return New(Config{
		Door:   filevault.New(t.TempDir()),
		Assets: fstest.MapFS{"index.html": {Data: []byte("<p>davish")}},
		Start:  func() (Caller, func(http.Handler) http.Handler, error) { return c, nil, nil },
	})
}

// knock posts passwords as the page does.
func knock(t *testing.T, ts *httptest.Server, path string, want int, body map[string]string) answer {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(ts.URL+path, "text/plain", bytes.NewReader(b)) //nolint:noctx,gosec // a test server
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck // read below
	var a answer
	if err := json.NewDecoder(res.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s: %d %+v, want %d", path, res.StatusCode, a, want)
	}
	return a
}

func TestPasswordOpensTheCalls(t *testing.T) {
	c := &calls{}
	s := shut(t, c)
	started := 0
	s.cfg.Start = func() (Caller, func(http.Handler) http.Handler, error) {
		if started++; started == 1 {
			return nil, nil, errors.New("no")
		}
		return c, nil, nil
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	defer s.Close()
	state := func() bool {
		b, _ := io.ReadAll(send(t, "GET", ts.URL+"/api/session", nil).Body) //nolint:bodyclose // send closes it
		return strings.Contains(string(b), `"new":true`)
	}
	token = ""
	if !state() {
		t.Error("no password yet, but not new")
	}
	if got := send(t, "POST", ts.URL+"/api/call/Do", nil).StatusCode; got != 401 { //nolint:bodyclose // send closes it
		t.Errorf("an empty token before the password: %d", got)
	}
	knock(t, ts, "/api/session", 400, map[string]string{"new": "short"})
	if started != 0 || !state() {
		t.Error("a refused password started the app")
	}
	// The app failed to start: the password stays set, and opens it later.
	if a := knock(t, ts, "/api/session", 500, map[string]string{"new": password}); a.Token != "" {
		t.Error("a token without an app")
	}
	if state() {
		t.Error("still new")
	}
	knock(t, ts, "/api/session", 409, map[string]string{"new": "someone else's"})
	if a := knock(t, ts, "/api/session", 403, map[string]string{"password": "wrong horse"}); a.Error != "wrong" || a.Token != "" {
		t.Errorf("%+v", a)
	}
	token = knock(t, ts, "/api/session", 200, map[string]string{"password": password}).Token
	if got := send(t, "POST", ts.URL+"/api/call/Do", nil).StatusCode; got != 200 || len(token) != 43 { //nolint:bodyclose // send closes it
		t.Errorf("%d with a token of %d", got, len(token))
	}
	if again := knock(t, ts, "/api/session", 200, map[string]string{"password": password}).Token; again != token || started != 2 {
		t.Errorf("a second tab ended the first, or started the app again (%d)", started)
	}
}

func TestPasswordIsNotAskedByAnotherSite(t *testing.T) {
	ts := httptest.NewServer(shut(t, &calls{}).Handler())
	defer ts.Close()
	for _, p := range []string{"/api/session", "/api/password"} {
		for k, v := range map[string]string{"Origin": "http://localhost:1", "Sec-Fetch-Site": "same-site"} {
			if got := send(t, "POST", ts.URL+p, func(r *http.Request) { r.Header.Set(k, v) }).StatusCode; got != 403 { //nolint:bodyclose // send closes it
				t.Errorf("%s with %s: %d", p, k, got)
			}
		}
	}
}

func TestWrongPasswordsWait(t *testing.T) {
	s, _, ts := start(t)
	for range freeTries {
		knock(t, ts, "/api/session", 403, map[string]string{"password": "wrong horse"})
	}
	for _, p := range []string{"/api/session", "/api/password"} {
		if a := knock(t, ts, p, 429, map[string]string{"password": password, "new": ""}); a.Wait != 1 {
			t.Errorf("%s: wait = %d", p, a.Wait)
		}
	}
	// The wait doubles and stops at maxWait, however many there were.
	s.door.wrong, s.door.until = 90, time.Time{}
	knock(t, ts, "/api/session", 403, map[string]string{"password": "wrong horse"})
	if left := time.Until(s.door.until); left <= maxWait-5*time.Second || left > maxWait {
		t.Errorf("wait = %v", left)
	}
	s.door.until = time.Time{}
	knock(t, ts, "/api/session", 200, map[string]string{"password": password})
	knock(t, ts, "/api/session", 403, map[string]string{"password": "wrong horse"})
	knock(t, ts, "/api/session", 200, map[string]string{"password": password})
}

func TestChangedPasswordEndsOtherSessions(t *testing.T) {
	_, _, ts := start(t)
	old := token
	events := send(t, "GET", ts.URL+"/api/events", nil).Body //nolint:bodyclose // send closes it
	knock(t, ts, "/api/password", 403, map[string]string{"password": "wrong horse", "new": "next password"})
	knock(t, ts, "/api/password", 400, map[string]string{"password": password, "new": "short"})
	if got := send(t, "POST", ts.URL+"/api/call/Do", nil).StatusCode; got != 200 { //nolint:bodyclose // send closes it
		t.Errorf("a refused change ended the session: %d", got)
	}
	a := knock(t, ts, "/api/password", 200, map[string]string{"password": password, "new": "next password"})
	if _, err := io.ReadAll(events); err != nil { // ends only when the stream does
		t.Error(err)
	}
	if got := send(t, "POST", ts.URL+"/api/call/Do", nil).StatusCode; got != 401 || a.Token == old { //nolint:bodyclose // send closes it
		t.Errorf("the old token still works: %d", got)
	}
	token = a.Token
	if got := send(t, "POST", ts.URL+"/api/call/Do", nil).StatusCode; got != 200 { //nolint:bodyclose // send closes it
		t.Errorf("the new token: %d", got)
	}
	knock(t, ts, "/api/session", 403, map[string]string{"password": password})
	knock(t, ts, "/api/session", 200, map[string]string{"password": "next password"})
}
