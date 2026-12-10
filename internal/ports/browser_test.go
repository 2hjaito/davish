package ports

import (
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestAllowed(t *testing.T) {
	s := &site{Site: Site{LocalPort: 4567, Token: "abc"}}
	cases := []struct {
		host, target, origin, referer string
		want                          bool
	}{
		{"127.0.0.1:4567", "/?__davish=abc", "", "", true},
		{"127.0.0.1:4567", "/?__davish=wrong", "", "", false},
		{"127.0.0.1:4567", "/app.js", "", "http://127.0.0.1:4567/", true},
		{"127.0.0.1:4567", "/ws", "http://127.0.0.1:4567", "", true},
		{"127.0.0.1:4567", "/", "", "", false},
		{"127.0.0.1:4567", "/", "https://evil.example", "", false},
		{"127.0.0.1:4567", "/", "", "http://127.0.0.1:45678/", false},
		{"evil.example:4567", "/?__davish=abc", "", "", false}, // DNS rebinding
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.target, nil)
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.referer != "" {
			r.Header.Set("Referer", c.referer)
		}
		if got := s.allowed(r); got != c.want {
			t.Errorf("%+v: allowed = %v", c, got)
		}
	}
}

func TestInjectNav(t *testing.T) {
	got := string(injectNav([]byte(`<html><HEAD lang="x"><title>a</title></head></html>`)))
	if !strings.Contains(got, `<HEAD lang="x"><script src="/__davish/nav.js"></script><title>`) {
		t.Errorf("got %s", got)
	}
	if !strings.HasPrefix(string(injectNav([]byte("<p>x"))), "<script") {
		t.Error("no head: script not first")
	}
}

func TestMapLocationSamePort(t *testing.T) {
	b := NewBrowser(nil, nil)
	s := &site{Site: Site{ServerID: "s", RemotePort: 3000, LocalPort: 5000, Host: "127.0.0.1:5000", Token: "tok"}}
	for in, want := range map[string]string{
		// The server's own address goes to the listener, with its token.
		"http://localhost:3000/login?x=1": "http://127.0.0.1:5000/login?x=1&__davish=tok",
		"http://127.0.0.1:3000/":          "http://127.0.0.1:5000/?__davish=tok",
		// A relative redirect (fastify's "/" to "/ui/") stays here, with the token.
		"/ui/":     "/ui/?__davish=tok",
		"/a/b?c=d": "/a/b?c=d&__davish=tok",
		"login":    "login?__davish=tok",
		"/ui/#top": "/ui/?__davish=tok#top",
		// Other sites are left alone and never get the token.
		"https://github.com/login": "https://github.com/login",
		"http://example.com/x":     "http://example.com/x",
		"//evil.example/x":         "//evil.example/x",
	} {
		if got := b.mapLocation(s, in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
}

// The request after a redirect has a Referer from the frame's parent, not the
// proxy, so the token in Location is what lets it through.
func TestRedirectKeepsRequestAllowed(t *testing.T) {
	b := NewBrowser(nil, nil)
	s := &site{Site: Site{ServerID: "s", RemotePort: 12103, LocalPort: 5000, Token: "tok"}}
	next := b.mapLocation(s, "/ui/")
	r := httptest.NewRequest("GET", next, nil)
	r.Host = "127.0.0.1:5000"
	r.Header.Set("Referer", "http://wails.localhost/")
	if !s.allowed(r) {
		t.Errorf("redirect target %s refused", next)
	}
	other := &site{Site: Site{LocalPort: 5000, Token: "other"}}
	if other.allowed(r) {
		t.Error("a token from another listener was accepted")
	}
}

func TestFrameAncestorsRemoved(t *testing.T) {
	got := frameAncestors.ReplaceAllString("default-src 'self'; frame-ancestors 'none'; img-src *", "")
	if strings.Contains(got, "frame-ancestors") || !strings.Contains(got, "img-src") {
		t.Errorf("csp = %q", got)
	}
}

// Where pages open outside Davish (Linux), the proxy forbids framing them, so
// the window cannot show a server's page in a frame that could reach Wails's
// message handler; elsewhere it lets the page be framed, as the Browser app
// needs.
func TestRewriteFraming(t *testing.T) {
	for _, external := range []bool{true, false} {
		b := NewBrowser(nil, nil)
		b.external = external
		s := &site{Site: Site{LocalPort: 1, RemotePort: 80}}
		s.jar, _ = cookiejar.New(nil)
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:1/", nil)
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Request:    req,
			Header: http.Header{
				"Content-Type":            {"text/plain"},
				"X-Frame-Options":         {"SAMEORIGIN"},
				"Content-Security-Policy": {"default-src 'self'; frame-ancestors 'self'"},
			},
			Body: io.NopCloser(strings.NewReader("x")),
		}
		if err := b.rewrite(s, resp); err != nil {
			t.Fatal(err)
		}
		xfo := resp.Header.Get("X-Frame-Options")
		csp := strings.Join(resp.Header.Values("Content-Security-Policy"), " | ")
		if external {
			if xfo != "DENY" || !strings.Contains(csp, "frame-ancestors 'none'") || !strings.Contains(csp, "default-src 'self'") {
				t.Errorf("external: X-Frame-Options %q, CSP %q; want DENY, frame-ancestors 'none' and the page's own policy", xfo, csp)
			}
		} else if xfo != "" || strings.Contains(csp, "frame-ancestors") {
			t.Errorf("framed: X-Frame-Options %q, CSP %q; want framing allowed", xfo, csp)
		}
	}
}

// connected reports every server as connected. The tests below only ask for
// nav.js, which the proxy serves itself, so no request reaches a server.
type connected struct{}

func (connected) Client(string) (*ssh.Client, error) { return nil, nil }

// openSite opens port 3000 of a server, in the user's browser when external
// is set (Linux) and in the Browser app's frame otherwise.
func openSite(t *testing.T, external bool) (*Browser, Site, http.Handler) {
	t.Helper()
	b := NewBrowser(connected{}, slog.New(slog.DiscardHandler))
	b.external = external
	t.Cleanup(b.Close)
	st, err := b.Open("srv", 3000)
	if err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	h := b.sites[siteKey("srv", 3000)].srv.Handler
	b.mu.Unlock()
	return b, st, h
}

// serve sends one GET to a site's proxy as a browser would.
func serve(h http.Handler, host, target string, hdr http.Header, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Host = host
	maps.Copy(r.Header, hdr)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// siteCookie is the cookie a token was exchanged for, nil if none.
func siteCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == tokenParam {
			return c
		}
	}
	return nil
}

