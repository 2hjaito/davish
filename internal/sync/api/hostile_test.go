package api_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"davish/internal/sync/api"
)

// A server that answers what the test says, to check the client never acts
// on an answer that is not the API's shape.
func hostile(t *testing.T, h http.HandlerFunc) *api.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := api.New(srv.URL, api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, body)
	}
}

func b64(n int) string { return base64.RawURLEncoding.EncodeToString(make([]byte, n)) }

const goodToken = "abcdefghijklmnopqrstuvwxyz0123456789ABCD"

func TestRedirectIsNotFollowed(t *testing.T) {
	var hit atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit.Store(true) }))
	defer target.Close()
	c := hostile(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/steal", http.StatusFound)
	})
	_, err := c.Account(context.Background(), goodToken)
	if !errors.Is(err, api.ErrBadResponse) {
		t.Fatalf("got %v", err)
	}
	if hit.Load() {
		t.Fatal("the client followed a redirect with its token")
	}
}

func TestResponseTooLarge(t *testing.T) {
	big := `{"status":"ok","pad":"` + strings.Repeat("x", 300<<10) + `"}`
	err := hostile(t, answer(big)).Health(context.Background())
	if !errors.Is(err, api.ErrResponseTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestMalformedAnswers(t *testing.T) {
	ctx := context.Background()
	user := `"user":{"id":"0d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f","email":"a@example.com","email_verified":true}`
	tokens := func(access, typ string) string {
		return `{"access_token":"` + access + `","refresh_token":"` + goodToken + `","token_type":"` + typ +
			`","expires_in":900,"device_id":"1d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f",` + user + `}`
	}
	code := func(uri, userCode string, interval int) string {
		return fmt.Sprintf(`{"device_code":%q,"user_code":%q,"verification_uri":%q,"expires_in":600,"interval":%d}`,
			goodToken, userCode, uri, interval)
	}
	record := func(id, nonce, ct string) string {
		return fmt.Sprintf(`{"id":%q,"version":1,"epoch":1,"ciphertext":%q,"nonce":%q,"deleted":false,"seq":1,"updated_at":"2026-12-08T00:00:00Z"}`,
			id, ct, nonce)
	}
	goodID := "0d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f"
	info := api.DeviceInfo{Name: "Mac", OS: "darwin", AppVersion: "1"}

	cases := map[string]struct {
		body string
		call func(*api.Client) error
	}{
		"not json":      {"<html>", func(c *api.Client) error { return c.Health(ctx) }},
		"health not ok": {`{"status":"down"}`, func(c *api.Client) error { return c.Health(ctx) }},
		"token too short": {tokens("short", "Bearer"), func(c *api.Client) error {
			_, err := c.Refresh(ctx, goodToken)
			return err
		}},
		"token type": {tokens(goodToken, "Basic"), func(c *api.Client) error {
			_, err := c.Refresh(ctx, goodToken)
			return err
		}},
		"verification uri javascript": {code("javascript:alert(1)", "BCDF-GHJK", 5), func(c *api.Client) error {
			_, err := c.DeviceCode(ctx, info)
			return err
		}},
		"verification uri plain http": {code("http://evil.example/device", "BCDF-GHJK", 5), func(c *api.Client) error {
			_, err := c.DeviceCode(ctx, info)
			return err
		}},
		"verification uri with credentials": {code("https://a:b@davish.app/device", "BCDF-GHJK", 5), func(c *api.Client) error {
			_, err := c.DeviceCode(ctx, info)
			return err
		}},
		"user code shape": {code("https://davish.app/device", "AAAA-AAAA", 5), func(c *api.Client) error {
			_, err := c.DeviceCode(ctx, info)
			return err
		}},
		"poll interval huge": {code("https://davish.app/device", "BCDF-GHJK", 99999), func(c *api.Client) error {
			_, err := c.DeviceCode(ctx, info)
			return err
		}},
		"record nonce short": {`{"records":[` + record(goodID, b64(12), b64(64)) + `],"cursor":"","more":false,"epoch":1}`, func(c *api.Client) error {
			_, err := c.Pull(ctx, goodToken, "")
			return err
		}},
		"record too large": {`{"records":[` + record(goodID, b64(24), b64(api.MaxRecordBytes+1)) + `],"cursor":"","more":false,"epoch":1}`, func(c *api.Client) error {
			_, err := c.Pull(ctx, goodToken, "")
			return err
		}},
		"record id not a uuid": {`{"records":[` + record("../../etc", b64(24), b64(64)) + `],"cursor":"","more":false,"epoch":1}`, func(c *api.Client) error {
			_, err := c.Pull(ctx, goodToken, "")
			return err
		}},
		"cursor with odd characters": {`{"records":[],"cursor":"a b/c","more":false,"epoch":1}`, func(c *api.Client) error {
			_, err := c.Pull(ctx, goodToken, "")
			return err
		}},
		"push results missing": {`{"results":[]}`, func(c *api.Client) error {
			_, err := c.Push(ctx, goodToken, api.Push{OpID: goodID, Epoch: 1, Records: []api.PushItem{
				{ID: goodID, Epoch: 1, Nonce: make([]byte, 24), Ciphertext: make([]byte, 32)}}})
			return err
		}},
		"push result for another id": {`{"results":[{"id":"9d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f","status":"ok","version":1}]}`, func(c *api.Client) error {
			_, err := c.Push(ctx, goodToken, api.Push{OpID: goodID, Epoch: 1, Records: []api.PushItem{
				{ID: goodID, Epoch: 1, Nonce: make([]byte, 24), Ciphertext: make([]byte, 32)}}})
			return err
		}},
		"push status unknown": {`{"results":[{"id":"` + goodID + `","status":"maybe","version":1}]}`, func(c *api.Client) error {
			_, err := c.Push(ctx, goodToken, api.Push{OpID: goodID, Epoch: 1, Records: []api.PushItem{
				{ID: goodID, Epoch: 1, Nonce: make([]byte, 24), Ciphertext: make([]byte, 32)}}})
			return err
		}},
		"keys kind swapped": {`{"epoch":1,"version":1,"passphrase":{"kind":"recovery","epoch":1,"nonce":"` + b64(24) + `","wrapped":"` + b64(80) +
			`"},"recovery":{"kind":"recovery","epoch":1,"nonce":"` + b64(24) + `","wrapped":"` + b64(80) + `"}}`, func(c *api.Client) error {
			_, err := c.Keys(ctx, goodToken)
			return err
		}},
		"history of another record": {`{"versions":[` + record("9d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f", b64(24), b64(64)) + `]}`, func(c *api.Client) error {
			_, err := c.History(ctx, goodToken, goodID)
			return err
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.call(hostile(t, answer(tc.body)))
			if !errors.Is(err, api.ErrBadResponse) {
				t.Fatalf("got %v, want ErrBadResponse", err)
			}
		})
	}
}

func TestOddErrorCodeIsDropped(t *testing.T) {
	c := hostile(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, `{"error":{"code":"<script>alert(1)</script>","message":"click here"}}`)
	})
	err := c.Health(context.Background())
	var e *api.Error
	if !errors.As(err, &e) || e.Code != "" || e.Status != 400 || strings.Contains(err.Error(), "click") {
		t.Fatalf("got %#v", err)
	}
}

func TestTokenOnlyWhenGiven(t *testing.T) {
	var auth atomic.Value
	c := hostile(t, func(w http.ResponseWriter, r *http.Request) {
		auth.Store(r.Header.Get("Authorization"))
		answer(`{"status":"ok"}`)(w, r)
	})
	if err := c.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := auth.Load().(string); got != "" {
		t.Fatalf("health sent Authorization %q", got)
	}
}
