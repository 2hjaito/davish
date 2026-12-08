package api

import "testing"

func TestCheckBaseURL(t *testing.T) {
	ok := map[string]string{
		"https://api.davish.app":       "https://api.davish.app",
		"https://api.davish.app/":      "https://api.davish.app",
		" https://api.davish.app:8443": "https://api.davish.app:8443",
		"http://127.0.0.1:8080":        "http://127.0.0.1:8080",
		"http://localhost:8080":        "http://localhost:8080",
		"http://[::1]:8080":            "http://[::1]:8080",
	}
	for in, want := range ok {
		u, err := CheckBaseURL(in)
		if err != nil || u.String() != want {
			t.Errorf("CheckBaseURL(%q) = %v, %v; want %s", in, u, err, want)
		}
	}
	for _, in := range []string{
		"",
		"https://",
		"http://api.davish.app",            // plain http off the loopback
		"http://127.0.0.1.evil.example",    // looks like the loopback, is not
		"http://localhost.evil.example",    // same
		"ftp://api.davish.app",             // another scheme
		"javascript:alert(1)",              // not a URL to talk to
		"https://user:pw@api.davish.app",   // credentials
		"https://api.davish.app/v1",        // a path
		"https://api.davish.app?x=1",       // a query
		"https://api.davish.app#frag",      // a fragment
		"//api.davish.app",                 // no scheme
		"api.davish.app",                   // no scheme
		"https://:443",                     // no host name
		"file:///etc/passwd",               // a file
		"https://api.davish.app\n.evil.co", // a control character
	} {
		if u, err := CheckBaseURL(in); err == nil {
			t.Errorf("CheckBaseURL(%q) accepted as %s", in, u)
		}
	}
}

func TestWebURL(t *testing.T) {
	for in, want := range map[string]bool{
		"https://davish.app/device":           true,
		"https://davish.app/device?code=ABCD": true,
		"http://localhost:5173/device":        true,
		"http://davish.app/device":            false,
		"https://user@davish.app/device":      false,
		"javascript:alert(1)":                 false,
		"data:text/html,<script>":             false,
		"file:///etc/passwd":                  false,
		"https:///device":                     false,
	} {
		if got := webURL(in); got != want {
			t.Errorf("webURL(%q) = %v, want %v", in, got, want)
		}
	}
}
