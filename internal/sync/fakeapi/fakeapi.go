// Package fakeapi is an in-memory davish-api for tests: the routes a device
// uses, with the server's JSON shapes, status codes and rules (compare-and-swap
// on keys, per-record versions, op_id replay, cursors, re-key). It is written
// from the server's wire format, not from package api, so a client test also
// checks that the two agree. It is a test double, not a security boundary.
package fakeapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Limits, as in davish-api.
const (
	nonceLen       = 24
	minWrapped     = 32
	maxWrapped     = 128
	maxPushRecords = 100
	maxPushBytes   = 4 << 20
	maxRecordBytes = 128 << 10
	minRecordBytes = 16
	defaultPull    = 200
	maxPull        = 500
	maxBody        = 8 << 20
	pollInterval   = 5
	codeLifetime   = 600
	accessLifetime = 900
)

// ServerMessage is the text every error carries. A client must never show it;
// tests check that it does not leak into errors.
const ServerMessage = "MESSAGE FROM THE SERVER, NEVER SHOW THIS"

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Server is a running fake API. Its URL is in Server.URL.
type Server struct {
	*httptest.Server

	hits atomic.Int64

	mu            sync.Mutex // guards everything below
	users         map[string]*user
	codes         map[string]*pending // by device code
	byUserCode    map[string]*pending
	access        map[string]string // access token -> device id
	refresh       map[string]*refreshToken
	devices       map[string]*device
	keys          map[string]*keyState          // by user id
	records       map[string]map[string]*record // user id -> record id -> record
	history       map[string][]record           // record id -> versions, oldest first
	seq           map[string]int64              // user id -> last seq
	ops           map[string]opEntry            // user id + op_id -> first answer
	slowDown      bool
	expireCursors bool
	limited       map[string]int // path -> Retry-After seconds
}

type user struct {
	ID, Email, Name string
	Verified        bool
}

type pending struct {
	deviceCode, userCode string
	name, os, version    string
	state                string // "pending", "approved", "denied", "expired"
	userID               string
}

type refreshToken struct {
	deviceID string
	used     bool
}

type device struct {
	ID, UserID, Name, OS, Version string
	Created, LastSeen             time.Time
	Revoked                       *time.Time
	Systems                       []string
}

type envelope struct {
	Kind     string          `json:"kind"`
	Epoch    int             `json:"epoch"`
	KDF      json.RawMessage `json:"kdf,omitempty"`
	Nonce    string          `json:"nonce"`
	Wrapped  string          `json:"wrapped"`
	Rotation string          `json:"rotation,omitempty"`
}

type keyState struct {
	Epoch      int      `json:"epoch"`
	Version    int64    `json:"version"`
	Passphrase envelope `json:"passphrase"`
	Recovery   envelope `json:"recovery"`
}

