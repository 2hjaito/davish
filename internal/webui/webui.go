// Package webui serves Davish to a browser on the same computer (ADR 0061):
// the built frontend, its calls to the bindings as HTTP requests, and the
// events as one long response. cmd/davish-web runs it in a container.
//
// Whoever can call it can do everything Davish can on every server, and any
// page open in the browser can send requests to localhost. So every call
// needs the token the password gives (signin.go), and the requests a foreign
// page could make are refused before that.
package webui

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// maxCallBytes bounds the arguments of one call; the largest is a file
	// saved from the Editor.
	maxCallBytes = 64 << 20
	heartbeat    = 20 * time.Second
)

// Caller runs a binding by name; internal/bridge's Dispatcher is one.
type Caller interface {
	Call(method string, args []byte) ([]byte, error)
}

// Config is what a Server needs.
type Config struct {
	// Door checks the password; internal/filevault's Vault is one.
	Door Door
	// Start runs once, after the first right password: the app reads its
	// secrets as it starts. It returns the bindings and what wraps the assets
	// with the handler of /media/ (app.MediaMiddleware), whose URLs carry a
	// token of their own; nil leaves that out.
	Start func() (Caller, func(http.Handler) http.Handler, error)
	// Assets is the frontend built with `vite build --mode web`.
	Assets fs.FS
	// Files carries files to and from the browser; nil leaves that out.
	Files *Spool
	Log   *slog.Logger
}

// Server answers the browser. Close ends the event streams.
type Server struct {
	cfg     Config
	hub     *hub
	pending *pending
	closed  chan struct{}
	door    door
	in      atomic.Pointer[session]
	files   atomic.Pointer[http.Handler]
}

// session is what a right password opens. Changing the password replaces it.
type session struct {
	token string
	sum   [sha256.Size]byte
	calls Caller
	// over is closed when another session replaces this one.
	over chan struct{}
}

// New builds the server.
func New(cfg Config) *Server {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	s := &Server{
		cfg:     cfg,
		hub:     newHub(maxHubBytes),
		pending: newPending(),
		closed:  make(chan struct{}),
	}
	files := http.FileServerFS(cfg.Assets)
	s.files.Store(&files)
	return s
}

// Close ends the event streams, so http.Server.Shutdown does not wait on them.
func (s *Server) Close() { close(s.closed) }

// Emit sends an event to the browser; app.Options.Events takes it.
func (s *Server) Emit(name string, payload any) {
	b, err := json.Marshal(payload)
	if err != nil {
		s.cfg.Log.Warn("webui: event not sent", "name", name, "err", err)
		return
	}
	s.hub.add(name, b)
}

// Handler is everything the server answers, behind the checks.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /api/call/{method}", s.authorized(s.call))
	mux.Handle("GET /api/result/{id}", s.authorized(s.result))
	mux.Handle("GET /api/events", s.authorized(s.events))
	if s.cfg.Files != nil {
		s.cfg.Files.serve(mux, s.authorized)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /signin", signIn)
	mux.HandleFunc("GET /signin.js", signInJS)
	mux.HandleFunc("GET /api/session", s.doorState)
	mux.HandleFunc("POST /api/session", s.enter)
	mux.HandleFunc("POST /api/password", s.changePassword)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		(*s.files.Load()).ServeHTTP(w, r)
	})
	return guard(mux)
}

// csp is the page's. Styles are inline because Svelte's style attributes are;
// scripts never are. A frame is never Davish's own business here: the Browser
// app, the only one with frames, needs ports a container does not open.
const csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; media-src 'self' data: blob:; font-src 'self' data:; " +
	"connect-src 'self'; worker-src 'self' blob:; manifest-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// guard refuses what only another site's page would send. The Host check is
