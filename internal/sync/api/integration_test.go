//go:build integration

package api_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"testing"
	"time"

	"davish/internal/sync/api"
)

// TestRealAPI talks to a davish-api that runs on this computer (make up in
// that repository), named by DAVISH_SYNC_URL. It never talks to the
// production API: tests do not touch real services.
func TestRealAPI(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set: start davish-api with make up and point it there")
	}
	u, err := api.CheckBaseURL(base)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "http" {
		t.Fatalf("integration tests only run against a local davish-api, not %s", redact(u))
	}
	c, err := api.New(base, api.Options{UserAgent: "Davish/integration-test"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := c.Health(ctx); err != nil {
		t.Fatalf("health: %v", err)
	}
	v, err := c.Version(ctx)
	if err != nil || v.CurrentAPI != 1 {
		t.Fatalf("version = %+v, %v", v, err)
	}

	// The device flow starts against the real server and its code has the
	// shape the client checks; nobody approves it, so polling waits.
	code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: "Integration test", OS: "test", AppVersion: "0.0.0"})
	if err != nil {
		t.Fatalf("device code: %v", err)
	}
	if _, err := c.DeviceToken(ctx, code.DeviceCode); !isPending(err) {
		t.Fatalf("first poll = %v, want authorization_pending", err)
	}
	// Without a token every device route refuses.
	if _, err := c.Keys(ctx, ""); !api.IsAuth(err) {
		t.Fatalf("keys without a token = %v", err)
	}
}

// TestRealAPIRoundTrip runs a whole device's life against the local server: a
// person registers and signs in on the website, approves this device's code,
// and the device sets up keys, pushes, pulls, reads history, refreshes its
// tokens and signs itself out. Every value the client checks comes from the
// real davish-api, so a change in the server's shapes fails here.
func TestRealAPIRoundTrip(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatalf("integration tests only run against a local davish-api")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c, err := api.New(base, api.Options{UserAgent: "Davish/integration-test"})
	if err != nil {
		t.Fatal(err)
	}

	// The device asks to sign in.
	code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: "Integration test", OS: "test", AppVersion: "0.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	// A person approves it on the website.
	web := newWebSession(t, base)
	web.post(t, "/v1/auth/device/approve", map[string]string{"user_code": code.UserCode}, http.StatusNoContent)

	tok, err := c.DeviceToken(ctx, code.DeviceCode)
	if err != nil {
		t.Fatalf("device token: %v", err)
	}
	at := tok.AccessToken
	if acc, err := c.Account(ctx, at); err != nil || acc.ID != tok.User.ID {
		t.Fatalf("account = %+v, %v", acc, err)
	}

	pass, rec := envelopes(t, 1)
	if _, err := c.PutKeys(ctx, at, api.PutKeys{Epoch: 1, Passphrase: pass, Recovery: rec}); err != nil {
		t.Fatalf("put keys: %v", err)
	}
	if _, err := c.PutKeys(ctx, at, api.PutKeys{Epoch: 1, Passphrase: pass, Recovery: rec}); !errors.Is(err, api.ErrConflict) {
		t.Fatalf("second setup = %v, want conflict", err)
	}

	id := randomUUID(t)
	first := item(t, id, 0, 1)
	res, err := c.Push(ctx, at, api.Push{OpID: randomUUID(t), Epoch: 1, Records: []api.PushItem{first}})
	if err != nil || res[0].Status != api.PushOK || res[0].Version != 1 {
		t.Fatalf("push = %+v, %v", res, err)
	}
	res, err = c.Push(ctx, at, api.Push{OpID: randomUUID(t), Epoch: 1, Records: []api.PushItem{item(t, id, 0, 1)}})
	if err != nil || res[0].Status != api.PushConflict {
		t.Fatalf("conflicting push = %+v, %v", res, err)
	}
	page, err := c.Pull(ctx, at, "")
	if err != nil || len(page.Records) != 1 || !bytes.Equal(page.Records[0].Ciphertext, first.Ciphertext) {
		t.Fatalf("pull = %+v, %v", page, err)
	}
	if vs, err := c.History(ctx, at, id); err != nil || len(vs) != 1 {
		t.Fatalf("history = %+v, %v", vs, err)
	}

	next, err := c.Refresh(ctx, tok.RefreshToken)
	if err != nil || next.DeviceID != tok.DeviceID {
		t.Fatalf("refresh = %+v, %v", next, err)
	}
	if list, err := c.Devices(ctx, next.AccessToken); err != nil || len(list) != 1 || !list[0].Current {
		t.Fatalf("devices = %+v, %v", list, err)
	}
	if err := c.RevokeDevice(ctx, next.AccessToken, next.DeviceID); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	// davish-api deletes the tokens on sign-out, so this is invalid_token
	// (spec 7 says device_revoked; either one means "sign in again").
	if _, err := c.Keys(ctx, next.AccessToken); !errors.Is(err, api.ErrInvalidToken) {
		t.Fatalf("after sign out = %v, want invalid_token", err)
	}
}

// webSession is the website's side: a cookie and the CSRF token.
type webSession struct {
	base string
	hc   *http.Client
	csrf string
}

func newWebSession(t *testing.T, base string) *webSession {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := &webSession{base: base, hc: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	email := "it-" + randomHex(t, 6) + "@example.test"
	password := "it-" + randomHex(t, 16)
	w.post(t, "/v1/auth/register", map[string]string{"email": email, "password": password}, http.StatusAccepted)
	var login struct {
		CSRF string `json:"csrf"`
	}
	w.decode(t, w.post(t, "/v1/auth/login", map[string]string{"email": email, "password": password}, http.StatusOK), &login)
	if login.CSRF == "" {
		t.Fatal("login gave no CSRF token")
	}
	w.csrf = login.CSRF
	return w
}

func (w *webSession) post(t *testing.T, path string, body any, want int) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, w.base+path, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if w.csrf != "" {
		req.Header.Set("X-CSRF", w.csrf)
	}
	resp, err := w.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != want {
		resp.Body.Close()
		t.Fatalf("POST %s = %d, want %d", path, resp.StatusCode, want)
	}
	return resp
}

func (w *webSession) decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func randomUUID(t *testing.T) string {
	t.Helper()
	h := randomHex(t, 16)
	return h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-a" + h[17:20] + "-" + h[20:32]
}

func isPending(err error) bool {
	return err != nil && (errors.Is(err, api.ErrAuthorizationPending) || errors.Is(err, api.ErrSlowDown))
}

func redact(u *url.URL) string { return u.Scheme + "://" + u.Host }