type record struct {
	ID         string    `json:"id"`
	Version    int64     `json:"version"`
	Epoch      int       `json:"epoch"`
	Ciphertext string    `json:"ciphertext"`
	Nonce      string    `json:"nonce"`
	Deleted    bool      `json:"deleted"`
	Seq        int64     `json:"seq,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type opEntry struct {
	hash    [32]byte
	results []pushResult
}

type pushResult struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
	Seq     int64  `json:"seq,omitempty"`
}

// New starts a fake API. Stop it with Close.
func New() *Server {
	s := &Server{
		users:      map[string]*user{},
		codes:      map[string]*pending{},
		byUserCode: map[string]*pending{},
		access:     map[string]string{},
		refresh:    map[string]*refreshToken{},
		devices:    map[string]*device{},
		keys:       map[string]*keyState{},
		records:    map[string]map[string]*record{},
		history:    map[string][]record{},
		seq:        map[string]int64{},
		ops:        map[string]opEntry{},
		limited:    map[string]int{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"current_api": 1, "min_client": "0.0.0", "build": "fake"})
	})
	mux.HandleFunc("POST /v1/auth/device/code", s.deviceCode)
	mux.HandleFunc("POST /v1/auth/device/token", s.deviceToken)
	mux.HandleFunc("POST /v1/auth/refresh", s.refreshTokens)
	mux.HandleFunc("GET /v1/account", s.bearer(s.account))
	mux.HandleFunc("GET /v1/devices", s.bearer(s.listDevices))
	mux.HandleFunc("DELETE /v1/devices/{id}", s.bearer(s.revokeDevice))
	mux.HandleFunc("PUT /v1/devices/current/systems", s.bearer(s.putSystems))
	mux.HandleFunc("GET /v1/keys", s.bearer(s.getKeys))
	mux.HandleFunc("PUT /v1/keys", s.bearer(s.putKeys))
	mux.HandleFunc("GET /v1/sync/pull", s.bearer(s.pull))
	mux.HandleFunc("POST /v1/sync/push", s.bearer(s.push))
	mux.HandleFunc("GET /v1/records/{id}/history", s.bearer(s.recordHistory))
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		s.mu.Lock()
		wait, limited := s.limited[r.URL.Path]
		s.mu.Unlock()
		if limited {
			w.Header().Set("Retry-After", strconv.Itoa(wait))
			fail(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		mux.ServeHTTP(w, r)
	}))
	return s
}

// Hits counts every request the server received.
func (s *Server) Hits() int64 { return s.hits.Load() }

// AddUser makes an account and returns its id.
func (s *Server) AddUser(email string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := newUUID()
	s.users[id] = &user{ID: id, Email: email, Verified: true}
	return id
}

// Approve confirms a user code for an account, as the website would.
func (s *Server) Approve(userCode, userID string) error {
	return s.decide(userCode, userID, "approved")
}

// Deny refuses a user code.
func (s *Server) Deny(userCode string) error { return s.decide(userCode, "", "denied") }

// Expire makes a user code run out.
func (s *Server) Expire(userCode string) error { return s.decide(userCode, "", "expired") }

func (s *Server) decide(userCode, userID, state string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.byUserCode[userCode]
	if p == nil || p.state != "pending" {
		return errors.New("fakeapi: no pending code " + userCode)
	}
	if userID != "" && s.users[userID] == nil {
		return errors.New("fakeapi: no user " + userID)
	}
	p.state, p.userID = state, userID
	return nil
}

// SetSlowDown makes every poll answer slow_down.
func (s *Server) SetSlowDown(on bool) { s.mu.Lock(); s.slowDown = on; s.mu.Unlock() }

// ExpireCursors makes every non-empty cursor answer 410 cursor_expired.
func (s *Server) ExpireCursors(on bool) { s.mu.Lock(); s.expireCursors = on; s.mu.Unlock() }

// Limit answers 429 on path with Retry-After seconds; 0 lifts it.
func (s *Server) Limit(path string, seconds int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if seconds <= 0 {
		delete(s.limited, path)
		return
	}
	s.limited[path] = seconds
}

// ExpireAccessTokens forgets every access token, as if they timed out.
func (s *Server) ExpireAccessTokens() { s.mu.Lock(); s.access = map[string]string{}; s.mu.Unlock() }

// RevokeDevice signs a device out, as the website would.
func (s *Server) RevokeDevice(id string) { s.mu.Lock(); s.revokeLocked(id); s.mu.Unlock() }

// SetVerified sets whether the account's e-mail is confirmed.
func (s *Server) SetVerified(userID string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.users[userID]; u != nil {
		u.Verified = ok
	}
}

func (s *Server) revokeLocked(id string) {
	d := s.devices[id]
	if d == nil || d.Revoked != nil {
		return
	}
	// Like davish-api (#31): the tokens stay, and every request with one,
	// access or refresh, answers device_revoked (spec 4.4).
	now := time.Now()
	d.Revoked = &now
	d.Systems = nil
}

// --- device flow ---

func (s *Server) deviceCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    string `json:"device_name"`
		OS      string `json:"os"`
		Version string `json:"app_version"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Name == "" || in.OS == "" || in.Version == "" || len(in.Name) > 256 {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	p := &pending{deviceCode: newToken(), userCode: newUserCode(), name: in.Name, os: in.OS, version: in.Version, state: "pending"}
	s.mu.Lock()
	s.codes[p.deviceCode] = p
	s.byUserCode[p.userCode] = p
	s.mu.Unlock()
	uri := s.URL + "/device"
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code": p.deviceCode, "user_code": p.userCode,
		"verification_uri": uri, "verification_uri_complete": uri + "?code=" + p.userCode,
		"expires_in": codeLifetime, "interval": pollInterval,
	})
}

