package webui

import (
	_ "embed"
	"net/http"
)

//go:embed signin.html
var signInPage []byte

// The CSP allows no inline script, so the page's is a file of its own.
//
//go:embed signin.js
var signInScript []byte

func signInJS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(signInScript)
}

// signIn is the page a browser without the token lands on.
func signIn(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(signInPage)
}