// In the user's browser the token is in the address Davish opens, so it
// ends up in history: it works once, for a cookie and a redirect to the same
// address without it.
func TestProxyTokenWorksOnce(t *testing.T) {
	b, st, h := openSite(t, true)
	target := navPath + "?x=1&" + tokenParam + "=" + st.Token
	first := serve(h, st.Host, target, nil)
	if first.Code != http.StatusSeeOther {
		t.Fatalf("first use: status %d, want %d", first.Code, http.StatusSeeOther)
	}
	if loc, want := first.Header().Get("Location"), "http://"+st.Host+navPath+"?x=1"; loc != want {
		t.Errorf("Location %q, want %q", loc, want)
	}
	c := siteCookie(first)
	if c == nil {
		t.Fatal("no cookie for the token")
	}
	if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("cookie %+v: want HttpOnly, SameSite=Lax, Path=/", c)
	}
	if c.Value == st.Token {
		t.Error("the cookie is the token, which is in the history")
	}
	if again := serve(h, st.Host, target, nil); again.Code != http.StatusForbidden {
		t.Errorf("second use: status %d, want %d", again.Code, http.StatusForbidden)
	}
	if ok := serve(h, st.Host, navPath+"?x=1", nil, c); ok.Code != http.StatusOK {
		t.Errorf("with the cookie: status %d, want %d", ok.Code, http.StatusOK)
	}
	forged := &http.Cookie{Name: tokenParam, Value: st.Token} //nolint:gosec // a request's cookie
	if w := serve(h, st.Host, navPath, nil, forged); w.Code != http.StatusForbidden {
		t.Errorf("with a made-up cookie: status %d, want %d", w.Code, http.StatusForbidden)
	}
	// Opening the page again hands out a new token, which works once too.
	next, err := b.Open("srv", 3000)
	if err != nil {
		t.Fatal(err)
	}
	if next.Token == st.Token || next.Host != st.Host {
		t.Fatalf("second Open: token %q host %q; want a new token for %q", next.Token, next.Host, st.Host)
	}
	if w := serve(h, st.Host, "/?"+tokenParam+"="+next.Token, nil); w.Code != http.StatusSeeOther {
		t.Errorf("new token: status %d, want %d", w.Code, http.StatusSeeOther)
	}
}

// A token that reaches a browser which already holds the cookie ("Open
// again") is used up all the same, and the address loses it.
func TestProxyTokenIsSpentWithTheCookie(t *testing.T) {
	b, st, h := openSite(t, true)
	c := siteCookie(serve(h, st.Host, "/?"+tokenParam+"="+st.Token, nil))
	if c == nil {
		t.Fatal("no cookie for the token")
	}
	next, err := b.Open("srv", 3000)
	if err != nil {
		t.Fatal(err)
	}
	target := navPath + "?" + tokenParam + "=" + next.Token
	w := serve(h, st.Host, target, nil, c)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "http://"+st.Host+navPath {
		t.Errorf("with the cookie: status %d to %q; want %d to the address without the token", w.Code, w.Header().Get("Location"), http.StatusSeeOther)
	}
	if w := serve(h, st.Host, target, nil); w.Code != http.StatusForbidden {
		t.Errorf("the token again, without the cookie: status %d, want %d", w.Code, http.StatusForbidden)
	}
}

