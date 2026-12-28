package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"davish/internal/apperr"
)

type progress struct{ last Progress }

func (p *progress) Emit(_ string, v any) { p.last = v.(Progress) }

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body)) //nolint:errcheck,gosec
	}
	tw.Close() //nolint:errcheck,gosec
	gz.Close() //nolint:errcheck,gosec
	return buf.Bytes()
}

func zipOf(t *testing.T, files map[string]string, links map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		h := &zip.FileHeader{Name: name}
		h.SetMode(0o755)
		w, _ := zw.CreateHeader(h)
		w.Write([]byte(body)) //nolint:errcheck,gosec
	}
	for name, target := range links {
		h := &zip.FileHeader{Name: name}
		h.SetMode(os.ModeSymlink | 0o777)
		w, _ := zw.CreateHeader(h)
		w.Write([]byte(target)) //nolint:errcheck,gosec
	}
	zw.Close() //nolint:errcheck,gosec
	return buf.Bytes()
}

// fakeGitHub serves one release with archive under assetName, its checksum
// list signed by priv (or a broken signature when tamper).
func fakeGitHub(t *testing.T, version, assetName string, archive []byte, priv ed25519.PrivateKey, tamper bool) *httptest.Server {
	t.Helper()
	srv, _ := flakyGitHub(t, version, assetName, archive, priv, tamper, 0, 0)
	return srv
}

// flakyGitHub is fakeGitHub whose github.com links answer browserStatus and
// API links apiStatus when not 0. hits counts requests per path.
func flakyGitHub(t *testing.T, version, assetName string, archive []byte, priv ed25519.PrivateKey, tamper bool, browserStatus, apiStatus int) (*httptest.Server, *sync.Map) {
	t.Helper()
	hits := &sync.Map{}
	sum := sha256.Sum256(archive)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + assetName + "\n")
	sig := ed25519.Sign(priv, sums)
	if tamper {
		archive = append([]byte{}, archive...)
		archive[len(archive)/2] ^= 0xff
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{ //nolint:errcheck,gosec // test server
			"tag_name": "v" + version, "body": "notes", "html_url": srv.URL + "/page",
			"assets": []map[string]any{
				{"name": assetName, "browser_download_url": srv.URL + "/a/" + assetName, "url": srv.URL + "/api/" + assetName, "size": len(archive)},
				{"name": sumsName, "browser_download_url": srv.URL + "/a/" + sumsName, "url": srv.URL + "/api/" + sumsName},
				{"name": sigName, "browser_download_url": srv.URL + "/a/" + sigName, "url": srv.URL + "/api/" + sigName},
			},
		})
	})
	files := map[string][]byte{assetName: archive, sumsName: sums, sigName: []byte(base64.StdEncoding.EncodeToString(sig))}
	for name, body := range files {
		serve := func(prefix string, status int) {
			mux.HandleFunc(prefix+name, func(w http.ResponseWriter, r *http.Request) {
				n, _ := hits.LoadOrStore(r.URL.Path, new(atomic.Int32))
				n.(*atomic.Int32).Add(1)
				switch {
				case status != 0:
					w.WriteHeader(status)
				case prefix == "/api/" && r.Header.Get("Accept") != "application/octet-stream":
					w.Write([]byte(`{"name":"metadata, not the file"}`)) //nolint:errcheck,gosec // test server
				default:
					w.Write(body) //nolint:errcheck,gosec // test server
				}
			})
		}
		serve("/a/", browserStatus)
		serve("/api/", apiStatus)
	}
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, hits
}

func hitCount(hits *sync.Map, path string) int32 {
	if n, ok := hits.Load(path); ok {
		return n.(*atomic.Int32).Load()
	}
	return 0
}

