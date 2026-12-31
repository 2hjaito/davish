// Package update keeps Davish current from its GitHub releases: it finds a
// newer version, verifies what it downloads against a signed checksum
// list and swaps the running app for the new one (.claude/docs/adr/0009-self-update.md).
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/events"
)

// PublicKey verifies SHA256SUMS.txt.sig; its private half signs releases
// in release.yml (secret DAVISH_UPDATE_KEY, made with cmd/updatesign).
const PublicKey = "pjkeB7e2+bbOttNEP7rtbgNYrx012GcsZ/P/ytcnZSo="

const (
	sumsName = "SHA256SUMS.txt"
	sigName  = sumsName + ".sig"
	// maxDownload bounds an archive; Davish is well under 100 MB.
	maxDownload = 512 << 20
)

// Emitter pushes events to the frontend.
type Emitter interface {
	Emit(name string, payload any)
}

// Options points the service elsewhere for tests.
type Options struct {
	// API is the GitHub API base URL; default https://api.github.com.
	API string
	// Repo is owner/name; default 2hjaito/davish.
	Repo string
	// PublicKey is base64; default PublicKey.
	PublicKey string
	// Executable is the running app's path; default os.Executable.
	Executable func() (string, error)
	// GOOS and GOARCH pick the archive; default runtime.GOOS and runtime.GOARCH.
	GOOS   string
	GOARCH string
	Client *http.Client
	// Dev refuses to install, as a wails dev build does.
	Dev bool
	// Off refuses to check and to install: an app store updates this build.
	Off bool
	// Retry is how long to wait before each new try of a download that
	// failed on GitHub's side; default 3s, so two tries per link.
	Retry []time.Duration
	// LocalAppData is %LOCALAPPDATA% on Windows, where the installer puts
	// Davish for the current user (ADR 0040); default from the environment.
	LocalAppData string
	// Start runs a program without waiting; default exec. Tests record it.
	Start func(name string, args ...string) error
	// Stage is where a phone downloads the APK (GOOS android); its shell
	// can read from there. Default os.UserCacheDir()/update.
	Stage string
	// Handoff gives the verified APK to the phone's installer, which asks
	// the person and checks it carries the installed app's signature.
	// Required on android; Restart calls it.
	Handoff func(path string) error
}

// Release is a published version.
type Release struct {
	Version string `json:"version"` // without the v
	Notes   string `json:"notes"`
	URL     string `json:"url"` // the release page
	// Signed is set when the release carries a signed checksum list and an
	// archive for this platform, so it can be installed from inside Davish.
	Signed bool  `json:"signed"`
	Size   int64 `json:"size"`

	asset, sums, sig source
	// setup is the Windows installer of this architecture, for an app in a
	// folder it cannot write to (ADR 0040).
	setup     source
	setupSize int64
	// otherVersion is set when the release has an archive for this platform
	// whose name carries another version than the tag.
	otherVersion bool
}

// Move is how an update moves Davish on Windows: an older installer put it
// in Program Files, where it cannot write. The new installer installs it
// in To for this user and uninstalls the copy in From (ADR 0040).
type Move struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// source is where a release file downloads from: its github.com link, and
// the API's link to the same asset. GitHub serves them by different paths:
// on 2026-11-09 releases/download answered 504 for minutes while the API
// kept working.
type source struct{ url, api string }

// Status is what a check found.
type Status struct {
	Current   string   `json:"current"`
	Latest    *Release `json:"latest,omitempty"`
	Available bool     `json:"available"`
	// Move is set when installing it moves Davish, for the dialog to say
	// which folder is uninstalled before the user agrees.
	Move *Move `json:"move,omitempty"`
}

// Progress is the update:progress payload.
type Progress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// Service checks for and installs updates.
type Service struct {
	current string
	opts    Options
	pub     ed25519.PublicKey
	emit    Emitter
	log     *slog.Logger

	// mu keeps one install at a time and guards ready.
	mu sync.Mutex
	// ready is the path of the swapped-in app, waiting for Restart, or of
	// the downloaded installer when viaSetup is set.
	ready    string
	viaSetup bool
}