// Any program on this machine can send a Referer or Origin, so in the user's
// browser only the cookie (or an unused token) lets a request through.
func TestProxyRefusesSameOriginRefererWithoutCookie(t *testing.T) {
	_, st, h := openSite(t, true)
	if st.Host == "" {
		t.Fatal("the site has no host")
	}
	for _, host := range []string{st.Host, "127.0.0.1:" + strconv.Itoa(st.LocalPort)} {
		self := "http://" + host
		for _, hdr := range []http.Header{
			{"Referer": {self + "/"}},
			{"Origin": {self}},
			{"Referer": {self + "/"}, "Origin": {self}},
		} {
			if w := serve(h, host, navPath, hdr); w.Code != http.StatusForbidden {
				t.Errorf("%s %v: status %d, want %d", host, hdr, w.Code, http.StatusForbidden)
			}
		}
	}
}

// In the user's browser a site has a localhost name of its own, so its
// cookie is not shared with other programs serving 127.0.0.1 or localhost.
func TestProxyAcceptsItsLocalhostName(t *testing.T) {
	b, st, h := openSite(t, true)
	port := strconv.Itoa(st.LocalPort)
	if !regexp.MustCompile(`^s[0-9a-f]{16}\.localhost:` + port + `$`).MatchString(st.Host) {
		t.Fatalf("host %q, want s<id>.localhost:%s", st.Host, port)
	}
	if w := serve(h, st.Host, "/?"+tokenParam+"="+st.Token, nil); w.Code != http.StatusSeeOther {
		t.Errorf("own name: status %d, want %d", w.Code, http.StatusSeeOther)
	}
	for _, host := range []string{"127.0.0.1:" + port, "localhost:" + port, "s0000000000000000.localhost:" + port, "evil.example:" + port} {
		next, err := b.Open("srv", 3000)
		if err != nil {
			t.Fatal(err)
		}
		if w := serve(h, host, "/?"+tokenParam+"="+next.Token, nil); w.Code != http.StatusForbidden {
			t.Errorf("host %s: status %d, want %d", host, w.Code, http.StatusForbidden)
		}
	}
}

// In the Browser app's frame (macOS, Windows) ADR 0008 holds as it was: the
// page's own requests pass on a same-origin Referer or Origin, and the token
// keeps working, because a cookie in a frame of WKWebView or WebView2 is a
// third-party cookie those may drop.
func TestProxyFramedSiteAcceptsSameOriginReferer(t *testing.T) {
	_, st, h := openSite(t, false)
	if want := "127.0.0.1:" + strconv.Itoa(st.LocalPort); st.Host != want {
		t.Fatalf("host %q, want %q", st.Host, want)
	}
	self := "http://" + st.Host
	if w := serve(h, st.Host, navPath, http.Header{"Referer": {self + "/app"}}); w.Code != http.StatusOK {
		t.Errorf("same-origin Referer: status %d, want %d", w.Code, http.StatusOK)
	}
	if w := serve(h, st.Host, navPath, http.Header{"Origin": {self}}); w.Code != http.StatusOK {
		t.Errorf("same-origin Origin: status %d, want %d", w.Code, http.StatusOK)
	}
	for range 2 {
		if w := serve(h, st.Host, navPath+"?"+tokenParam+"="+st.Token, nil); w.Code != http.StatusOK {
			t.Errorf("token: status %d, want %d", w.Code, http.StatusOK)
		}
	}
	if w := serve(h, st.Host, navPath, nil); w.Code != http.StatusForbidden {
		t.Errorf("nothing: status %d, want %d", w.Code, http.StatusForbidden)
	}
}