func service(_ *testing.T, srv *httptest.Server, pub ed25519.PublicKey, goos, exe string) (*Service, *progress) {
	p := &progress{}
	s := New("1.1.0", p, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		API: srv.URL, Repo: "o/r", GOOS: goos, Retry: []time.Duration{time.Millisecond},
		PublicKey:  base64.StdEncoding.EncodeToString(pub),
		Executable: func() (string, error) { return exe, nil },
	})
	return s, p
}

func code(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.10.0", "1.9.2", true}, {"v1.1.0", "1.1.0", false}, {"1.1.1", "1.1.0", true}, {"1.0.9", "1.1.0", false}, {"2.0.0-rc1", "1.9.0", true}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestLinuxUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-linux-amd64.tar.gz"
	srv := fakeGitHub(t, "1.2.0", name, tarGz(t, map[string]string{"Davish": "new binary"}), priv, false)
	dir := t.TempDir()
	exe := filepath.Join(dir, "Davish")
	os.WriteFile(exe, []byte("old binary"), 0o755) //nolint:errcheck,gosec
	s, p := service(t, srv, pub, "linux", exe)

	st, err := s.Check(context.Background())
	if err != nil || !st.Available || st.Latest.Version != "1.2.0" || !st.Latest.Signed {
		t.Fatalf("check = %+v, %v", st, err)
	}
	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new binary" { //nolint:gosec // test temp dir
		t.Errorf("app = %q", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old binary" { //nolint:gosec // test temp dir
		t.Errorf("old = %q", b)
	}
	// Windows has no execute bit; the Linux install is tested there anyway.
	if fi, _ := os.Stat(exe); runtime.GOOS != "windows" && fi.Mode()&0o100 == 0 {
		t.Error("new binary is not executable")
	}
	if p.last.Done == 0 || p.last.Done != p.last.Total || !s.Ready() {
		t.Errorf("progress = %+v, ready = %v", p.last, s.Ready())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".davish-update-*")); len(left) != 0 {
		t.Errorf("staging left behind: %v", left)
	}
	Cleanup("linux", func() (string, error) { return exe, nil })
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Error("old copy not cleaned up")
	}
}

func TestMacBundleUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-macos-universal.zip"
	archive := zipOf(t,
		map[string]string{"Davish.app/Contents/MacOS/Davish": "new", "Davish.app/Contents/Info.plist": "plist", "__MACOSX/._x": "junk"},
		map[string]string{"Davish.app/Contents/Current": "MacOS"})
	srv := fakeGitHub(t, "1.2.0", name, archive, priv, false)
	apps := t.TempDir()
	exe := filepath.Join(apps, "Davish.app", "Contents", "MacOS", "Davish")
	os.MkdirAll(filepath.Dir(exe), 0o755)   //nolint:errcheck,gosec
	os.WriteFile(exe, []byte("old"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "darwin", exe)
	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" { //nolint:gosec // test temp dir
		t.Errorf("binary = %q", b)
	}
	if l, _ := os.Readlink(filepath.Join(apps, "Davish.app", "Contents", "Current")); l != "MacOS" {
		t.Errorf("symlink = %q", l)
	}
	if _, err := os.Stat(filepath.Join(apps, "Davish.app.old", "Contents", "MacOS", "Davish")); err != nil {
		t.Error("old bundle not kept")
	}
	if _, err := os.Stat(filepath.Join(apps, "__MACOSX")); err == nil {
		t.Error("metadata unpacked")
	}
}

func TestRefusesTamperedOrForeignSignature(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-linux-amd64.tar.gz"
	archive := tarGz(t, map[string]string{"Davish": "new"})
	for label, c := range map[string]struct {
		key    ed25519.PublicKey
		tamper bool
	}{"tampered archive": {pub, true}, "other key": {func() ed25519.PublicKey { p, _, _ := ed25519.GenerateKey(rand.Reader); return p }(), false}} {
		srv := fakeGitHub(t, "1.2.0", name, archive, priv, c.tamper)
		exe := filepath.Join(t.TempDir(), "Davish")
		os.WriteFile(exe, []byte("old"), 0o755) //nolint:errcheck,gosec
		s, _ := service(t, srv, c.key, "linux", exe)
		if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateBadSignature {
			t.Errorf("%s: err = %v", label, err)
		}
		if b, _ := os.ReadFile(exe); string(b) != "old" { //nolint:gosec // test temp dir
			t.Errorf("%s: app replaced", label)
		}
	}
}

