package webui

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// spooled is a signed-in server with a spool; asked receives its events.
func spooled(t *testing.T) (*Spool, *httptest.Server, <-chan any) {
	t.Helper()
	asked := make(chan any, 8)
	sp, err := NewSpool(t.Context(), filepath.Join(t.TempDir(), "spool"),
		func(_ string, p any) { asked <- p }, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	s := shut(t, &calls{})
	s.cfg.Files = sp
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	t.Cleanup(s.Close)
	token = knock(t, ts, "/api/session", 200, map[string]string{"new": password}).Token
	return sp, ts, asked
}

// do sends a request as the page does and returns the answer's body.
func do(t *testing.T, method, url, body string, want int) string {
	t.Helper()
	res := send(t, method, url, func(r *http.Request) { //nolint:bodyclose // send closes it
		r.Body = io.NopCloser(strings.NewReader(body))
		r.ContentLength = int64(len(body))
	})
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s = %d %s, want %d", method, url, res.StatusCode, b, want)
	}
	return string(b)
}

func TestPickedFilesReachTheCall(t *testing.T) {
	sp, ts, asked := spooled(t)
	got := make(chan []string, 1)
	go func() {
		paths, err := sp.PickFiles([]string{".txt"}, true)
		if err != nil {
			t.Error(err)
		}
		got <- paths
	}()
	ask := (<-asked).(pickAsk) //nolint:errcheck // the only event here
	if !ask.Many || ask.Folder || ask.Accept[0] != ".txt" {
		t.Fatalf("ask = %+v", ask)
	}
	do(t, "PUT", ts.URL+"/api/pick/"+ask.ID+"?path=a%20b.txt", "one", 204)
	do(t, "PUT", ts.URL+"/api/pick/"+ask.ID+"?path=c.txt", "two", 204)
	do(t, "POST", ts.URL+"/api/pick/"+ask.ID, "", 200)
	paths := <-got
	if len(paths) != 2 || filepath.Base(paths[0]) != "a b.txt" {
		t.Fatalf("paths = %q", paths)
	}
	if fi, err := os.Stat(paths[1]); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644) {
		t.Errorf("mode = %v, %v; an upload would pass it on", fi.Mode(), err)
	}
	if b, err := os.ReadFile(paths[1]); err != nil || string(b) != "two" {
		t.Errorf("read %q, %v", b, err)
	}
	do(t, "PUT", ts.URL+"/api/pick/"+ask.ID+"?path=late.txt", "x", 404)
}

func TestAPickedFolderKeepsItsTree(t *testing.T) {
	sp, ts, asked := spooled(t)
	got := make(chan string, 1)
	go func() {
		p, err := sp.PickFolder()
		if err != nil {
			t.Error(err)
		}
		got <- p
	}()
	ask := (<-asked).(pickAsk) //nolint:errcheck // the only event here
	for _, f := range []string{"site/index.html", "site/css/a.css"} {
		do(t, "PUT", ts.URL+"/api/pick/"+ask.ID+"?path="+f, f, 204)
	}
	do(t, "POST", ts.URL+"/api/pick/"+ask.ID, "", 200)
	dir := <-got
	b, err := os.ReadFile(filepath.Join(dir, "css", "a.css")) //nolint:gosec // the test's own folder
	if err != nil || string(b) != "site/css/a.css" {
		t.Errorf("read %q, %v", b, err)
	}
}

func TestACanceledPickIsEmpty(t *testing.T) {
	sp, ts, asked := spooled(t)
	got := make(chan []string, 1)
	go func() {
		paths, err := sp.PickFiles(nil, false)
		if err != nil {
			t.Error(err)
		}
		got <- paths
	}()
	ask := (<-asked).(pickAsk) //nolint:errcheck // the only event here
	do(t, "POST", ts.URL+"/api/pick/"+ask.ID, "", 200)
	if paths := <-got; len(paths) != 0 {
		t.Errorf("paths = %q", paths)
	}
}

