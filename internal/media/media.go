// Package media serves a server's pictures to the webview.
//
// The webview cannot read SFTP, and the file bindings carry whole files as
// base64, capped at fs.MaxRead. So the app's own asset server answers
// /media/<token>/<name> by reading the file over SFTP as the <img> asks for
// it. http.ServeContent answers Range and conditional requests, so the same
// route can stream larger media later.
//
// What a token can reach:
//   - A token names one file on one server, chosen in Go by URL. The page
//     cannot ask for any other path: the name after the token is only there
//     so the URL reads well, and is never looked at.
//   - Only picture types are registered, and only GET and HEAD are answered.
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

// URL registers serverID's picture at p and returns the URL the webview
// loads it from.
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
		return "", apperr.New(apperr.InvalidInput, "not a picture the viewer can show")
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
	// ServeContent answers Range, conditional requests and HEAD; *sftp.File
	// seeks without reading what it skips.
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

// types are set here rather than guessed from the system's table, which
// differs between macOS, Linux and Windows. Only what every webview Davish
// runs on can show.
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
}

// ContentType is the MIME type for p's extension, or "" when it is not a
// picture the viewer shows. A dotfile such as ".png" has no extension.
func ContentType(p string) string {
	base := path.Base(p)
	ext := path.Ext(base)
	if ext == base {
		return ""
	}
	return types[strings.ToLower(ext)]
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