func TestExtractRefusesEscapes(t *testing.T) {
	for _, archive := range [][]byte{
		zipOf(t, map[string]string{"../evil": "x"}, nil),
		zipOf(t, nil, map[string]string{"Davish.app/l": "../../../etc"}),
	} {
		p := filepath.Join(t.TempDir(), "a.zip")
		os.WriteFile(p, archive, 0o600) //nolint:errcheck,gosec
		if err := extract(p, filepath.Join(t.TempDir(), "out")); err == nil {
			t.Error("escape accepted")
		}
	}
}

func TestOlderReleaseIsNotOffered(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := fakeGitHub(t, "1.0.0", "Davish-v1.0.0-linux-amd64.tar.gz", tarGz(t, map[string]string{"Davish": "x"}), priv, false)
	s, _ := service(t, srv, pub, "linux", "/nowhere/Davish")
	st, err := s.Check(context.Background())
	if err != nil || st.Available {
		t.Fatalf("%+v %v", st, err)
	}
	if err := s.Install(context.Background(), "1.0.0"); err == nil {
		t.Error("installed an older version")
	}
}

// A bundle whose program went away while it ran (wails dev cleaning up,
// a rebuild) is not touched: nothing is downloaded, nothing left behind.
func TestRefusesIncompleteRunningApp(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-macos-universal.zip"
	srv := fakeGitHub(t, "1.2.0", name, zipOf(t, map[string]string{"Davish.app/Contents/MacOS/Davish": "new"}, nil), priv, false)
	apps := t.TempDir()
	exe := filepath.Join(apps, "Davish.app", "Contents", "MacOS", "Davish")
	os.MkdirAll(filepath.Dir(exe), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "darwin", exe)
	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateBroken {
		t.Fatalf("err = %v", err)
	}
	entries, _ := os.ReadDir(apps)
	if len(entries) != 1 || entries[0].Name() != "Davish.app" {
		t.Errorf("left beside the app: %v", entries)
	}
}

// An archive without the program inside its bundle is never swapped in.
func TestRefusesIncompleteUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-macos-universal.zip"
	srv := fakeGitHub(t, "1.2.0", name, zipOf(t, map[string]string{"Davish.app/Contents/Info.plist": "plist"}, nil), priv, false)
	apps := t.TempDir()
	exe := filepath.Join(apps, "Davish.app", "Contents", "MacOS", "Davish")
	os.MkdirAll(filepath.Dir(exe), 0o755)   //nolint:errcheck,gosec
	os.WriteFile(exe, []byte("old"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "darwin", exe)
	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateBadSignature {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" { //nolint:gosec // test temp dir
		t.Errorf("binary = %q", b)
	}
	entries, _ := os.ReadDir(apps)
	if len(entries) != 1 {
		t.Errorf("left beside the app: %v", entries)
	}
}

func TestDevBuildDoesNotInstall(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := fakeGitHub(t, "1.2.0", "Davish-v1.2.0-linux-amd64.tar.gz", tarGz(t, map[string]string{"Davish": "new"}), priv, false)
	exe := filepath.Join(t.TempDir(), "Davish")
	os.WriteFile(exe, []byte("old"), 0o755) //nolint:errcheck,gosec
	s := New("1.1.0", &progress{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		API: srv.URL, Repo: "o/r", GOOS: "linux", Dev: true,
		PublicKey:  base64.StdEncoding.EncodeToString(pub),
		Executable: func() (string, error) { return exe, nil },
	})
	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateDevBuild {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" { //nolint:gosec // test temp dir
		t.Errorf("binary = %q", b)
	}
}