// against DNS rebinding: a name the attacker owns that now points at
// 127.0.0.1 is the same origin to the browser, but still says its own name.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHost(r.Host) {
			http.Error(w, "Davish only answers on localhost", http.StatusMisdirectedRequest)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		// A link to the page from elsewhere may open it; nothing else may.
		if site := r.Header.Get("Sec-Fetch-Site"); (site == "cross-site" || site == "same-site") &&
			r.Header.Get("Sec-Fetch-Mode") != "navigate" {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// localHost reports whether a Host header names this computer. The port is
// the one Docker published, which the container does not know.
func localHost(host string) bool {
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	switch strings.ToLower(strings.Trim(name, "[]")) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// authorized passes on the session whose token the request carries.
func (s *Server) authorized(next func(http.ResponseWriter, *http.Request, *session)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in := s.in.Load()
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		sum := sha256.Sum256([]byte(got))
		if in == nil || !ok || subtle.ConstantTimeCompare(sum[:], in.sum[:]) != 1 {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next(w, r, in)
	})
}

// call runs one binding. One that takes longer than quick is answered with
// 202 and an id; a doneEvent with that id says when to fetch its result.
func (s *Server) call(w http.ResponseWriter, r *http.Request, in *session) {
	args, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCallBytes))
	if err != nil {
		http.Error(w, "the call is too large or was cut off", http.StatusRequestEntityTooLarge)
		return
	}
	method := r.PathValue("method")
	finished := make(chan result, 1)
	go func() {
		out, err := in.calls.Call(method, args)
		if err != nil {
			out = []byte(err.Error())
		}
		finished <- result{out, err != nil}
	}()
	t := time.NewTimer(quick)
	defer t.Stop()
	select {
	case res := <-finished:
		s.reply(w, res)
	case <-t.C:
		id := callID()
		go func() {
			s.pending.put(id, <-finished, keepResult)
			s.Emit(doneEvent, id)
		}()
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, id)
	}
}

// result hands over what a slow call returned, once.
func (s *Server) result(w http.ResponseWriter, r *http.Request, _ *session) {
	res, ok := s.pending.take(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.reply(w, res)
}

// reply writes a result. The binding's own error is a 422 whose body is the
// {code,message} JSON the frontend reads from Wails.
func (s *Server) reply(w http.ResponseWriter, res result) {
	w.Header().Set("Content-Type", "application/json")
	if res.failed {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	if _, err := w.Write(res.body); err != nil { //nolint:gosec // JSON, with nosniff and its content type
		s.cfg.Log.Debug("webui: result not delivered", "err", err)
	}
}

// events streams the events as text/event-stream. ?after=N resumes after
// event N; without it the stream starts at the next one. A browser that fell
// too far behind is told to reset, which reloads the page.
func (s *Server) events(w http.ResponseWriter, r *http.Request, in *session) {
	n := s.hub.last()
	if q := r.URL.Query().Get("after"); q != "" {
		v, err := strconv.ParseUint(q, 10, 64)
		if err != nil {
			http.Error(w, "after is not a number", http.StatusBadRequest)
			return
		}
		n = v
	}
	w.Header().Set("Content-Type", "text/event-stream")
	out := http.NewResponseController(w)
	write := func(id uint64, name string, data []byte) error {
		// data is JSON on one line, so it needs no splitting.
		_, err := io.WriteString(w, "id: "+strconv.FormatUint(id, 10)+"\nevent: "+name+"\ndata: "+string(data)+"\n\n")
		return err
	}
	if write(n, "hello", []byte("null")) != nil || out.Flush() != nil {
		return
	}
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		evs, wake, ok := s.hub.after(n)
		if !ok {
			if write(0, "reset", []byte("null")) == nil {
				_ = out.Flush()
			}
			return
		}
		for _, e := range evs {
			n++
			if write(n, e.name, e.data) != nil {
				return
			}
		}
		if len(evs) > 0 && out.Flush() != nil {
			return
		}
		select {
		case <-wake:
		case <-beat.C:
			if _, err := io.WriteString(w, ": beat\n\n"); err != nil || out.Flush() != nil {
				return
			}
		case <-r.Context().Done():
			return
		case <-in.over:
			return
		case <-s.closed:
			return
		}
	}
}
