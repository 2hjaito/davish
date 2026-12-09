//go:build integration

package sync

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"testing"
	"time"

	"davish/internal/sync/api"
)

// TestRealSignIn signs in against a davish-api on this computer (make up in
// that repository, DAVISH_SYNC_URL=http://127.0.0.1:8080): a person approves
// the code on the website side, the device gets its session, refreshes it
// twice (each rotation kept in the keychain), and signs out. It never runs
// against a non-local API.
func TestRealSignIn(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatal("integration tests only run against a local davish-api")
	}
	kr := newKeyring()
	states := make(chan Status, 64)
	auth := NewAuth(AuthConfig{
		Beta: true, BaseURL: base, Keyring: kr,
		Device: api.DeviceInfo{Name: "Integration test", OS: "test", AppVersion: "0.0.0"},
		Emit:   func(s Status) { states <- s },
		// The real wait: davish-api answers slow_down to a device that polls
		// faster than the interval it gave, and never hands out tokens then.
		wait: sleep,
	})
	defer auth.Close()
	ctx := context.Background()

	s, err := auth.SignIn(ctx)
	if err != nil || s.State != StateSigningIn {
		t.Fatalf("sign in = %+v, %v", s, err)
	}
	approveOnWeb(t, base, s.UserCode)

	deadline := time.After(40 * time.Second)
	for s.State != StateSignedIn {
		select {
		case s = <-states:
			if s.State == StateSignedOut {
				t.Fatalf("sign-in ended: %+v", s)
			}
		case <-deadline:
			t.Fatalf("never signed in: %+v", auth.Status())
		}
	}

	for i := range 2 {
		before := kr.get(keyDevice)
		auth.mu.Lock()
		auth.expiry = time.Time{} // force a refresh
		auth.mu.Unlock()
		if _, err := auth.Token(ctx); err != nil {
			t.Fatalf("refresh %d: %v", i+1, err)
		}
		if kr.get(keyDevice) == before {
			t.Fatalf("refresh %d did not keep the rotated token", i+1)
		}
	}
	if got := auth.Refresh(ctx); got.Email == "" || got.Devices != 1 {
		t.Fatalf("account = %+v", got)
	}

	tok, _ := auth.Token(ctx)
	if err := auth.SignOut(ctx); err != nil {
		t.Fatal(err)
	}
	if kr.get(keyDevice) != "" {
		t.Fatal("the session stayed in the keychain")
	}
	c, _ := api.New(base, api.Options{})
	if _, err := c.Account(ctx, tok); !api.IsAuth(err) {
		t.Fatalf("the server still accepts the token after sign-out: %v", err)
	}
}

// approveOnWeb registers an account on the website side and approves code,
// as the person does in the browser.
func approveOnWeb(t *testing.T, base, code string) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	email, password := "it-"+hex.EncodeToString(b)+"@example.test", "it-pass-"+hex.EncodeToString(b)

	post := func(path, csrf string, body any, want int) *http.Response {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if csrf != "" {
			req.Header.Set("X-CSRF", csrf)
		}
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			t.Fatalf("POST %s = %d, want %d", path, resp.StatusCode, want)
		}
		return resp
	}
	post("/v1/auth/register", "", map[string]string{"email": email, "password": password}, http.StatusAccepted).Body.Close()
	resp := post("/v1/auth/login", "", map[string]string{"email": email, "password": password}, http.StatusOK)
	var login struct {
		CSRF string `json:"csrf"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&login)
	resp.Body.Close()
	post("/v1/auth/device/approve", login.CSRF, map[string]string{"user_code": code}, http.StatusNoContent).Body.Close()
}
