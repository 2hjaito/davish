package webui

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
)

// The person's files are on their computer and Davish runs in a container,
// so a file dialog is the page's, and the file travels through here: a pick
// copies the chosen files into the spool, and a saved file waits there for
// the browser to download it.
const (
	// pickEvent asks the page to open its file chooser; the payload is a pickAsk.
	pickEvent = "web:pick"
	// fileEvent tells the page a file waits; the payload is its id.
	fileEvent = "web:file"
	// pickWait is how long a chooser may stay open.
	pickWait = 30 * time.Minute
	// keepPicked is long, as an upload to a slow server reads its copy late.
	keepPicked = 24 * time.Hour
	// keepSaved leaves time to ask for the file again.
	keepSaved = time.Hour
	// keepTicket is how long a download link works, once.
	keepTicket = time.Minute
)

type pickAsk struct {
	ID     string   `json:"id"`
	Accept []string `json:"accept,omitempty"`
	Many   bool     `json:"many,omitempty"`
	Folder bool     `json:"folder,omitempty"`
}

// pick is a chooser the page has open, or a drop it is sending.
type pick struct {
	dir string
	// names are the files and folders at the top of dir, in order.
	names []string
	done  chan error
}

func (p *pick) paths() []string {
	out := make([]string, 0, len(p.names))
	for _, n := range p.names {
		out = append(out, filepath.Join(p.dir, n))
	}
	return out
}

// Spool holds the files on their way. It is app.Dialogs for the browser.
type Spool struct {
	dir string
	// ctx ends the waits when Davish stops.
	ctx  context.Context
	emit func(string, any)
	log  *slog.Logger

	mu      sync.Mutex
	picks   map[string]*pick
	offers  map[string]string // id to path
	tickets map[string]string // one download each
}

// NewSpool empties dir, which holds only what an earlier run left.
func NewSpool(ctx context.Context, dir string, emit func(string, any), log *slog.Logger) (*Spool, error) {
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "downloads"), 0o700); err != nil {
		return nil, err
	}
	return &Spool{
		dir: dir, ctx: ctx, emit: emit, log: log,
		picks: map[string]*pick{}, offers: map[string]string{}, tickets: map[string]string{},
	}, nil
}

// DownloadDir is where the Files app saves before the browser downloads it.
func (s *Spool) DownloadDir() string { return filepath.Join(s.dir, "downloads") }

func (s *Spool) open() (string, *pick, error) {
	id := callID()
	p := &pick{dir: filepath.Join(s.dir, "pick-"+id), done: make(chan error, 1)}
	if err := os.Mkdir(p.dir, 0o700); err != nil {
		return "", nil, apperr.Wrap(apperr.Internal, "no room for the files", err)
	}
	s.mu.Lock()
	s.picks[id] = p
	s.mu.Unlock()
	return id, p, nil
}

func (s *Spool) find(id string) *pick {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.picks[id]
}

// finish ends a pick once. What it holds stays for keepPicked, or goes now
// when nothing will read it.
func (s *Spool) finish(id string, err error) []string {
	s.mu.Lock()
	p := s.picks[id]
	delete(s.picks, id)
	var paths []string
	if p != nil {
		paths = p.paths()
	}
	s.mu.Unlock()
	if p == nil {
		return nil
	}
	if err != nil || len(paths) == 0 {
		paths = nil
		s.remove(p.dir)
	} else {
		time.AfterFunc(keepPicked, func() { s.remove(p.dir) })
	}
	p.done <- err
	return paths
}

func (s *Spool) remove(p string) {
	if err := os.RemoveAll(p); err != nil {
		s.log.Warn("webui: a passing file was not removed", "err", err)
	}
}

func (s *Spool) ask(a pickAsk) ([]string, error) {
	id, p, err := s.open()
	if err != nil {
		return nil, err
	}
	a.ID = id
	s.emit(pickEvent, a)
	t := time.NewTimer(pickWait)
	defer t.Stop()
	select {
	case err = <-p.done:
	case <-t.C:
		s.finish(id, context.Canceled)
		return nil, nil
	case <-s.ctx.Done():
		s.finish(id, context.Canceled)
		return nil, s.ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return p.paths(), nil
}

// PickFiles asks the page for files and returns their copies.
func (s *Spool) PickFiles(accept []string, many bool) ([]string, error) {
	return s.ask(pickAsk{Accept: accept, Many: many})
}

// PickFolder asks the page for a folder and returns its copy.
func (s *Spool) PickFolder() (string, error) {
	got, err := s.ask(pickAsk{Folder: true})
	if err != nil || len(got) == 0 {
		return "", err
	}
	return got[0], nil
}

// Save returns a place for a file; the browser asks the person where it goes.
func (s *Spool) Save(name string) (string, error) {
	name = filepath.Base(filepath.FromSlash(name))
	if !safePart(name) {
		return "", apperr.New(apperr.InvalidInput, "not a file name")
	}
	dir := filepath.Join(s.dir, "save-"+callID())
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", apperr.Wrap(apperr.Internal, "no room for the file", err)
	}
	return filepath.Join(dir, name), nil
}