func TestAnUnreadableFileEndsThePick(t *testing.T) {
	sp, ts, asked := spooled(t)
	got := make(chan error, 1)
	go func() { _, err := sp.PickFiles(nil, false); got <- err }()
	ask := (<-asked).(pickAsk) //nolint:errcheck // the only event here
	do(t, "POST", ts.URL+"/api/pick/"+ask.ID+"?failed", "", 200)
	if err := <-got; err == nil {
		t.Error("the call does not say that the file was unreadable")
	}
}

func TestAPickStaysInItsFolder(t *testing.T) {
	sp, ts, _ := spooled(t)
	for _, bad := range []string{"", "..", "../x", "a/../../x", "/etc/x", "a//b", `a%5Cb`, "a%00b"} {
		id := do(t, "POST", ts.URL+"/api/pick", "", 200)
		do(t, "PUT", ts.URL+"/api/pick/"+id+"?path="+bad, "x", 507)
		if sp.find(id) != nil {
			t.Errorf("%q: the pick is still open", bad)
		}
	}
	ents, err := os.ReadDir(sp.dir)
	if err != nil || len(ents) != 1 {
		t.Errorf("left behind: %v, %v", ents, err)
	}
}

func TestASavedFileComesOnce(t *testing.T) {
	sp, ts, asked := spooled(t)
	p, err := sp.Save("báo cáo.csv")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("a,b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sp.Deliver(p); err != nil {
		t.Fatal(err)
	}
	id := (<-asked).(string) //nolint:errcheck // the only event here
	ticket := do(t, "POST", ts.URL+"/api/file/"+id, "", 200)
	do(t, "POST", ts.URL+"/api/file/"+id, "", 404)
	link := ts.URL + "/download/" + ticket
	res := send(t, "GET", link, func(r *http.Request) { r.Header.Del("Authorization") }) //nolint:bodyclose // send closes it
	b, err := io.ReadAll(res.Body)
	if err != nil || string(b) != "a,b" {
		t.Errorf("got %q, %v", b, err)
	}
	if d := res.Header.Get("Content-Disposition"); !strings.HasPrefix(d, "attachment;") || !strings.Contains(d, "b%C3%A1o") {
		t.Errorf("disposition = %q", d)
	}
	do(t, "GET", link, "", 404)
}

func TestAFolderComesAsAZipWithoutLinks(t *testing.T) {
	sp, ts, asked := spooled(t)
	dir := filepath.Join(sp.DownloadDir(), "logs")
	if err := os.MkdirAll(filepath.Join(dir, "old"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old", "a.log"), []byte("line"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(dir, "out")); err != nil {
		t.Skip("no links here:", err)
	}
	if err := sp.Deliver(dir); err != nil {
		t.Fatal(err)
	}
	id := (<-asked).(string) //nolint:errcheck // the only event here
	b := do(t, "GET", ts.URL+"/download/"+do(t, "POST", ts.URL+"/api/file/"+id, "", 200), "", 200)
	z, err := zip.NewReader(bytes.NewReader([]byte(b)), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	if got, _ := json.Marshal(names); string(got) != `["logs/","logs/old/","logs/old/a.log"]` {
		t.Errorf("zip holds %s", got)
	}
}

func TestOnlyTheSpoolIsDelivered(t *testing.T) {
	sp, _, _ := spooled(t)
	out := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(out, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{out, sp.dir, filepath.Join(sp.dir, "..", "x"), "", filepath.Join(sp.dir, "gone")} {
		if sp.Deliver(p) == nil {
			t.Errorf("delivered %q", p)
		}
	}
}

func TestFilesNeedTheToken(t *testing.T) {
	_, ts, _ := spooled(t)
	for _, r := range [][2]string{{"POST", "/api/pick"}, {"PUT", "/api/pick/x?path=a"}, {"POST", "/api/pick/x"}, {"POST", "/api/file/x"}} {
		res := send(t, r[0], ts.URL+r[1], func(r *http.Request) { r.Header.Del("Authorization") }) //nolint:bodyclose // send closes it
		if res.StatusCode != 401 {
			t.Errorf("%s %s = %d", r[0], r[1], res.StatusCode)
		}
	}
}

func TestStoppingEndsAnOpenPick(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	sp, err := NewSpool(ctx, filepath.Join(t.TempDir(), "s"), func(string, any) { stop() }, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _, _ = sp.PickFolder(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the pick outlived Davish")
	}
}