func (s *Server) deviceToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DeviceCode string `json:"device_code"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.codes[in.DeviceCode]
	switch {
	case p == nil:
		fail(w, http.StatusBadRequest, "expired")
	case s.slowDown:
		fail(w, http.StatusBadRequest, "slow_down")
	case p.state == "pending":
		fail(w, http.StatusBadRequest, "authorization_pending")
	case p.state == "denied":
		fail(w, http.StatusBadRequest, "denied")
	case p.state == "expired":
		fail(w, http.StatusBadRequest, "expired")
	default: // approved: the code is spent
		delete(s.codes, p.deviceCode)
		delete(s.byUserCode, p.userCode)
		now := time.Now()
		d := &device{ID: newUUID(), UserID: p.userID, Name: p.name, OS: p.os, Version: p.version, Created: now, LastSeen: now}
		s.devices[d.ID] = d
		s.writeTokensLocked(w, d)
	}
}

func (s *Server) refreshTokens(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := s.refresh[in.RefreshToken]
	switch {
	case rt == nil:
		fail(w, http.StatusUnauthorized, "invalid_token")
	case rt.used:
		// A spent token used again means a copy exists: sign the device out.
		s.revokeLocked(rt.deviceID)
		fail(w, http.StatusUnauthorized, "device_revoked")
	case s.devices[rt.deviceID].Revoked != nil:
		fail(w, http.StatusUnauthorized, "device_revoked")
	default:
		rt.used = true
		s.writeTokensLocked(w, s.devices[rt.deviceID])
	}
}

func (s *Server) writeTokensLocked(w http.ResponseWriter, d *device) {
	acc, ref := newToken(), newToken()
	s.access[acc] = d.ID
	s.refresh[ref] = &refreshToken{deviceID: d.ID}
	u := s.users[d.UserID]
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": acc, "refresh_token": ref, "token_type": "Bearer",
		"expires_in": accessLifetime, "device_id": d.ID,
		"user": map[string]any{"id": u.ID, "email": u.Email, "email_verified": u.Verified},
	})
}

// --- bearer routes ---

type principal struct {
	user   *user
	device *device
}

func (s *Server) bearer(h func(http.ResponseWriter, *http.Request, principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		tok := strings.TrimPrefix(auth, "Bearer ")
		s.mu.Lock()
		id, ok := s.access[tok]
		var p principal
		if ok {
			p.device = s.devices[id]
			p.user = s.users[p.device.UserID]
			p.device.LastSeen = time.Now()
		}
		s.mu.Unlock()
		switch {
		case !ok:
			fail(w, http.StatusUnauthorized, "invalid_token")
		case p.device.Revoked != nil:
			fail(w, http.StatusUnauthorized, "device_revoked")
		default:
			h(w, r, p)
		}
	}
}

func (s *Server) account(w http.ResponseWriter, _ *http.Request, p principal) {
	writeJSON(w, http.StatusOK, map[string]any{
		"id": p.user.ID, "email": p.user.Email, "email_verified": p.user.Verified, "name": p.user.Name,
		"avatar_url": "", "providers": []string{},
	})
}

func (s *Server) listDevices(w http.ResponseWriter, _ *http.Request, p principal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []map[string]any{}
	for _, d := range s.devices {
		if d.UserID != p.user.ID {
			continue
		}
		list = append(list, map[string]any{
			"id": d.ID, "name": d.Name, "os": d.OS, "app_version": d.Version,
			"created_at": d.Created, "last_seen_at": d.LastSeen, "revoked_at": d.Revoked,
			"revoked_reason": nil, "current": d.ID == p.device.ID,
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["id"].(string) < list[j]["id"].(string) })
	writeJSON(w, http.StatusOK, map[string]any{"devices": list})
}

// Systems is what the website shows under a device.
func (s *Server) Systems(deviceID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.devices[deviceID].Systems)
}

func (s *Server) putSystems(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		Systems *[]string `json:"systems"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Systems == nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p.device.Systems = *in.Systems
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) revokeDevice(w http.ResponseWriter, r *http.Request, p principal) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.devices[id]
	if !uuidShape.MatchString(id) || d == nil || d.UserID != p.user.ID {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	s.revokeLocked(id)
	w.WriteHeader(http.StatusNoContent)
}

// --- keys ---

func (s *Server) getKeys(w http.ResponseWriter, _ *http.Request, p principal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.keys[p.user.ID]
	if k == nil {
		fail(w, http.StatusNotFound, "no_keys")
		return
	}
	writeJSON(w, http.StatusOK, k)
}

func validEnvelope(e *envelope, kind string, epoch int) bool {
	if e == nil {
		return true
	}
	nonce, err1 := base64.RawURLEncoding.DecodeString(e.Nonce)
	wrapped, err2 := base64.RawURLEncoding.DecodeString(e.Wrapped)
	if err1 != nil || err2 != nil || e.Kind != kind || e.Epoch != epoch || len(nonce) != nonceLen ||
		len(wrapped) < minWrapped || len(wrapped) > maxWrapped {
		return false
	}
	return (kind == "passphrase") == (len(e.KDF) > 0)
}