// In the user's browser the site's cookie carries a redirect on the same
// site; a redirect to another port goes to that site's own name with a new
// token, since its cookie is not there yet.
func TestMapLocationOutside(t *testing.T) {
	b, st, _ := openSite(t, true)
	b.mu.Lock()
	s := b.sites[siteKey("srv", 3000)]
	b.mu.Unlock()
	for in, want := range map[string]string{
		"/ui/":                        "/ui/",
		"login?x=1":                   "login?x=1",
		"http://localhost:3000/a?b=c": "http://" + st.Host + "/a?b=c",
		"https://github.com/login":    "https://github.com/login",
	} {
		if got := b.mapLocation(s, in); got != want {
			t.Errorf("%s -> %s, want %s", in, got, want)
		}
	}
	got, err := url.Parse(b.mapLocation(s, "http://localhost:4000/x"))
	if err != nil {
		t.Fatal(err)
	}
	other := b.Sites()
	var host string
	for _, o := range other {
		if o.RemotePort == 4000 {
			host = o.Host
		}
	}
	if host == "" || got.Host != host || got.Path != "/x" {
		t.Fatalf("redirect to port 4000 went to %s; want %s/x", got, host)
	}
	b.mu.Lock()
	h := b.sites[siteKey("srv", 4000)].srv.Handler
	b.mu.Unlock()
	if w := serve(h, host, got.RequestURI(), nil); w.Code != http.StatusSeeOther {
		t.Errorf("following the redirect: status %d, want %d", w.Code, http.StatusSeeOther)
	}
}

// hasIPv6Loopback reports whether ::1 can be listened on here.
func hasIPv6Loopback() bool {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		return false
	}
	ln.Close() //nolint:errcheck,gosec // a probe
	return true
}

// addrInUse reports a bind refused because the address is taken
// (EADDRINUSE, or WSAEADDRINUSE on Windows).
func addrInUse(err error) bool {
	var e syscall.Errno
	return errors.As(err, &e) && (e == syscall.EADDRINUSE || e == 10048)
}

// A site's localhost name resolves to ::1 as well as 127.0.0.1, and browsers
// try ::1 first: the site holds its port on both, serves both, and frees
// both on Close.
func TestExternalSiteHoldsIPv6Loopback(t *testing.T) {
	if !hasIPv6Loopback() {
		t.Skip("no IPv6 loopback")
	}
	b, st, _ := openSite(t, true)
	port := strconv.Itoa(st.LocalPort)
	v6 := net.JoinHostPort("::1", port)
	if ln, err := net.Listen("tcp6", v6); err == nil {
		ln.Close() //nolint:errcheck,gosec // test
		t.Fatalf("%s could be listened on while the site is open", v6)
	} else if !addrInUse(err) {
		t.Fatalf("listening on %s: %v, want address in use", v6, err)
	}
	r, err := http.NewRequest(http.MethodGet, "http://"+v6+"/?"+tokenParam+"="+st.Token, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = st.Host
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noFollow.Do(r)
	if err != nil {
		t.Fatalf("request over ::1: %v", err)
	}
	resp.Body.Close() //nolint:errcheck,gosec // test
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("token over ::1: status %d, want %d", resp.StatusCode, http.StatusSeeOther)
	}
	// The client hangs up first, so no closed connection holds the port.
	noFollow.CloseIdleConnections()
	b.Close()
	for _, addr := range []string{v6, net.JoinHostPort("127.0.0.1", port)} {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Errorf("after Close, %s is still taken: %v", addr, err)
			continue
		}
		ln.Close() //nolint:errcheck,gosec // test
	}
}

// When ::1 at the port the OS gave is taken, the site tries another port;
// where the machine has no IPv6 loopback, 127.0.0.1 alone will do, since the
// browser cannot reach ::1 either.
func TestExternalSiteIPv6Fallbacks(t *testing.T) {
	refuse := func(errno syscall.Errno, times int) func(string, string) (net.Listener, error) {
		return func(network, addr string) (net.Listener, error) {
			if network == "tcp6" && times != 0 {
				times--
				return nil, &net.OpError{Op: "listen", Net: network, Err: os.NewSyscallError("bind", errno)}
			}
			return net.Listen(network, addr)
		}
	}
	for name, tc := range map[string]struct {
		listen func(string, string) (net.Listener, error)
		ok     bool
	}{
		"::1 taken once":   {refuse(syscall.EADDRINUSE, 1), true},
		"::1 always taken": {refuse(syscall.EADDRINUSE, -1), false},
		"no ::1":           {refuse(syscall.EADDRNOTAVAIL, -1), true},
		"no IPv6 at all":   {refuse(syscall.EAFNOSUPPORT, -1), true},
		"something else":   {refuse(syscall.EACCES, -1), false},
	} {
		t.Run(name, func(t *testing.T) {
			b := NewBrowser(connected{}, slog.New(slog.DiscardHandler))
			b.external = true
			b.listen = tc.listen
			t.Cleanup(b.Close)
			st, err := b.Open("srv", 3000)
			if (err == nil) != tc.ok {
				t.Fatalf("Open: %v, want ok %v", err, tc.ok)
			}
			if err != nil || !hasIPv6Loopback() || name != "::1 taken once" {
				return
			}
			ln, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(st.LocalPort)))
			if err == nil {
				ln.Close() //nolint:errcheck,gosec // test
				t.Fatal("after the retry, ::1 at the site's port is free")
			}
		})
	}
}
