package webui

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"davish/internal/filevault"
)

// Door keeps the password. Its errors are internal/filevault's.
type Door interface {
	// Exists reports whether a password is set.
	Exists() (bool, error)
	// Create sets the first password.
	Create(password string) error
	// Open checks the password.
	Open(password string) error
	Change(old, next string) error
}

// Wrong passwords allowed before each further one makes the next wait,
// starting at firstWait and doubling up to maxWait. It holds for everyone,
// since every request comes from Docker's own address, so it stays short.
const (
	freeTries = 5
	firstWait = time.Second
	maxWait   = 30 * time.Second
)

// maxPasswordBytes bounds the body of a request that carries passwords.
const maxPasswordBytes = 4 << 10

// door lets one password through at a time: each costs 64 MB to check.
type door struct {
	mu    sync.Mutex
	wrong int
	until time.Time
}

// newToken makes a session token: 256 random bits.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// answer is the JSON signin.js reads.
type answer struct {
	// New is true when no password is set yet.
	New bool `json:"new,omitempty"`
	// Token opens the calls; the page keeps it for its tab.
	Token string `json:"token,omitempty"`
	// Error is short, wrong, wait, exists, damaged or failed.
	Error string `json:"error,omitempty"`
	// Wait is how many seconds until another password is checked.
	Wait int `json:"wait,omitempty"`
}

func (s *Server) answer(w http.ResponseWriter, status int, a answer) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(a); err != nil {
		s.cfg.Log.Debug("webui: answer not delivered", "err", err)
	}
}

// refuse says why a password was not taken. The password is in no error.
func (s *Server) refuse(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, filevault.ErrWrongPassword):
		s.answer(w, http.StatusForbidden, answer{Error: "wrong"})
	case errors.Is(err, filevault.ErrShortPassword):
		s.answer(w, http.StatusBadRequest, answer{Error: "short"})
	case errors.Is(err, filevault.ErrExists):
		s.answer(w, http.StatusConflict, answer{Error: "exists"})
	case errors.Is(err, filevault.ErrDamaged):
		s.cfg.Log.Error("webui: sign-in", "err", err)
		s.answer(w, http.StatusInternalServerError, answer{Error: "damaged"})
	default:
		s.cfg.Log.Error("webui: sign-in", "err", err)
		s.answer(w, http.StatusInternalServerError, answer{Error: "failed"})
	}
}

// doorState tells the page whether to ask for a password or for a new one.
func (s *Server) doorState(w http.ResponseWriter, _ *http.Request) {
	ok, err := s.cfg.Door.Exists()
	if err != nil {
		s.refuse(w, err)
		return
	}
	s.answer(w, http.StatusOK, answer{New: !ok})
}

// enter takes the password, or sets the first one, and answers a token.
func (s *Server) enter(w http.ResponseWriter, r *http.Request) {
	s.knock(w, r, func(password, next string) error {
		if next != "" {
			return s.cfg.Door.Create(next)
		}
		return s.cfg.Door.Open(password)
	}, false)
}

// changePassword also ends every other tab's session.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	s.knock(w, r, func(password, next string) error {
		// The vault may still be shut: nobody has to sign in first.
		if err := s.cfg.Door.Open(password); err != nil {
			return err
		}
		return s.cfg.Door.Change(password, next)
	}, true)
}

// knock runs try with the passwords of the request, counts the wrong ones,
// and answers the token of the session, a new one when fresh is set.
func (s *Server) knock(w http.ResponseWriter, r *http.Request, try func(password, next string) error, fresh bool) {
	var body struct {
		Password string `json:"password"`
		New      string `json:"new"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPasswordBytes)).Decode(&body) != nil {
		s.answer(w, http.StatusBadRequest, answer{Error: "failed"})
		return
	}
	d := &s.door
	d.mu.Lock()
	defer d.mu.Unlock()
	if left := time.Until(d.until); left > 0 {
		s.answer(w, http.StatusTooManyRequests, answer{Error: "wait", Wait: int(left/time.Second) + 1})
		return
	}
	if err := try(body.Password, body.New); err != nil {
		if errors.Is(err, filevault.ErrWrongPassword) {
			if d.wrong++; d.wrong >= freeTries {
				d.until = time.Now().Add(min(firstWait<<min(d.wrong-freeTries, 10), maxWait))
			}
		}
		s.refuse(w, err)
		return
	}
	d.wrong, d.until = 0, time.Time{}
	token, err := s.open(fresh)
	if err != nil {
		s.refuse(w, err)
		return
	}
	s.answer(w, http.StatusOK, answer{Token: token})
}

// open returns the session's token, and starts the app the first time. The
// caller holds the door.
func (s *Server) open(fresh bool) (string, error) {
	old := s.in.Load()
	if old != nil && !fresh {
		return old.token, nil
	}
	token, err := newToken()
	if err != nil {
		return "", err
	}
	in := &session{token: token, sum: sha256.Sum256([]byte(token)), over: make(chan struct{})}
	if old != nil {
		in.calls = old.calls
	} else {
		calls, media, err := s.cfg.Start()
		if err != nil {
			return "", err
		}
		in.calls = calls
		if media != nil {
			files := media(http.FileServerFS(s.cfg.Assets))
			s.files.Store(&files)
		}
	}
	s.in.Store(in)
	if old != nil {
		close(old.over)
	}
	return token, nil
}

//go:embed signin.html
var signInPage []byte

// The CSP allows no inline script, so the page's is a file of its own.
//
//go:embed signin.js
var signInScript []byte

func signInJS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(signInScript)
}

// signIn is the page a browser without a session lands on.
func signIn(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(signInPage)
}
