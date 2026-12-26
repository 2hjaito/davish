// Package media serves a server's pictures, video and audio to the webview.
//
// The webview cannot read SFTP, and the file bindings carry whole files as
// base64, capped at fs.MaxRead. So the app's own asset server answers
// /media/<token>/<name> by reading the file over SFTP as the <img>, <video>
// or <audio> asks for it. http.ServeContent answers Range requests, so a
// video seeks by fetching only the part it needs, at most Chunk at a time.
//
// What a token can reach:
//   - A token names one file on one server, chosen in Go by URL. The page
//     cannot ask for any other path: the name after the token is only there
//     so the URL reads well, and is never looked at.
//   - Only the picture, video and audio types below are registered, and only
//     GET and HEAD are answered.
//   - Nothing is served while the app is locked, and locking forgets every
//     token. A server's tokens are forgotten as soon as it is no longer
//     connected, and a token is forgotten when the Viewer stops showing it.
//   - Responses are never cached, never sniffed and sandboxed, so an SVG
//     cannot run script.
package media

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/conn"
	"davish/internal/events"
	"davish/internal/fs"
	"davish/internal/lock"
)

// Prefix is the URL path the asset server routes here.
const Prefix = "/media/"

// Conns hands out each server's SFTP client.
type Conns interface {
	SFTP(serverID string) (*sftp.Client, error)
}

// Gate refuses while the app is locked.
type Gate interface {
	Check() error
}

type target struct {
	serverID string
	path     string
}

// Server registers files and serves them by token.
type Server struct {
	conns Conns
	gate  Gate
	log   *slog.Logger

	mu     sync.Mutex
	tokens map[string]target
	// locks counts the times every token was forgotten, so a URL asked for
	// across a lock is not registered after it.
	locks uint64
}

// New returns a Server reading through conns while gate allows it.
func New(conns Conns, gate Gate, log *slog.Logger) *Server {
	return &Server{conns: conns, gate: gate, log: log, tokens: map[string]target{}}
}

// URL registers serverID's file at p and returns the URL the webview loads
// it from.
func (s *Server) URL(serverID, p string) (string, error) {
	// Read before the gate: s.mu is not held across Check, since the lock
	// service publishes its state, and so calls Observe, under its own mutex.
	s.mu.Lock()
	locks := s.locks
	s.mu.Unlock()
	if err := s.gate.Check(); err != nil {
		return "", err
	}
	if err := fs.CheckPath(p); err != nil {
		return "", err
	}
	if ContentType(p) == "" {
		return "", apperr.New(apperr.InvalidInput, "not a file the viewer can open")
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks != locks {
		return "", apperr.New(apperr.AppLocked, "the app is locked")
	}
	s.tokens[tok] = target{serverID, p}
	return Prefix + tok + "/" + escape(path.Base(p)), nil
}

// Release forgets the token in url, once nothing shows that file any more.
func (s *Server) Release(url string) {
	s.mu.Lock()
	delete(s.tokens, tokenOf(url))
	s.mu.Unlock()
}

// Observe forgets tokens when the app locks (all of them) or a server is no
// longer connected (its own). The app's emitter passes it every event.
func (s *Server) Observe(name string, payload any) {
	switch name {
	case events.ConnStatus:
		if st, ok := payload.(conn.Status); ok && st.State != conn.StateConnected {
			s.forget(func(t target) bool { return t.serverID == st.ServerID })
		}
	case events.LockState:
		if st, ok := payload.(lock.State); ok && st.Locked {
			s.mu.Lock()
			s.locks++
			clear(s.tokens)
			s.mu.Unlock()
		}
	}
}

func (s *Server) forget(match func(target) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for tok, t := range s.tokens {
		if match(t) {
			delete(s.tokens, tok)
		}
	}
}

// Middleware routes /media/ here before the asset server looks at it.
// Its Handler is only a fallback: embedded assets come first, and under
// wails dev the Vite server answers an image request with index.html.
func (s *Server) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, Prefix) {
			s.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ServeHTTP answers GET and HEAD for /media/<token>/<name>.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, Prefix) {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err := s.gate.Check(); err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	s.mu.Lock()
	t, ok := s.tokens[tokenOf(r.URL.Path)]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	sc, err := s.conns.SFTP(t.serverID)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	f, err := sc.Open(t.path)
	if err != nil {
		s.log.Warn("media open", "path", t.path, "err", err)
		http.NotFound(w, r)
		return
	}
	defer f.Close() //nolint:errcheck // read only
	fi, err := f.Stat()
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ContentType(t.path))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	capRange(r)
	// ServeContent answers Range, conditional requests and HEAD; *sftp.File
	// seeks without reading what it skips.
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

// types are set here rather than guessed from the system's table, which
// differs between macOS, Linux and Windows. The pictures are those every
// webview Davish runs on can draw. Which video and audio formats play depends
// on the system's decoders; the Viewer says when one cannot.
var types = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".ico":  "image/x-icon",
	".svg":  "image/svg+xml",
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".ogv":  "video/ogg",
	".mkv":  "video/x-matroska",
	".mp3":  "audio/mpeg",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
	".wav":  "audio/wav",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".flac": "audio/flac",
}

// ContentType is the MIME type for p's extension, or "" when it is not a
// file the viewer opens. A dotfile such as ".png" has no extension.
func ContentType(p string) string {
	base := path.Base(p)
	ext := path.Ext(base)
	if ext == base {
		return ""
	}
	return types[strings.ToLower(ext)]
}

// Chunk is the most one Range request gets.
const Chunk = 8 << 20

// capRange shortens a single Range longer than Chunk, open-ended ("bytes=N-",
// how a <video> asks for the rest of the file) or not, to Chunk bytes from
// its start. Wails on Windows holds a whole response in memory before
// WebView2 sees any of it, so a 2 GB video would otherwise be read in full
// before playing. It also means a response still streaming when the app
// locks ends within one Chunk. Players take a shorter 206 than they asked
// for and ask again from where it ended. Suffix ranges ("bytes=-N"), several
// ranges and requests without Range are left alone.
func capRange(r *http.Request) {
	spec, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return
	}
	first, last, _ := strings.Cut(spec, "-")
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start < 0 {
		return
	}
	if last != "" {
		end, err := strconv.ParseInt(last, 10, 64)
		if err != nil || end < start || end-start < Chunk {
			return
		}
	}
	r.Header.Set("Range", "bytes="+first+"-"+strconv.FormatInt(start+Chunk-1, 10))
}

func tokenOf(urlPath string) string {
	tok, _, _ := strings.Cut(strings.TrimPrefix(urlPath, Prefix), "/")
	return tok
}

// escape keeps the name readable in a URL path without letting it add a
// segment, a query or a fragment.
func escape(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r == '/' || r == '?' || r == '#' || r == '%' || r == '\\' || r <= ' ' || r == 0x7f {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