func (s *Server) putKeys(w http.ResponseWriter, r *http.Request, p principal) {
	var in struct {
		ExpectedVersion int64      `json:"expected_version"`
		Epoch           int        `json:"epoch"`
		Passphrase      *envelope  `json:"passphrase"`
		Recovery        *envelope  `json:"recovery"`
		Records         []wireItem `json:"records"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Epoch < 1 || in.ExpectedVersion < 0 || (in.Passphrase == nil && in.Recovery == nil) ||
		!validEnvelope(in.Passphrase, "passphrase", in.Epoch) || !validEnvelope(in.Recovery, "recovery", in.Epoch) ||
		(in.ExpectedVersion == 0 && (in.Passphrase == nil || in.Recovery == nil || in.Epoch != 1)) {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.keys[p.user.ID]
	switch {
	case in.ExpectedVersion == 0 && k != nil:
		fail(w, http.StatusConflict, "conflict")
		return
	case in.ExpectedVersion == 0:
		k = &keyState{Epoch: 1, Version: 1, Passphrase: *in.Passphrase, Recovery: *in.Recovery}
		s.keys[p.user.ID] = k
		writeJSON(w, http.StatusOK, k)
		return
	case k == nil:
		fail(w, http.StatusNotFound, "no_keys")
		return
	case k.Version != in.ExpectedVersion:
		fail(w, http.StatusConflict, "conflict")
		return
	}
	if in.Records != nil {
		s.rekeyLocked(w, p, k, in.Epoch, *in.Passphrase, *in.Recovery, in.Records)
		return
	}
	if in.Epoch != k.Epoch {
		fail(w, http.StatusConflict, "stale_epoch")
		return
	}
	// The epoch's rotation proof stays what the re-key set, as the server
	// requires.
	for _, e := range []*envelope{in.Passphrase, in.Recovery} {
		if e != nil && e.Rotation != k.Passphrase.Rotation {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	if in.Passphrase != nil {
		k.Passphrase = *in.Passphrase
	}
	if in.Recovery != nil {
		k.Recovery = *in.Recovery
	}
	k.Version++
	writeJSON(w, http.StatusOK, k)
}

func (s *Server) rekeyLocked(w http.ResponseWriter, p principal, k *keyState, epoch int, pass, rec envelope, items []wireItem) {
	if epoch != k.Epoch+1 {
		fail(w, http.StatusConflict, "stale_epoch")
		return
	}
	if pass.Rotation == "" || pass.Rotation != rec.Rotation {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	have := s.records[p.user.ID]
	if len(items) != len(have) {
		fail(w, http.StatusConflict, "rekey_incomplete")
		return
	}
	seen := map[string]bool{}
	for _, it := range items {
		if !it.valid(epoch) {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if have[it.ID] == nil || seen[it.ID] {
			fail(w, http.StatusConflict, "rekey_incomplete")
			return
		}
		seen[it.ID] = true
		if it.BaseVersion != have[it.ID].Version {
			fail(w, http.StatusConflict, "conflict") // written meanwhile: read again
			return
		}
	}
	for _, it := range items {
		s.applyLocked(p.user.ID, it, epoch)
	}
	k.Epoch, k.Passphrase, k.Recovery = epoch, pass, rec
	k.Version++
	writeJSON(w, http.StatusOK, k)
}

// --- records ---

type wireItem struct {
	ID          string `json:"id"`
	BaseVersion int64  `json:"base_version"`
	Epoch       int    `json:"epoch"`
	Ciphertext  string `json:"ciphertext"`
	Nonce       string `json:"nonce"`
	Deleted     bool   `json:"deleted"`
}

func (it wireItem) valid(epoch int) bool {
	ct, err1 := base64.RawURLEncoding.DecodeString(it.Ciphertext)
	nonce, err2 := base64.RawURLEncoding.DecodeString(it.Nonce)
	return uuidShape.MatchString(it.ID) && it.BaseVersion >= 0 && it.Epoch == epoch && err1 == nil && err2 == nil &&
		len(nonce) == nonceLen && len(ct) >= minRecordBytes && len(ct) <= maxRecordBytes
}

func (s *Server) applyLocked(userID string, it wireItem, epoch int) pushResult {
	recs := s.records[userID]
	if recs == nil {
		recs = map[string]*record{}
		s.records[userID] = recs
	}
	cur := recs[it.ID]
	var version int64
	if cur != nil {
		version = cur.Version
	}
	s.seq[userID]++
	next := record{
		ID: it.ID, Version: version + 1, Epoch: epoch, Ciphertext: it.Ciphertext, Nonce: it.Nonce,
		Deleted: it.Deleted, Seq: s.seq[userID], UpdatedAt: time.Now().UTC(),
	}
	recs[it.ID] = &next
	s.history[it.ID] = append(s.history[it.ID], next)
	return pushResult{ID: it.ID, Status: "ok", Version: next.Version, Seq: next.Seq}
}

func (s *Server) push(w http.ResponseWriter, r *http.Request, p principal) {
	if !p.user.Verified {
		fail(w, http.StatusForbidden, "email_not_verified")
		return
	}
	var in struct {
		OpID    string     `json:"op_id"`
		Epoch   int        `json:"epoch"`
		Records []wireItem `json:"records"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !uuidShape.MatchString(in.OpID) || in.Epoch < 1 || len(in.Records) == 0 {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if len(in.Records) > maxPushRecords {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	total := 0
	h := sha256.New()
	for _, it := range in.Records {
		if !it.valid(in.Epoch) {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		total += base64.RawURLEncoding.DecodedLen(len(it.Ciphertext))
		var b [9]byte
		binary.BigEndian.PutUint64(b[:8], uint64(it.BaseVersion)) //nolint:gosec // checked non-negative
		if it.Deleted {
			b[8] = 1
		}
		_, _ = fmt.Fprintf(h, "%s|%s|%s|", it.ID, it.Nonce, it.Ciphertext)
		h.Write(b[:])
	}
	if total > maxPushBytes {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))

	s.mu.Lock()
	defer s.mu.Unlock()
	opKey := p.user.ID + "/" + in.OpID
	if op, ok := s.ops[opKey]; ok {
		if op.hash != sum {
			fail(w, http.StatusUnprocessableEntity, "op_id_reused")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": op.results})
		return
	}
	k := s.keys[p.user.ID]
	if k == nil {
		fail(w, http.StatusNotFound, "no_keys")
		return
	}
	if in.Epoch != k.Epoch {
		fail(w, http.StatusConflict, "stale_epoch")
		return
	}
	results := make([]pushResult, 0, len(in.Records))
	for _, it := range in.Records {
		var version int64
		if cur := s.records[p.user.ID][it.ID]; cur != nil {
			version = cur.Version
		}
		if it.BaseVersion != version {
			results = append(results, pushResult{ID: it.ID, Status: "conflict", Version: version})
			continue
		}
		results = append(results, s.applyLocked(p.user.ID, it, in.Epoch))
	}
	s.ops[opKey] = opEntry{hash: sum, results: results}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func makeCursor(seq int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte("fake." + strconv.FormatInt(seq, 10)))
}

func parseCursor(c string) (int64, bool) {
	if c == "" {
		return 0, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || !strings.HasPrefix(string(raw), "fake.") {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(string(raw), "fake."), 10, 64)
	return n, err == nil && n >= 0
}

func (s *Server) pull(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	since, ok := parseCursor(q.Get("since"))
	if !ok {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	limit := defaultPull
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		limit = min(n, maxPull)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.expireCursors && q.Get("since") != "" {
		fail(w, http.StatusGone, "cursor_expired")
		return
	}
	var all []record
	for _, rec := range s.records[p.user.ID] {
		if rec.Seq > since {
			all = append(all, *rec)
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Seq < all[j].Seq })
	more := len(all) > limit
	if more {
		all = all[:limit]
	}
	last := since
	if len(all) > 0 {
		last = all[len(all)-1].Seq
	}
	epoch := 1
	if k := s.keys[p.user.ID]; k != nil {
		epoch = k.Epoch
	}
	if all == nil {
		all = []record{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"records": all, "cursor": makeCursor(last), "more": more, "epoch": epoch})
}

func (s *Server) recordHistory(w http.ResponseWriter, r *http.Request, p principal) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	if !uuidShape.MatchString(id) || s.records[p.user.ID][id] == nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	vs := s.history[id]
	out := make([]record, 0, len(vs))
	for i := len(vs) - 1; i >= 0; i-- {
		v := vs[i]
		v.Seq = 0
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": out})
}

// --- helpers ---

// decode reads one JSON value and refuses unknown fields and trailing data,
// as davish-api does.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if more := dec.Decode(&struct{}{}); !errors.Is(more, io.EOF) {
			err = errors.New("trailing data")
		}
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large")
			return false
		}
		fail(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": ServerMessage}})
}

func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

const userCodeAlphabet = "BCDFGHJKMPQRTVWXY346789"

func newUserCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	out := make([]byte, 0, 9)
	for i, c := range b {
		if i == 4 {
			out = append(out, '-')
		}
		out = append(out, userCodeAlphabet[int(c)%len(userCodeAlphabet)])
	}
	return string(out)
}