// A build for an app store never asks GitHub, so it can neither offer nor
// download a new version.
func TestOffNeitherChecksNorInstalls(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer srv.Close()
	s := New("1.1.0", &progress{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		API: srv.URL, Repo: "o/r", GOOS: "android", Off: true,
	})
	if st, err := s.Check(context.Background()); code(err) != apperr.UpdateUnavailable || st.Available {
		t.Errorf("Check = %+v, %v", st, err)
	}
	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateUnavailable {
		t.Errorf("Install: %v", err)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("asked GitHub %d times", n)
	}
}

func TestCleanupRemovesStaleStaging(t *testing.T) {
	apps := t.TempDir()
	exe := filepath.Join(apps, "Davish.app", "Contents", "MacOS", "Davish")
	os.MkdirAll(filepath.Dir(exe), 0o755) //nolint:errcheck,gosec
	for _, d := range []string{"Davish.app.old/Contents", ".davish-update-1/new", ".davish-update-2"} {
		os.MkdirAll(filepath.Join(apps, d), 0o755) //nolint:errcheck,gosec
	}
	old := time.Now().Add(-2 * staleStage)
	os.Chtimes(filepath.Join(apps, ".davish-update-1"), old, old) //nolint:errcheck,gosec
	Cleanup("darwin", func() (string, error) { return exe, nil })
	var left []string
	entries, _ := os.ReadDir(apps)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if strings.Join(left, ",") != ".davish-update-2,Davish.app" {
		t.Errorf("left = %v", left)
	}
}

func TestDownloadFallsBackToAPIWhenGitHubFails(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-linux-amd64.tar.gz"
	srv, hits := flakyGitHub(t, "1.2.0", name, tarGz(t, map[string]string{"Davish": "new binary"}), priv, false, http.StatusGatewayTimeout, 0)
	exe := filepath.Join(t.TempDir(), "Davish")
	os.WriteFile(exe, []byte("old binary"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "linux", exe)

	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new binary" { //nolint:gosec // test temp dir
		t.Errorf("app = %q", b)
	}
	// One try and one retry on the github.com link, then the API link.
	if got := hitCount(hits, "/a/"+name); got != 2 {
		t.Errorf("github.com link tried %d times, want 2", got)
	}
	if got := hitCount(hits, "/api/"+name); got != 1 {
		t.Errorf("API link tried %d times, want 1", got)
	}
}

func TestDownloadFailsWhenBothLinksFail(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-linux-amd64.tar.gz"
	srv, _ := flakyGitHub(t, "1.2.0", name, tarGz(t, map[string]string{"Davish": "new"}), priv, false, http.StatusServiceUnavailable, http.StatusBadGateway)
	exe := filepath.Join(t.TempDir(), "Davish")
	os.WriteFile(exe, []byte("old binary"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "linux", exe)

	err := s.Install(context.Background(), "1.2.0")
	if code(err) != apperr.UpdateDownloadFailed || !strings.Contains(err.Error(), "502") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old binary" { //nolint:gosec // test temp dir
		t.Errorf("app changed to %q", b)
	}
}

