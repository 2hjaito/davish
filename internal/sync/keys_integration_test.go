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

// webAccount is one person on the website side: registered and signed in
// once, able to approve any number of device codes.
type webAccount struct {
	base string
	hc   *http.Client
	csrf string
}

func newWebAccount(t *testing.T, base string) *webAccount {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	w := &webAccount{base: base, hc: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	email, password := "it-"+hex.EncodeToString(b)+"@example.test", "it-pass-"+hex.EncodeToString(b)
	w.post(t, "/v1/auth/register", map[string]string{"email": email, "password": password}, http.StatusAccepted).Body.Close()
	resp := w.post(t, "/v1/auth/login", map[string]string{"email": email, "password": password}, http.StatusOK)
	var login struct {
		CSRF string `json:"csrf"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&login)
	resp.Body.Close()
	w.csrf = login.CSRF
	return w
}

func (w *webAccount) post(t *testing.T, path string, body any, want int) *http.Response {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, w.base+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if w.csrf != "" {
		req.Header.Set("X-CSRF", w.csrf)
	}
	resp, err := w.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != want {
		t.Fatalf("POST %s = %d, want %d", path, resp.StatusCode, want)
	}
	return resp
}

// signedInKeys signs a new "computer" (its own keychain) into the account.
func signedInKeys(t *testing.T, base string, web *webAccount) (*Keys, *fakeKeyring) {
	t.Helper()
	kr := newKeyring()
	states := make(chan Status, 16)
	a := NewAuth(AuthConfig{
		Beta: true, BaseURL: base, Keyring: kr,
		Device: api.DeviceInfo{Name: "Integration test", OS: "test", AppVersion: "0.0.0"},
		Emit:   func(s Status) { states <- s },
		wait:   sleep, // davish-api answers slow_down to faster polls
	})
	t.Cleanup(a.Close)
	s, err := a.SignIn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	web.post(t, "/v1/auth/device/approve", map[string]string{"user_code": s.UserCode}, http.StatusNoContent).Body.Close()
	deadline := time.After(40 * time.Second)
	for s.State != StateSignedIn {
		select {
		case s = <-states:
			if s.State == StateSignedOut {
				t.Fatalf("sign-in ended: %+v", s)
			}
		case <-deadline:
			t.Fatal("never signed in")
		}
	}
	return NewKeys(a), kr
}

// TestRealKeys turns sync on from one computer of a fresh account and opens
// it on two others, against a davish-api on this computer only.
func TestRealKeys(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatal("integration tests only run against a local davish-api")
	}
	ctx := context.Background()
	web := newWebAccount(t, base)

	first, kr1 := signedInKeys(t, base, web)
	if s, err := first.Status(ctx); err != nil || s != KeysNone {
		t.Fatalf("fresh account = %s, %v", s, err)
	}
	kit, err := first.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.SetUp(ctx, "another long phrase"); err != ErrKeysExist {
		t.Fatalf("second setup = %v", err)
	}

	second, kr2 := signedInKeys(t, base, web)
	if s, _ := second.Status(ctx); s != KeysLocked {
		t.Fatalf("second computer = %s", s)
	}
	if err := second.Unlock(ctx, "a long and private phrasE", kit.SecretKey); err != ErrWrongUnlock {
		t.Fatalf("wrong passphrase = %v", err)
	}
	if err := second.Unlock(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatal(err)
	}
	third, kr3 := signedInKeys(t, base, web)
	if err := third.UnlockWithRecovery(ctx, kit.RecoveryKey); err != nil {
		t.Fatal(err)
	}
	if vk := string(heldVK(t, kr1)); vk != string(heldVK(t, kr2)) || vk != string(heldVK(t, kr3)) {
		t.Fatal("the computers hold different keys")
	}
}