// New creates the service for the running version (from wails.json).
func New(current string, emit Emitter, log *slog.Logger, opts Options) *Service {
	if opts.API == "" {
		opts.API = "https://api.github.com"
	}
	if opts.Repo == "" {
		opts.Repo = "2hjaito/davish"
	}
	if opts.PublicKey == "" {
		opts.PublicKey = PublicKey
	}
	if opts.Executable == nil {
		opts.Executable = os.Executable
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 5 * time.Minute}
	}
	if opts.Retry == nil {
		opts.Retry = []time.Duration{3 * time.Second}
	}
	if opts.LocalAppData == "" {
		opts.LocalAppData = os.Getenv("LOCALAPPDATA")
	}
	if opts.Start == nil {
		opts.Start = start
	}
	opts.Dev = opts.Dev || devBuild
	key, _ := base64.StdEncoding.DecodeString(opts.PublicKey)
	return &Service{current: current, opts: opts, pub: ed25519.PublicKey(key), emit: emit, log: log}
}

// errOff answers a build whose app store updates it (Options.Off).
var errOff = apperr.New(apperr.UpdateUnavailable, "this build is updated by its app store")

// Current is the running version.
func (s *Service) Current() string { return s.current }

// Check asks GitHub for the latest release.
func (s *Service) Check(ctx context.Context) (Status, error) {
	st := Status{Current: s.current}
	if s.opts.Off {
		return st, errOff
	}
	rel, err := s.latest(ctx)
	if err != nil {
		return st, err
	}
	st.Latest = rel
	st.Available = Newer(rel.Version, s.current)
	if st.Available {
		st.Move = s.move(rel)
	}
	return st, nil
}

// move says where Davish goes when it cannot update in place: on Windows,
// in a folder it cannot write to, when the release has an installer.
func (s *Service) move(rel *Release) *Move {
	if s.opts.GOOS != "windows" || rel.setup.url == "" || s.opts.LocalAppData == "" {
		return nil
	}
	target, err := s.target()
	if err != nil || writable(filepath.Dir(target)) {
		return nil
	}
	return &Move{From: filepath.Dir(target), To: filepath.Join(s.opts.LocalAppData, "Programs", "Davish")}
}

// writable reports whether a file can be created in dir.
func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".davish-write-")
	if err != nil {
		return false
	}
	f.Close()           //nolint:errcheck,gosec // only a probe
	os.Remove(f.Name()) //nolint:errcheck,gosec // only a probe
	return true
}