func TestDownloadDoesNotRetryNotFound(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-linux-amd64.tar.gz"
	srv, hits := flakyGitHub(t, "1.2.0", name, tarGz(t, map[string]string{"Davish": "new"}), priv, false, http.StatusNotFound, http.StatusNotFound)
	exe := filepath.Join(t.TempDir(), "Davish")
	os.WriteFile(exe, []byte("old binary"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "linux", exe)

	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateDownloadFailed {
		t.Fatalf("err = %v", err)
	}
	if got := hitCount(hits, "/a/"+sumsName); got != 1 {
		t.Errorf("github.com link tried %d times on 404, want 1", got)
	}
}

// The Linux archive also holds the icon and the script that adds Davish to
// the application menu (#305). An update swaps in the binary alone and writes
// nothing else next to the app.
func TestLinuxUpdateIgnoresTheFilesBesideTheBinary(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-linux-amd64.tar.gz"
	archive := tarGz(t, map[string]string{
		"Davish": "new binary", "davish.png": "icon", "install-desktop.sh": "#!/bin/sh\n",
	})
	srv := fakeGitHub(t, "1.2.0", name, archive, priv, false)
	dir := t.TempDir()
	exe := filepath.Join(dir, "Davish")
	os.WriteFile(exe, []byte("old binary"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "linux", exe)

	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new binary" { //nolint:gosec // test temp dir
		t.Errorf("app = %q", b)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if n := e.Name(); n != "Davish" && n != "Davish.old" {
			t.Errorf("the update left %q next to the app", n)
		}
	}
}

func TestAssetSuffixFollowsTheArchitecture(t *testing.T) {
	for _, c := range []struct{ goos, goarch, want string }{
		{"windows", "amd64", "-windows-amd64.zip"},
		// An ARM64 build stays on ARM64; the x64 build stays on x64 even
		// when an ARM machine runs it through emulation.
		{"windows", "arm64", "-windows-arm64.zip"},
		{"darwin", "arm64", "-macos-universal.zip"},
		{"darwin", "amd64", "-macos-universal.zip"},
		{"linux", "amd64", "-linux-amd64.tar.gz"},
	} {
		if got := assetSuffix(c.goos, c.goarch); got != c.want {
			t.Errorf("assetSuffix(%s, %s) = %s, want %s", c.goos, c.goarch, got, c.want)
		}
	}
}

// releaseWith serves one release holding files, all in a checksum list
// signed by priv.
func releaseWith(t *testing.T, version string, files map[string][]byte, priv ed25519.PrivateKey) *httptest.Server {
	t.Helper()
	var sums strings.Builder
	for name, body := range files {
		sum := sha256.Sum256(body)
		sums.WriteString(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	}
	all := map[string][]byte{sumsName: []byte(sums.String())}
	all[sigName] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, all[sumsName])))
	for k, v := range files {
		all[k] = v
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		var assets []map[string]any
		for name, body := range all {
			assets = append(assets, map[string]any{"name": name, "browser_download_url": srv.URL + "/a/" + name, "url": srv.URL + "/api/" + name, "size": len(body)})
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": "v" + version, "html_url": srv.URL + "/page", "assets": assets}) //nolint:errcheck,gosec // test server
	})
	for name, body := range all {
		mux.HandleFunc("/a/"+name, func(w http.ResponseWriter, _ *http.Request) { w.Write(body) }) //nolint:errcheck,gosec // test server
	}
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// An app an older installer put in Program Files cannot write beside
// itself: the update downloads the new installer, says where Davish moves,
// and Restart runs the installer to do it (ADR 0040, #409).
func TestWindowsUpdateInAFolderItCannotWriteRunsTheInstaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a read-only folder does not stop writes on Windows; the installer job tests this there")
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	setup := []byte("MZ installer")
	srv := releaseWith(t, "1.2.0", map[string][]byte{
		"Davish-v1.2.0-windows-amd64.zip":       zipOf(t, map[string]string{"Davish.exe": "new"}, nil),
		"Davish-v1.2.0-windows-amd64-setup.exe": setup,
		"Davish-v1.2.0-windows-arm64-setup.exe": []byte("other arch"),
	}, priv)
	dir := filepath.Join(t.TempDir(), "Program Files", "Davish")
	os.MkdirAll(dir, 0o755) //nolint:errcheck,gosec
	exe := filepath.Join(dir, "Davish.exe")
	os.WriteFile(exe, []byte("old"), 0o755)    //nolint:errcheck,gosec
	os.Chmod(dir, 0o555)                       //nolint:errcheck,gosec
	t.Cleanup(func() { os.Chmod(dir, 0o755) }) //nolint:errcheck,gosec

	var ran []string
	s := New("1.1.0", &progress{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		API: srv.URL, Repo: "o/r", GOOS: "windows", GOARCH: "amd64", Retry: []time.Duration{time.Millisecond},
		PublicKey: base64.StdEncoding.EncodeToString(pub), LocalAppData: `C:\Users\me\AppData\Local`,
		Executable: func() (string, error) { return exe, nil },
		Start:      func(name string, args ...string) error { ran = append([]string{name}, args...); return nil },
	})
	resolved, _ := filepath.EvalSymlinks(dir)
	st, err := s.Check(context.Background())
	if err != nil || st.Move == nil || st.Move.From != resolved || st.Move.To != filepath.Join(`C:\Users\me\AppData\Local`, "Programs", "Davish") {
		t.Fatalf("check = %+v, %v", st.Move, err)
	}
	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" { //nolint:gosec // test temp dir
		t.Errorf("the app was changed in place: %q", b)
	}
	if err := s.Restart(); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 3 || filepath.Base(ran[0]) != "Davish-v1.2.0-windows-amd64-setup.exe" || ran[1] != "/S" || ran[2] != "/UPDATE" {
		t.Fatalf("ran %q", ran)
	}
	if b, _ := os.ReadFile(ran[0]); string(b) != string(setup) { //nolint:gosec // test temp dir
		t.Errorf("installer = %q", b)
	}
	os.RemoveAll(filepath.Dir(ran[0])) //nolint:errcheck,gosec
}

