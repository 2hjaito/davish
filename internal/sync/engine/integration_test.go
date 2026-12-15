//go:build integration

package engine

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

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/link"
	"davish/internal/vault"
)

// realAccount registers an account on a davish-api on this computer (make
// up in that repository), never the production one. The API allows ten
// registrations an hour from one address.
func realAccount(t *testing.T) *account {
	t.Helper()
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatal("integration tests only run against a local davish-api")
	}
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
	tag := hex.EncodeToString(randomBytes(8))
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
	enrolled := false
	return &account{keys: keys, signIn: func(t *testing.T, name string) (link.Remote, string, string) {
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
		if !enrolled {
			putEnvelopes(t, c, tok.AccessToken)
			enrolled = true
		}
		return tokenRemote{c, tok.AccessToken}, tok.User.ID, tok.DeviceID
	}}
}

// TestTwoComputersRealAPI: two linked computers on a real davish-api; an
// edit on one reaches the other, and a change on both sides goes to the
// later one on both.
func TestTwoComputersRealAPI(t *testing.T) {
	acc := realAccount(t)
	a := acc.join(t, "A")
	a.server(t, "web", "web.example")
	a.link(t)
	b := acc.join(t, "B")
	b.link(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)

	web := a.byName(t)["web"]
	web.Host = "web2.example"
	a.save(t, web)
	a.setting(t, "theme", "dark")
	cycle(t, ea)
	cycle(t, eb)
	if b.byName(t)["web"].Host != "web2.example" || b.settingOf(t, "theme") != "dark" {
		t.Fatalf("B = %+v, theme %v", b.byName(t)["web"], b.settingOf(t, "theme"))
	}

	wa := a.byName(t)["web"]
	wa.Host = "from-a.example"
	a.save(t, wa)
	time.Sleep(1100 * time.Millisecond)
	wb := b.byName(t)["web"]
	wb.Host = "from-b.example"
	b.save(t, wb)
	cycle(t, ea)
	cycle(t, eb)
	cycle(t, ea)
	for name, c := range map[string]*computer{"A": a, "B": b} {
		if h := c.byName(t)["web"].Host; h != "from-b.example" {
			t.Errorf("%s's web = %s, want B's later edit", name, h)
		}
	}
}

// TestADeletionRealAPI: on a real davish-api, a server deleted on A leaves
// B, and only that one, with its password kept.
func TestADeletionRealAPI(t *testing.T) {
	acc := realAccount(t)
	a := acc.join(t, "A")
	for _, n := range []string{"gone", "web", "db", "mail", "cache"} {
		a.server(t, n, n+".example")
	}
	a.save(t, store.Server{Name: "look-alike", Host: "gone.example", Port: 22, User: "deploy", Auth: store.AuthPassword})
	a.link(t)
	b := acc.join(t, "B")
	b.link(t)
	ea, eb := a.engine(nil), b.engine(nil)
	eb.cfg.Secrets = b.sec
	cycle(t, ea)
	cycle(t, eb)
	gone := b.byName(t)["gone"]
	if err := b.sec.Set(gone.ID, store.SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	if err := a.st.Delete(context.Background(), a.byName(t)["gone"].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	cycle(t, eb)
	got := b.byName(t)
	if _, ok := got["gone"]; ok || len(got) != 5 {
		t.Fatalf("B after the deletion: %d servers, gone there %v", len(got), ok)
	}
	if _, ok := got["look-alike"]; !ok {
		t.Fatal("the look-alike went too")
	}
	if v, _ := b.sec.Get(gone.ID, store.SecretPassword); v != "pw" {
		t.Fatal("the password went with the server")
	}
}
