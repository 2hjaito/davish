//go:build integration

package link

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"os"
	"testing"
	"time"

	"davish/internal/sync/api"
	"davish/internal/vault"
)

// TestFourCellsRealAPI runs the four cases of spec 3.2 against a davish-api
// on this computer (make up in that repository), never the production one.
// It registers one account per case; the API allows ten an hour from one
// address.
func TestFourCellsRealAPI(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatal("integration tests only run against a local davish-api")
	}
	fourCells(t, func(t *testing.T) account { return realAccount(t, base) })
}

func realAccount(t *testing.T, base string) account {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	web := &http.Client{Jar: jar, Timeout: 20 * time.Second}
	csrf := ""
	post := func(path string, body any, want int) *http.Response {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if csrf != "" {
			req.Header.Set("X-CSRF", csrf)
		}
		resp, err := web.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want {
			resp.Body.Close()
			t.Fatalf("POST %s = %d, want %d", path, resp.StatusCode, want)
		}
		return resp
	}
	tag := hex.EncodeToString(randomBytes(t, 8))
	email, password := "it-"+tag+"@example.test", "it-pass-"+tag
	post("/v1/auth/register", map[string]string{"email": email, "password": password}, http.StatusAccepted).Body.Close()
	resp := post("/v1/auth/login", map[string]string{"email": email, "password": password}, http.StatusOK)
	var login struct {
		CSRF string `json:"csrf"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&login)
	resp.Body.Close()
	csrf = login.CSRF

	keys, err := vault.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	enveloped := false
	return account{keys: keys, sign: func(t *testing.T, name string) device {
		t.Helper()
		c, err := api.New(base, api.Options{UserAgent: "Davish/integration-test"})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: name, OS: "test", AppVersion: "0.0.0"})
		if err != nil {
			t.Fatal(err)
		}
		post("/v1/auth/device/approve", map[string]string{"user_code": code.UserCode}, http.StatusNoContent).Body.Close()
		tok, err := c.DeviceToken(ctx, code.DeviceCode)
		if err != nil {
			t.Fatalf("device token: %v", err)
		}
		if !enveloped {
			putEnvelopes(t, c, tok.AccessToken)
			enveloped = true
		}
		return device{remote: tokenRemote{c, tok.AccessToken}, user: tok.User.ID, email: email,
			device: tok.DeviceID, codec: newCodec(t, keys, tok.User.ID)}
	}}
}