// A writable folder (the per-user install, a portable copy) updates in
// place as before, with no move and no installer.
func TestWindowsUpdateInAWritableFolderSwapsInPlace(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := releaseWith(t, "1.2.0", map[string][]byte{
		"Davish-v1.2.0-windows-amd64.zip":       zipOf(t, map[string]string{"Davish.exe": "new"}, nil),
		"Davish-v1.2.0-windows-amd64-setup.exe": []byte("MZ"),
	}, priv)
	exe := filepath.Join(t.TempDir(), "Davish.exe")
	os.WriteFile(exe, []byte("old"), 0o755) //nolint:errcheck,gosec
	started := false
	s := New("1.1.0", &progress{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		API: srv.URL, Repo: "o/r", GOOS: "windows", GOARCH: "amd64", Retry: []time.Duration{time.Millisecond},
		PublicKey: base64.StdEncoding.EncodeToString(pub), LocalAppData: `C:\x`,
		Executable: func() (string, error) { return exe, nil },
		Start:      func(string, ...string) error { started = true; return nil },
	})
	st, err := s.Check(context.Background())
	if err != nil || st.Move != nil {
		t.Fatalf("check = %+v, %v", st.Move, err)
	}
	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" { //nolint:gosec // test temp dir
		t.Errorf("app = %q", b)
	}
	if started {
		t.Error("an installer ran for a folder Davish can write to")
	}
}

// With no installer for its architecture, an app in a folder it cannot
// write to says so, as before.
func TestWindowsUpdateWithoutInstallerStillSaysNoWrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a read-only folder does not stop writes on Windows")
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := releaseWith(t, "1.2.0", map[string][]byte{
		"Davish-v1.2.0-windows-arm64.zip":       zipOf(t, map[string]string{"Davish.exe": "new"}, nil),
		"Davish-v1.2.0-windows-amd64-setup.exe": []byte("MZ"),
	}, priv)
	dir := filepath.Join(t.TempDir(), "ro")
	os.MkdirAll(dir, 0o755) //nolint:errcheck,gosec
	exe := filepath.Join(dir, "Davish.exe")
	os.WriteFile(exe, []byte("old"), 0o755)    //nolint:errcheck,gosec
	os.Chmod(dir, 0o555)                       //nolint:errcheck,gosec
	t.Cleanup(func() { os.Chmod(dir, 0o755) }) //nolint:errcheck,gosec
	s := New("1.1.0", &progress{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{
		API: srv.URL, Repo: "o/r", GOOS: "windows", GOARCH: "arm64", Retry: []time.Duration{time.Millisecond},
		PublicKey: base64.StdEncoding.EncodeToString(pub), LocalAppData: `C:\x`,
		Executable: func() (string, error) { return exe, nil },
	})
	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateNoWrite {
		t.Fatalf("err = %v", err)
	}
}