func (s *Service) latest(ctx context.Context) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.opts.API+"/repos/"+s.opts.Repo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Davish/"+s.current)
	resp, err := s.opts.Client.Do(req)
	if err != nil {
		return nil, apperr.Wrap(apperr.UpdateUnavailable, "cannot reach GitHub", err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	if resp.StatusCode != http.StatusOK {
		return nil, apperr.New(apperr.UpdateUnavailable, "GitHub answered "+resp.Status)
	}
	var r struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			API  string `json:"url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, apperr.Wrap(apperr.UpdateUnavailable, "unexpected answer from GitHub", err)
	}
	rel := &Release{Version: strings.TrimPrefix(r.TagName, "v"), Notes: r.Body, URL: r.HTMLURL}
	// The version is only as trustworthy as the tag, which whoever can
	// publish a release controls; the signed checksum list is what they
	// cannot forge, and it names each file Davish-v<version>-.... So the
	// archive must carry exactly this release's version in its name, or an
	// old signed archive could be published under a newer tag.
	prefix := "Davish-v" + rel.Version
	suffix := assetSuffix(s.opts.GOOS, s.opts.GOARCH)
	setup := setupSuffix(s.opts.GOOS, s.opts.GOARCH)
	for _, a := range r.Assets {
		src := source{url: a.URL, api: a.API}
		switch {
		case a.Name == sumsName:
			rel.sums = src
		case a.Name == sigName:
			rel.sig = src
		case a.Name == prefix+suffix:
			rel.asset, rel.Size = src, a.Size
		case setup != "" && a.Name == prefix+setup:
			rel.setup, rel.setupSize = src, a.Size
		case strings.HasPrefix(a.Name, "Davish-") && strings.HasSuffix(a.Name, suffix):
			rel.otherVersion = true
		}
	}
	rel.Signed = rel.sums.url != "" && rel.sig.url != "" && rel.asset.url != ""
	return rel, nil
}

// assetSuffix names the archive of a platform, as release.yml packs it. A
// Windows ARM64 build updates to the ARM64 archive; the x64 build, even
// when an ARM machine runs it through emulation, stays on x64.
func assetSuffix(goos, goarch string) string {
	switch goos {
	case "darwin":
		return "-macos-universal.zip"
	case "windows":
		if goarch == "arm64" {
			return "-windows-arm64.zip"
		}
		return "-windows-amd64.zip"
	case "android":
		return "-android.apk"
	case "ios":
		// iOS lets no app install another: the release page it is.
		return "-ios-none"
	}
	return "-linux-amd64.tar.gz"
}

// setupSuffix names the Windows installer of an architecture; "" elsewhere.
func setupSuffix(goos, goarch string) string {
	if goos != "windows" {
		return ""
	}
	if goarch == "arm64" {
		return "-windows-arm64-setup.exe"
	}
	return "-windows-amd64-setup.exe"
}

// Newer reports whether version a is above b ("1.10.0" > "1.9.2").
func Newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := range 3 {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var out [3]int
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-")
	for i, p := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

// Install downloads version, checks it and swaps it in. The running app
// keeps going; Restart starts the new one.
func (s *Service) Install(ctx context.Context, version string) error {
	if !s.mu.TryLock() {
		return apperr.New(apperr.InvalidInput, "an update is already being installed")
	}
	defer s.mu.Unlock()
	err := s.install(ctx, version)
	if err != nil {
		s.log.Warn("update failed", "version", version, "err", err)
	}
	return err
}

func (s *Service) install(ctx context.Context, version string) error {
	if s.opts.Off {
		return errOff
	}
	if s.opts.Dev {
		return apperr.New(apperr.UpdateDevBuild, "a development build does not update itself")
	}

	rel, err := s.latest(ctx)
	if err != nil {
		return err
	}
	if rel.Version != version || !Newer(rel.Version, s.current) {
		return apperr.New(apperr.InvalidInput, "that version is no longer the latest")
	}
	if rel.asset.url == "" && rel.otherVersion {
		return apperr.New(apperr.UpdateVersionMismatch, "the release's archive is for another version")
	}
	if !rel.Signed {
		return apperr.New(apperr.UpdateUnsigned, "the release is not signed for updating")
	}
	// A phone's app is not a file Davish can replace; Android installs it.
	var target string
	if s.opts.GOOS != "android" {
		target, err = s.target()
		if err != nil {
			return err
		}
		// Something replaced or emptied the app while it ran (a rebuild, a
		// reinstall): swapping it now would leave a bundle that cannot start.
		if !s.complete(target) {
			return apperr.New(apperr.UpdateBroken, "the running app is no longer complete on disk")
		}
	}

	sums, err := s.fetch(ctx, rel.sums, 1<<20)
	if err != nil {
		return err
	}
	sig, err := s.fetch(ctx, rel.sig, 4<<10)
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(s.pub) != ed25519.PublicKeySize || !ed25519.Verify(s.pub, sums, raw) {
		s.log.Warn("update signature rejected", "version", rel.Version)
		return apperr.New(apperr.UpdateBadSignature, "checksum list signature does not verify")
	}
	if mv := s.move(rel); mv != nil {
		return s.installSetup(ctx, rel, sums, mv)
	}
	if s.opts.GOOS == "android" {
		return s.installAPK(ctx, rel, sums)
	}
	assetName := rel.asset.url[strings.LastIndex(rel.asset.url, "/")+1:]
	want := checksum(sums, assetName)
	if want == "" {
		return apperr.New(apperr.UpdateBadSignature, "the archive is not in the signed checksum list")
	}

	// Staging sits next to the app so the final rename stays on one disk.
	stage, err := os.MkdirTemp(filepath.Dir(target), ".davish-update-")
	if err != nil {
		return apperr.Wrap(apperr.UpdateNoWrite, "cannot write next to the app", err)
	}
	defer os.RemoveAll(stage) //nolint:errcheck // best effort

	archive := filepath.Join(stage, assetName)
	if err := s.download(ctx, rel.asset, archive, rel.Size, want); err != nil {
		return err
	}
	unpacked := filepath.Join(stage, "new")
	if err := extract(archive, unpacked); err != nil {
		return apperr.Wrap(apperr.UpdateBadSignature, "cannot unpack the update", err)
	}
	fresh := filepath.Join(unpacked, filepath.Base(target))
	if _, err := os.Stat(fresh); err != nil {
		// The archive names it Davish.app / Davish / Davish.exe whatever the
		// installed copy is called.
		fresh = filepath.Join(unpacked, appName(s.opts.GOOS))
		if _, err := os.Stat(fresh); err != nil {
			return apperr.New(apperr.UpdateBadSignature, "the update does not contain Davish")
		}
	}
	if !s.complete(fresh) {
		return apperr.New(apperr.UpdateBadSignature, "the update is not a complete app")
	}
	if err := swap(target, fresh); err != nil {
		return apperr.Wrap(apperr.UpdateNoWrite, "cannot replace the app", err)
	}
	s.ready, s.viaSetup = target, false
	if s.opts.GOOS == "windows" {
		// An install by the per-user installer: Windows Settings shows this version.
		setInstalledVersion(target, rel.Version, s.log)
	}
	s.log.Info("update installed", "from", s.current, "to", rel.Version)
	return nil
}

// installAPK downloads the phone app's APK into Stage, checked against the
// signed checksum list, for Restart to hand to Android's installer. Android
// itself refuses an APK not signed with the installed app's key.
func (s *Service) installAPK(ctx context.Context, rel *Release, sums []byte) error {
	if s.opts.Handoff == nil {
		return apperr.New(apperr.UpdateNoWrite, "this build cannot install an APK")
	}
	name := rel.asset.url[strings.LastIndex(rel.asset.url, "/")+1:]
	want := checksum(sums, name)
	if want == "" {
		return apperr.New(apperr.UpdateBadSignature, "the APK is not in the signed checksum list")
	}
	stage := s.opts.Stage
	if stage == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return apperr.Wrap(apperr.UpdateNoWrite, "cannot find the cache folder", err)
		}
		stage = filepath.Join(cache, "update")
	}
	// One APK at a time: an earlier download is never handed over.
	if err := os.RemoveAll(stage); err != nil {
		return apperr.Wrap(apperr.UpdateNoWrite, "cannot clear the download folder", err)
	}
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return apperr.Wrap(apperr.UpdateNoWrite, "cannot create the download folder", err)
	}
	apk := filepath.Join(stage, "Davish.apk")
	if err := s.download(ctx, rel.asset, apk, rel.Size, want); err != nil {
		return err
	}
	s.ready, s.viaSetup = apk, false
	s.log.Info("update downloaded", "from", s.current, "to", rel.Version)
	return nil
}

// installSetup downloads the release's Windows installer for Restart to
// run: the app sits in a folder it cannot write to (ADR 0040).
func (s *Service) installSetup(ctx context.Context, rel *Release, sums []byte, mv *Move) error {
	name := rel.setup.url[strings.LastIndex(rel.setup.url, "/")+1:]
	want := checksum(sums, name)
	if want == "" {
		return apperr.New(apperr.UpdateBadSignature, "the installer is not in the signed checksum list")
	}
	// The user's temp folder: the app's own folder is the one it cannot write.
	stage, err := os.MkdirTemp("", "davish-setup-")
	if err != nil {
		return apperr.Wrap(apperr.UpdateNoWrite, "cannot write the installer", err)
	}
	path := filepath.Join(stage, name)
	if err := s.download(ctx, rel.setup, path, rel.setupSize, want); err != nil {
		os.RemoveAll(stage) //nolint:errcheck,gosec // best effort
		return err
	}
	s.ready, s.viaSetup = path, true
	s.log.Info("update installer ready", "from", s.current, "to", rel.Version, "move_from", mv.From, "move_to", mv.To)
	return nil
}

func appName(goos string) string {
	switch goos {
	case "darwin":
		return "Davish.app"
	case "windows":
		return "Davish.exe"
	}
	return "Davish"
}

// complete reports whether the app at path has its program: on macOS the
// executable inside the bundle, elsewhere the file itself.
func (s *Service) complete(path string) bool {
	if s.opts.GOOS == "darwin" {
		path = filepath.Join(path, "Contents", "MacOS", strings.TrimSuffix(filepath.Base(path), ".app"))
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() > 0
}

// target is what gets replaced: the .app bundle on macOS, the binary
// elsewhere.
func (s *Service) target() (string, error) {
	exe, err := s.opts.Executable()
	if err != nil {
		return "", apperr.Wrap(apperr.UpdateNoWrite, "cannot find the running app", err)
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	if s.opts.GOOS == "darwin" {
		app := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // X.app/Contents/MacOS/X
		if !strings.HasSuffix(app, ".app") {
			return "", apperr.New(apperr.UpdateNoWrite, "Davish is not running from an app bundle")
		}
		return app, nil
	}
	return exe, nil
}

func (s *Service) fetch(ctx context.Context, src source, limit int64) ([]byte, error) {
	resp, err := s.open(ctx, src)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, apperr.Wrap(apperr.UpdateDownloadFailed, "download interrupted", err)
	}
	return b, nil
}

// open starts downloading src. A failure on GitHub's side (5xx, 429, a
// dropped connection) is tried again after each Retry wait, then the same
// way through the API link. Anything else, such as 404, is not tried again
// on the same link.
func (s *Service) open(ctx context.Context, src source) (*http.Response, error) {
	var last error
	for _, link := range []struct {
		url string
		api bool
	}{{src.url, false}, {src.api, true}} {
		if link.url == "" {
			continue
		}
		for try := 0; ; try++ {
			resp, again, err := s.get(ctx, link.url, link.api)
			if err == nil {
				return resp, nil
			}
			last = err
			if !again || try == len(s.opts.Retry) {
				break
			}
			s.log.Info("update download retry", "api", link.api, "try", try+1, "err", err)
			select {
			case <-ctx.Done():
				return nil, apperr.Wrap(apperr.UpdateDownloadFailed, "download cancelled", ctx.Err())
			case <-time.After(s.opts.Retry[try]):
			}
		}
	}
	return nil, last
}

// get requests url once; again reports whether the failure is GitHub's
// and worth another try. The API link answers with the file itself only
// when asked for octet-stream.
func (s *Service) get(ctx context.Context, url string, api bool) (resp *http.Response, again bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, apperr.Wrap(apperr.UpdateDownloadFailed, "bad download link", err)
	}
	req.Header.Set("User-Agent", "Davish/"+s.current)
	if api {
		req.Header.Set("Accept", "application/octet-stream")
	}
	resp, err = s.opts.Client.Do(req)
	if err != nil {
		return nil, ctx.Err() == nil, apperr.Wrap(apperr.UpdateDownloadFailed, "cannot download the update", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close() //nolint:errcheck,gosec // failing
		again = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return nil, again, apperr.New(apperr.UpdateDownloadFailed, "download answered "+resp.Status)
	}
	return resp, false, nil
}

// download writes src to path, reporting progress, and checks its hash.
func (s *Service) download(ctx context.Context, src source, path string, size int64, want string) error {
	resp, err := s.open(ctx, src)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	if resp.ContentLength > 0 {
		size = resp.ContentLength
	}
	f, err := os.Create(path) //nolint:gosec // inside our staging dir
	if err != nil {
		return apperr.Wrap(apperr.UpdateNoWrite, "cannot write the download", err)
	}
	defer f.Close() //nolint:errcheck // closed below on success
	h := sha256.New()
	var done int64
	last := time.Time{}
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if done += int64(n); done > maxDownload {
				return apperr.New(apperr.UpdateBadSignature, "the download is too large")
			}
			h.Write(buf[:n])
			if _, err := f.Write(buf[:n]); err != nil {
				return apperr.Wrap(apperr.UpdateNoWrite, "cannot write the download", err)
			}
			if time.Since(last) > 100*time.Millisecond {
				last = time.Now()
				s.emit.Emit(events.UpdateProgress, Progress{Done: done, Total: size})
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return apperr.Wrap(apperr.UpdateDownloadFailed, "download interrupted", rerr)
		}
	}
	s.emit.Emit(events.UpdateProgress, Progress{Done: done, Total: done})
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		s.log.Warn("update hash mismatch", "file", filepath.Base(path))
		return apperr.New(apperr.UpdateBadSignature, "the download does not match its checksum")
	}
	return f.Close()
}

// checksum finds name in sha256sum output ("<hex>  <name>" or "<hex> *<name>").
func checksum(sums []byte, name string) string {
	for line := range strings.SplitSeq(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

// Ready reports whether an installed update waits for a restart.
func (s *Service) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready != ""
}

// Restart starts the new app; the caller quits right after.
func (s *Service) Restart() error {
	s.mu.Lock()
	target, viaSetup := s.ready, s.viaSetup
	s.mu.Unlock()
	if target == "" {
		return apperr.New(apperr.InvalidInput, "no update is waiting")
	}
	if s.opts.GOOS == "android" {
		if err := s.opts.Handoff(target); err != nil {
			return fmt.Errorf("open the installer: %w", err)
		}
		return nil
	}
	if viaSetup {
		// The installer waits for this app to quit, moves Davish, uninstalls
		// the old copy and starts the new one (build/windows/installer).
		if err := s.opts.Start(target, "/S", "/UPDATE"); err != nil {
			return fmt.Errorf("start the installer: %w", err)
		}
		return nil
	}
	if err := launch(s.opts.GOOS, target); err != nil {
		return fmt.Errorf("start the new version: %w", err)
	}
	return nil
}

// Relaunch starts a fresh copy of the running app, for settings that only
// apply at start such as the UI language; the caller quits right after.
func (s *Service) Relaunch() error {
	target, err := s.target()
	if err != nil {
		return err
	}
	if err := launch(s.opts.GOOS, target); err != nil {
		return fmt.Errorf("start davish again: %w", err)
	}
	return nil
}

// staleStage is how old a staging folder must be before Cleanup takes it:
// a younger one may belong to another copy of Davish updating right now.
const staleStage = time.Hour

// Cleanup removes what earlier updates left: the replaced app, and staging
// folders an update that did not finish left beside it.
func Cleanup(goos string, exe func() (string, error)) {
	s := &Service{opts: Options{GOOS: goos, Executable: exe}}
	target, err := s.target()
	if err != nil {
		return
	}
	os.RemoveAll(target + ".old") //nolint:errcheck,gosec // best effort
	stages, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".davish-update-*"))
	// Installers an update downloaded on Windows (ADR 0040).
	setups, _ := filepath.Glob(filepath.Join(os.TempDir(), "davish-setup-*"))
	stages = append(stages, setups...)
	for _, d := range stages {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > staleStage {
			os.RemoveAll(d) //nolint:errcheck,gosec // best effort
		}
	}
}