// Deliver offers a file or folder of the spool to the page.
func (s *Spool) Deliver(p string) error {
	rel, err := filepath.Rel(s.dir, filepath.Clean(p))
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return apperr.New(apperr.InvalidInput, "not a file Davish saved")
	}
	if _, err := os.Lstat(p); err != nil {
		return apperr.Wrap(apperr.InvalidInput, "the file is no longer kept; download it again", err)
	}
	id := callID()
	s.mu.Lock()
	s.offers[id] = p
	s.mu.Unlock()
	time.AfterFunc(keepSaved, func() {
		s.mu.Lock()
		delete(s.offers, id)
		s.mu.Unlock()
		// The folder Save made goes with its file.
		if top, _, nested := strings.Cut(rel, string(filepath.Separator)); nested && strings.HasPrefix(top, "save-") {
			p = filepath.Join(s.dir, top)
		}
		s.remove(p)
	})
	s.emit(fileEvent, id)
	return nil
}

// claim turns an offer into a link that works once. Every open tab hears of
// the offer and only the first gets the link, so the file comes once.
func (s *Spool) claim(id string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.offers[id]
	if !ok {
		return "", false
	}
	delete(s.offers, id)
	ticket := callID()
	s.tickets[ticket] = p
	time.AfterFunc(keepTicket, func() { s.redeem(ticket) })
	return ticket, true
}

func (s *Spool) redeem(ticket string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.tickets[ticket]
	delete(s.tickets, ticket)
	return p, ok
}

// safePart reports whether name can be one file name on this system.
func safePart(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 && !strings.ContainsAny(name, "/\\\x00")
}

// put writes one file of a pick. rel may have folders, as a picked folder's
// files do. Two files never share a path: the second is refused.
func (p *pick) put(rel string, body io.Reader) error {
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if !safePart(part) {
			return apperr.New(apperr.InvalidInput, "not a file name")
		}
	}
	root, err := os.OpenRoot(p.dir)
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // only a directory handle
	if dir := path.Dir(rel); dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	// An upload gives the server file its copy's mode, and a browser does not
	// tell the original's: these are the usual ones. The spool itself is 0700.
	f, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, body)
	return errors.Join(err, f.Close())
}

// serve puts the spool's requests on mux.
func (s *Spool) serve(mux *http.ServeMux, authorized func(func(http.ResponseWriter, *http.Request, *session)) http.Handler) {
	// A drop has no dialog before it, so the page opens the pick itself.
	mux.Handle("POST /api/pick", authorized(func(w http.ResponseWriter, _ *http.Request, _ *session) {
		id, _, err := s.open()
		if err != nil {
			http.Error(w, "no room for the files", http.StatusInsufficientStorage)
			return
		}
		_, _ = io.WriteString(w, id)
	}))
	// One request per file, in order, its path in ?path=.
	mux.Handle("PUT /api/pick/{id}", authorized(func(w http.ResponseWriter, r *http.Request, _ *session) {
		p := s.find(r.PathValue("id"))
		if p == nil {
			http.NotFound(w, r)
			return
		}
		rel := r.URL.Query().Get("path")
		if err := p.put(rel, r.Body); err != nil {
			s.log.Warn("webui: a chosen file was not taken", "err", err)
			s.finish(r.PathValue("id"), apperr.Wrap(apperr.Internal, "the file could not be read into Davish", err))
			http.Error(w, "the file was not taken", http.StatusInsufficientStorage)
			return
		}
		top, _, _ := strings.Cut(rel, "/")
		s.mu.Lock()
		if n := len(p.names); n == 0 || p.names[n-1] != top {
			p.names = append(p.names, top)
		}
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	// Ends the pick and answers with the copies' paths; none is a cancel.
	mux.Handle("POST /api/pick/{id}", authorized(func(w http.ResponseWriter, r *http.Request, _ *session) {
		if s.find(r.PathValue("id")) == nil {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Has("failed") {
			s.finish(r.PathValue("id"), apperr.New(apperr.InvalidInput, "the browser could not read a chosen file"))
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.finish(r.PathValue("id"), nil))
	}))
	mux.Handle("POST /api/file/{id}", authorized(func(w http.ResponseWriter, r *http.Request, _ *session) {
		ticket, ok := s.claim(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, ticket)
	}))
	// A link cannot carry the token, so it carries a ticket that works once.
	mux.HandleFunc("GET /download/{ticket}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.redeem(r.PathValue("ticket"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.send(w, r, p)
	})
}

// send answers with a file as a download, a folder as a zip of it.
func (s *Spool) send(w http.ResponseWriter, r *http.Request, p string) {
	fi, err := os.Lstat(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	name := filepath.Base(p)
	if fi.IsDir() {
		name += ".zip"
	}
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	if fi.IsDir() {
		if err := zipDir(w, p); err != nil {
			s.log.Warn("webui: a folder was cut off", "err", err)
			// Without this the browser would take the half for the whole.
			panic(http.ErrAbortHandler)
		}
		return
	}
	f, err := os.Open(p) //nolint:gosec // a path the spool gave out
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close() //nolint:errcheck // only read
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

// zipDir writes dir as a zip with dir's own name at its top. Links are left
// out: they may point anywhere.
func zipDir(w io.Writer, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // only read
	z := zip.NewWriter(w)
	base := filepath.Base(dir)
	err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || (!d.IsDir() && !d.Type().IsRegular()) {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hd, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hd.Name = path.Join(base, rel)
		if d.IsDir() {
			hd.Name += "/"
			_, err = z.CreateHeader(hd)
			return err
		}
		hd.Method = zip.Deflate
		out, err := z.CreateHeader(hd)
		if err != nil {
			return err
		}
		f, err := root.Open(rel)
		if err != nil {
			return err
		}
		defer f.Close() //nolint:errcheck // only read
		_, err = io.Copy(out, f)
		return err
	})
	return errors.Join(err, z.Close())
}