// Someone who can publish a release but cannot sign may tag a new version
// over an old signed archive. The archive's name carries its own version and
// is in the signed list, so it no longer matches the tag.
func TestRefusesAnOldSignedArchiveUnderANewerTag(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := fakeGitHub(t, "99.0.0", "Davish-v1.2.0-linux-amd64.tar.gz", tarGz(t, map[string]string{"Davish": "old"}), priv, false)
	dir := t.TempDir()
	exe := filepath.Join(dir, "Davish")
	os.WriteFile(exe, []byte("mine"), 0o755) //nolint:errcheck,gosec
	s, _ := service(t, srv, pub, "linux", exe)

	st, err := s.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest != nil && st.Latest.Signed {
		t.Errorf("a mismatched archive was called signed: %+v", st.Latest)
	}
	err = s.Install(context.Background(), "99.0.0")
	if code(err) != apperr.UpdateVersionMismatch {
		t.Fatalf("err = %v, want UPDATE_VERSION_MISMATCH", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "mine" { //nolint:gosec // test temp dir
		t.Errorf("app changed: %q", b)
	}
}

func TestAndroidDownloadsTheAPKAndHandsItOver(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	name := "Davish-v1.2.0-android.apk"
	srv := fakeGitHub(t, "1.2.0", name, []byte("signed apk"), priv, false)
	stage := filepath.Join(t.TempDir(), "update")
	// An earlier, unverified file in the folder must never be handed over.
	os.MkdirAll(stage, 0o700)                                                //nolint:errcheck,gosec
	os.WriteFile(filepath.Join(stage, "Davish.apk"), []byte("stale"), 0o600) //nolint:errcheck,gosec
	var handed []string
	s, _ := service(t, srv, pub, "android", "")
	s.opts.Stage = stage
	s.opts.Handoff = func(p string) error { handed = append(handed, p); return nil }

	st, err := s.Check(context.Background())
	if err != nil || !st.Available || !st.Latest.Signed {
		t.Fatalf("check = %+v, %v", st, err)
	}
	if err := s.Install(context.Background(), "1.2.0"); err != nil {
		t.Fatal(err)
	}
	apk := filepath.Join(stage, "Davish.apk")
	if b, _ := os.ReadFile(apk); string(b) != "signed apk" { //nolint:gosec // test temp dir
		t.Errorf("apk = %q", b)
	}
	if len(handed) != 0 {
		t.Error("handed over before Restart")
	}
	if err := s.Restart(); err != nil || len(handed) != 1 || handed[0] != apk {
		t.Errorf("restart: %v, handed %v", err, handed)
	}
}

func TestAndroidRefusesATamperedAPK(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := fakeGitHub(t, "1.2.0", "Davish-v1.2.0-android.apk", []byte("signed apk"), priv, true)
	s, _ := service(t, srv, pub, "android", "")
	s.opts.Stage = filepath.Join(t.TempDir(), "update")
	s.opts.Handoff = func(string) error { t.Error("a tampered APK was handed over"); return nil }
	if err := s.Install(context.Background(), "1.2.0"); code(err) != apperr.UpdateBadSignature {
		t.Errorf("err = %v", err)
	}
	if s.Ready() {
		t.Error("ready after a refused download")
	}
}

func TestIOSHasNothingToInstall(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := fakeGitHub(t, "1.2.0", "Davish-v1.2.0-android.apk", []byte("apk"), priv, false)
	s, _ := service(t, srv, pub, "ios", "")
	st, err := s.Check(context.Background())
	if err != nil || !st.Available || st.Latest.Signed {
		t.Errorf("an iOS check should offer the page only: %+v, %v", st, err)
	}
}
