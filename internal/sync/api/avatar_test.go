package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"davish/internal/sync/api"
)

// toServer sends every request to one test server, whatever its host, and
// tells the server the host it was meant for.
type toServer struct{ base *url.URL }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set("X-Meant-For", r.URL.Host)
	r2.URL.Scheme, r2.URL.Host = t.base.Scheme, t.base.Host
	return http.DefaultTransport.RoundTrip(r2)
}

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")

func pictureServer(t *testing.T, h http.HandlerFunc) *api.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	base, _ := url.Parse(srv.URL)
	c, err := api.New(srv.URL, api.Options{HTTP: &http.Client{Transport: toServer{base}}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAvatarURLAllowed(t *testing.T) {
	for u, want := range map[string]bool{
		"https://res.cloudinary.com/x/image/upload/v1/a.png": true,
		"https://avatars.githubusercontent.com/u/1?v=4":      true,
		"https://lh3.googleusercontent.com/a/abc":            true,
		"":                                false,
		"http://res.cloudinary.com/x.png": false,
		"https://evil.example/x.png":      false,
		"https://res.cloudinary.com.evil.example/x.png":                      false,
		"https://googleusercontent.com/x":                                    false,
		"https://user:pw@res.cloudinary.com/x.png":                           false,
		"https://res.cloudinary.com:8443/x.png":                              false,
		"https://evilgoogleusercontent.com/x":                                false,
		"https://avatars.githubusercontent.com/" + strings.Repeat("a", 3000): false,
	} {
		if got := api.AvatarURLAllowed(u); got != want {
			t.Errorf("AvatarURLAllowed(%q) = %v", u, got)
		}
	}
}

func TestAccountDropsAPictureFromAnotherHost(t *testing.T) {
	avatar := "https://evil.example/x.png"
	c := pictureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "0b9f6c1e-4d2a-4c8e-9f3b-2a1d5e6f7a8b", "email": "a@example.com", "avatar_url": avatar})
	})
	acc, err := c.Account(context.Background(), "tok")
	if err != nil || acc.AvatarURL != "" {
		t.Fatalf("Account = %+v, %v", acc, err)
	}
	avatar = "https://res.cloudinary.com/d/image/upload/v2/a.png"
	acc, err = c.Account(context.Background(), "tok")
	if err != nil || acc.AvatarURL != avatar {
		t.Fatalf("Account = %+v, %v", acc, err)
	}
}

func TestAvatarTicketMustPointAtThePictureHost(t *testing.T) {
	ticket := map[string]any{"url": "https://evil.example/upload", "fields": map[string]string{"signature": "s"}}
	c := pictureServer(t, func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(ticket) })
	if _, err := c.AvatarTicket(context.Background(), "tok"); !errors.Is(err, api.ErrBadResponse) {
		t.Fatalf("a ticket for another host: %v", err)
	}
	ticket["url"] = "https://api.cloudinary.com/v1_1/d/image/upload"
	ticket["fields"] = map[string]string{"file": "x"}
	if _, err := c.AvatarTicket(context.Background(), "tok"); !errors.Is(err, api.ErrBadResponse) {
		t.Fatalf("a ticket that sets the file field: %v", err)
	}
}

func TestUploadAvatarSendsTheFieldsAndTheFile(t *testing.T) {
	var gotHost, gotAuth, gotSig, gotType string
	var gotFile []byte
	c := pictureServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotHost, gotAuth = r.Header.Get("X-Meant-For"), r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		gotSig = r.FormValue("signature")
		f, h, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		gotType = h.Header.Get("Content-Type")
		gotFile, _ = io.ReadAll(f)
		_, _ = w.Write([]byte(`{"version":1798000000,"signature":"cdn-sig"}`))
	})
	ticket := api.AvatarTicket{
		URL:    "https://api.cloudinary.com/v1_1/d/image/upload",
		Fields: map[string]string{"signature": "api-sig", "timestamp": "1", "public_id": "avatars/k"},
	}
	v, sig, err := c.UploadAvatar(context.Background(), ticket, pngBytes, "image/png")
	if err != nil || v != 1798000000 || sig != "cdn-sig" {
		t.Fatalf("UploadAvatar = %d, %q, %v", v, sig, err)
	}
	if gotHost != "api.cloudinary.com" || gotAuth != "" || gotSig != "api-sig" || gotType != "image/png" || !bytes.Equal(gotFile, pngBytes) {
		t.Fatalf("sent host %q auth %q signature %q type %q file %d bytes", gotHost, gotAuth, gotSig, gotType, len(gotFile))
	}
}

func TestFetchAvatar(t *testing.T) {
	body := pngBytes
	var gotAuth string
	c := pictureServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write(body)
	})
	ctx := context.Background()
	if _, _, err := c.FetchAvatar(ctx, "https://evil.example/a.png"); err == nil {
		t.Fatal("fetched from a host the API does not serve pictures from")
	}
	data, kind, err := c.FetchAvatar(ctx, "https://res.cloudinary.com/d/a.png")
	if err != nil || kind != "image/png" || !bytes.Equal(data, pngBytes) || gotAuth != "" {
		t.Fatalf("FetchAvatar = %d bytes, %q, %v (auth %q)", len(data), kind, err, gotAuth)
	}
	body = []byte("<html>not a picture</html>")
	if _, _, err := c.FetchAvatar(ctx, "https://res.cloudinary.com/d/a.png"); !errors.Is(err, api.ErrBadResponse) {
		t.Fatalf("a page taken for a picture: %v", err)
	}
	body = append(append([]byte{}, pngBytes...), make([]byte, api.MaxAvatarBytes)...)
	if _, _, err := c.FetchAvatar(ctx, "https://res.cloudinary.com/d/a.png"); !errors.Is(err, api.ErrResponseTooLarge) {
		t.Fatalf("an oversized picture: %v", err)
	}
}
