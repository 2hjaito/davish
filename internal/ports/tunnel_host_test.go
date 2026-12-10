package ports

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	reached := 0
	h := localOnly(8080, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	cases := []struct {
		name, host, origin string
		want               int
	}{
		{"loopback ip", "127.0.0.1:8080", "", 200},
		{"localhost", "localhost:8080", "", 200},
		{"localhost upper case", "LocalHost:8080", "", 200},
		{"ipv6 loopback", "[::1]:8080", "", 200},
		{"same-origin fetch", "127.0.0.1:8080", "http://127.0.0.1:8080", 200},
		{"rebound name", "evil.example:8080", "", 403},
		{"rebound name with origin", "evil.example:8080", "http://evil.example:8080", 403},
		{"wrong port", "127.0.0.1:9090", "", 403},
		{"no port", "127.0.0.1", "", 403},
		{"cross-site origin", "127.0.0.1:8080", "https://evil.example", 403},
		{"other local port as origin", "127.0.0.1:8080", "http://127.0.0.1:3000", 403},
		{"look-alike suffix", "127.0.0.1.evil.example:8080", "", 403},
	}
	for _, c := range cases {
		reached = 0
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want || (c.want == 200) != (reached == 1) {
			t.Errorf("%s: status %d, reached %d; want %d", c.name, rec.Code, reached, c.want)
		}
	}
}
