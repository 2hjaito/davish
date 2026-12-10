package ports

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"davish/internal/apperr"
)

// The in-app browser (.claude/docs/adr/0008-in-app-browser.md): one proxy listener
// per server port, on 127.0.0.1 at a port the OS picks, shown in an iframe
// at its own origin. Where pages open in the user's browser instead (Linux),
// a site answers at a localhost name of its own, holds its port on ::1 as
// well (see listeners), and lets a request through on its cookie: see
// admitOutside.

//go:embed nav.js
var navJS []byte

// tokenParam carries a site's token on the page load Davish starts; in the
// user's browser it also names the cookie the token is exchanged for.
const tokenParam = "__davish"

// listenTries is how many ports a site in the user's browser tries before
// giving up on finding one free on both 127.0.0.1 and ::1.
const listenTries = 5

// maxUnused is how many unused tokens a site in the user's browser keeps;
// opening it more often than that drops the oldest.
const maxUnused = 16

// navPath serves the script that reports the page's address to Davish.
const navPath = "/__davish/nav.js"

// Site is one server port opened in the browser.
type Site struct {
	ServerID   string `json:"serverID"`
	RemotePort int    `json:"remotePort"`
	LocalPort  int    `json:"localPort"`
	// Host is the address the site answers at: 127.0.0.1:<port> in the
	// frame, s<id>.localhost:<port> in the user's browser.
	Host string `json:"host"`
	// Token must be in the first URL loaded; see ADR 0008. In the user's
	// browser each Open gives a new one that works once; Sites leaves it out.
	Token string `json:"token"`
	// External is set where pages must open in the user's own browser, not
	// in a frame of Davish's window: see Browser.external.
	External bool `json:"external"`
}

type site struct {
	Site
	srv *http.Server
	lns []net.Listener
	jar http.CookieJar
	// For a site in the user's browser: the value of the cookie a token is
	// exchanged for, and the tokens handed out and not used yet.
	session string
	mu      sync.Mutex
	unused  []string
}

// Browser owns the proxy listeners. Nothing is saved; they end with the app.
type Browser struct {
	conns ClientSource
	log   *slog.Logger
	// external is set on Linux. There, WebKitGTK gives every frame of the
	// window Wails's message handler, and Wails takes a message's origin
	// from the window, not from the frame that sent it: a page in a frame
	// could call every binding. So pages open in the user's browser, and
	// the proxy forbids framing them at all.
	external bool
	// listen is net.Listen; tests stand in for it.
	listen func(network, address string) (net.Listener, error)

	mu sync.Mutex
	// sites holds the open listeners by server and remote port.
	sites map[string]*site
}

// NewBrowser creates the proxy service; call Close on shutdown.
func NewBrowser(conns ClientSource, log *slog.Logger) *Browser {
	return &Browser{conns: conns, log: log, sites: map[string]*site{}, external: runtime.GOOS == "linux", listen: net.Listen}
}

func siteKey(serverID string, port int) string { return serverID + "|" + strconv.Itoa(port) }

// Open returns the listener for the server's port, starting it if needed.
func (b *Browser) Open(serverID string, port int) (Site, error) {
	if port < 1 || port > 65535 {
		return Site{}, apperr.New(apperr.InvalidInput, "port must be 1-65535")
	}
	if _, err := b.conns.Client(serverID); err != nil {
		return Site{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open(serverID, port)
}

// open needs b.mu.
func (b *Browser) open(serverID string, port int) (Site, error) {
	s, err := b.site(serverID, port)
	if err != nil {
		return Site{}, err
	}
	return s.ticket(), nil
}

// site returns the listener for the server's port, starting it if needed;
// it needs b.mu.
func (b *Browser) site(serverID string, port int) (*site, error) {
	if s, ok := b.sites[siteKey(serverID, port)]; ok {
		return s, nil
	}
	lns, err := b.listeners(b.external)
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot open a local port", err)
	}
	jar, _ := cookiejar.New(nil) // never fails without options
	s := &site{
		Site: Site{
			ServerID: serverID, RemotePort: port,
			LocalPort: lns[0].Addr().(*net.TCPAddr).Port,
			External:  b.external,
		},
		lns: lns,
		jar: jar,
	}
	local := strconv.Itoa(s.LocalPort)
	if s.External {
		// A name of its own, so the browser keeps its cookie apart from
		// other programs serving 127.0.0.1 or localhost; no token that
		// lasts, as a site in the frame has.
		s.Host = "s" + secret(8) + ".localhost:" + local
		s.session = secret(16)
	} else {
		s.Host = "127.0.0.1:" + local
		s.Token = secret(16)
	}
	s.srv = &http.Server{Handler: b.handler(s), ReadHeaderTimeout: 30 * time.Second}
	b.sites[siteKey(serverID, port)] = s
	for _, ln := range lns {
		go s.srv.Serve(ln) //nolint:errcheck,gosec // ends with Close
	}
	b.log.Info("browser site opened", "server", serverID, "remote", port, "local", s.LocalPort)
	return s, nil
}

// listeners opens a site's listeners: 127.0.0.1 at a port the OS picks
// and, with both set (a site in the user's browser), ::1 at the same port.
// The site's name, s<id>.localhost, resolves to both, and browsers try ::1
// first, so ::1 must not be left to another program: if it is taken, the
// site tries another port. Where the machine has no IPv6 loopback, the
// browser cannot reach ::1 either, and 127.0.0.1 alone will do.
func (b *Browser) listeners(both bool) ([]net.Listener, error) {
	var err error
	for range listenTries {
		var v4, v6 net.Listener
		if v4, err = b.listen("tcp", "127.0.0.1:0"); err != nil {
			return nil, err
		}
		if !both {
			return []net.Listener{v4}, nil
		}
		port := strconv.Itoa(v4.Addr().(*net.TCPAddr).Port)
		v6, err = b.listen("tcp6", net.JoinHostPort("::1", port))
		switch {
		case err == nil:
			return []net.Listener{v4, v6}, nil
		case noIPv6(err):
			return []net.Listener{v4}, nil
		}
		v4.Close() //nolint:errcheck,gosec // never served
	}
	return nil, err
}

// noIPv6 reports a listen on ::1 refused because the machine has no IPv6
// loopback, as opposed to the port being taken. Sites in the user's browser
// are a Linux thing, so these are its error numbers.
func noIPv6(err error) bool {
	return errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EAFNOSUPPORT) ||
		errors.Is(err, syscall.EPROTONOSUPPORT)
}

// secret is n random bytes in hex.
func secret(n int) string {
	b := make([]byte, n)
	rand.Read(b) //nolint:errcheck,gosec // never fails (crypto/rand)
	return hex.EncodeToString(b)
}

// ticket is the Site to open now: in the user's browser with a new token
// that works once.
func (s *site) ticket() Site {
	t := s.Site
	if s.External {
		t.Token = s.newToken()
	}
	return t
}

// newToken hands out a token for a site in the user's browser.
func (s *site) newToken() string {
	t := secret(16)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.unused) == maxUnused {
		s.unused = s.unused[1:]
	}
	s.unused = append(s.unused, t)
	return t
}

// spend uses up an unused token; false if t is not one.
func (s *site) spend(t string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, u := range s.unused {
		if subtle.ConstantTimeCompare([]byte(t), []byte(u)) == 1 {
			s.unused = slices.Delete(s.unused, i, i+1)
			return true
		}
	}
	return false
}

// Sites lists the open listeners, for mapping local ports back to the VPS.
func (b *Browser) Sites() []Site {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Site, 0, len(b.sites))
	for _, s := range b.sites {
		out = append(out, s.Site)
	}
	slices.SortFunc(out, func(x, y Site) int { return x.LocalPort - y.LocalPort })
	return out
}

// Close stops every listener; the app is quitting.
func (b *Browser) Close() {
	b.mu.Lock()
	all := b.sites
	b.sites = map[string]*site{}
	b.mu.Unlock()
	for _, s := range all {
		s.srv.Close() //nolint:errcheck,gosec // shutting down
		// srv.Close misses a listener whose Serve has not started yet.
		for _, ln := range s.lns {
			ln.Close() //nolint:errcheck,gosec // shutting down
		}
	}
}

// allowed applies ADR 0008 to a site in the Browser app's frame: the right
// Host, and the token or a same-origin Referer/Origin.
//
// Any program on this machine can send such a Referer or Origin; sites in
// the user's browser therefore take only their cookie (admitOutside). In
// the frame the shortcut stays: the frame's page is a third party to the
// app's own page, and WKWebView and WebView2 may drop third-party cookies,
// so a cookie would leave the page's own scripts and images refused.
func (s *site) allowed(r *http.Request) bool {
	self := "127.0.0.1:" + strconv.Itoa(s.LocalPort)
	if r.Host != self {
		return false
	}
	if t := r.URL.Query().Get(tokenParam); t != "" {
		return subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) == 1
	}
	origin := "http://" + self
	if o := r.Header.Get("Origin"); o != "" {
		return o == origin
	}
	ref := r.Header.Get("Referer")
	return ref == origin || strings.HasPrefix(ref, origin+"/")
}

// admitOutside lets a request to a site in the user's browser through: its
// own localhost name, and the site's cookie. The token in the address
// Davish opened ends up in history, so it works once: it is exchanged for
// the cookie and a redirect to the same address without it, and used up
// even when the browser already has the cookie. Anything else is refused;
// false means the response is written.
func (s *site) admitOutside(w http.ResponseWriter, r *http.Request) bool {
	if !strings.EqualFold(r.Host, s.Host) {
		refuse(w)
		return false
	}
	c, err := r.Cookie(tokenParam)
	hasCookie := err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.session)) == 1
	q := r.URL.Query()
	if !q.Has(tokenParam) {
		if !hasCookie {
			refuse(w)
		}
		return hasCookie
	}
	if spent := s.spend(q.Get(tokenParam)); !spent && !hasCookie {
		refuse(w)
		return false
	}
	// Not Secure: the listener speaks plain HTTP on loopback.
	// Lax, not Strict: s<id>.localhost names are cross-site to each other,
	// so a Strict cookie would be held back after mapLocation's redirect
	// from one site to another.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // see above
		Name: tokenParam, Value: s.session, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	clean := url.URL{Scheme: "http", Host: s.Host, Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: withoutToken(r.URL.RawQuery)}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, clean.String(), http.StatusSeeOther)
	return false
}

func refuse(w http.ResponseWriter) {
	http.Error(w, "Davish: this address only opens from Davish", http.StatusForbidden)
}

func (b *Browser) handler(s *site) http.Handler {
	remote := net.JoinHostPort("127.0.0.1", strconv.Itoa(s.RemotePort))
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			client, err := b.conns.Client(s.ServerID)
			if err != nil {
				return nil, err
			}
			return client.DialContext(ctx, "tcp", remote)
		},
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&url.URL{Scheme: "http", Host: remote})
			// The app sees itself addressed as on the server.
			r.Out.Host = "localhost:" + strconv.Itoa(s.RemotePort)
			q := r.Out.URL.Query()
			if q.Has(tokenParam) {
				q.Del(tokenParam)
				r.Out.URL.RawQuery = q.Encode()
			}
			// Plain bodies, so nav.js can be added to HTML.
			r.Out.Header.Del("Accept-Encoding")
			r.Out.Header.Del("Cookie")
			for _, c := range s.jar.Cookies(r.Out.URL) {
				r.Out.AddCookie(c)
			}
			// The app must not see Davish's addresses.
			r.Out.Header.Del("Referer")
			r.Out.Header.Del("Origin")
		},
		Transport:      transport,
		ModifyResponse: func(resp *http.Response) error { return b.rewrite(s, resp) },
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			http.Error(w, "Davish: cannot reach the server's port: "+err.Error(), http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.External {
			if !s.admitOutside(w, r) {
				return
			}
		} else if !s.allowed(r) {
			refuse(w)
			return
		}
		if r.URL.Path == navPath {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(navJS) //nolint:errcheck,gosec // client gone
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

var frameAncestors = regexp.MustCompile(`(?i)\s*frame-ancestors[^;]*;?`)

// rewrite keeps the page in the frame and on the server: cookies to the
// jar, redirects to the matching listener, framing headers off, nav.js in.
// Where pages open outside Davish, framing is forbidden instead.
func (b *Browser) rewrite(s *site, resp *http.Response) error {
	h := resp.Header
	if cs := resp.Cookies(); len(cs) > 0 {
		s.jar.SetCookies(resp.Request.URL, cs)
		h.Del("Set-Cookie")
	}
	if b.external {
		h.Set("X-Frame-Options", "DENY")
		// Added, not set: every policy a page sends is enforced, so the
		// page's own one still applies alongside this.
		h.Add("Content-Security-Policy", "frame-ancestors 'none'")
	} else {
		h.Del("X-Frame-Options")
		for _, k := range []string{"Content-Security-Policy", "Content-Security-Policy-Report-Only"} {
			if v := h.Get(k); v != "" {
				h.Set(k, frameAncestors.ReplaceAllString(v, ""))
			}
		}
	}
	h.Set("Referrer-Policy", "same-origin")
	if loc := h.Get("Location"); loc != "" {
		h.Set("Location", b.mapLocation(s, loc))
	}
	if resp.StatusCode == http.StatusSwitchingProtocols || resp.Request.Method == http.MethodHead {
		return nil
	}
	ct := h.Get("Content-Type")
	if !strings.HasPrefix(ct, "text/html") || h.Get("Content-Encoding") != "" {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	resp.Body.Close() //nolint:errcheck,gosec // replaced below
	if err != nil {
		return err
	}
	body = injectNav(body)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	h.Set("Content-Length", strconv.Itoa(len(body)))
	return nil
}

var headTag = regexp.MustCompile(`(?i)<head[^>]*>`)

func injectNav(body []byte) []byte {
	tag := []byte(`<script src="` + navPath + `"></script>`)
	if loc := headTag.FindIndex(body); loc != nil {
		return slices.Concat(body[:loc[1]], tag, body[loc[1]:])
	}
	return slices.Concat(tag, body)
}

// mapLocation keeps a redirect on the listener that sent it. A redirect to
// the server's own localhost goes to the listener for that port, so the page
// stays on the VPS; a relative one stays where it is. In the frame it
// carries that listener's token: the request that follows a redirect has no
// Referer from the proxy (the frame's parent sent it), so without the token
// it would be refused. In the user's browser the site's cookie carries it,
// and only a redirect to another listener needs a token, a new one.
func (b *Browser) mapLocation(s *site, loc string) string {
	u, err := url.Parse(loc)
	if err != nil {
		return loc
	}
	if !u.IsAbs() {
		// "//host/path" names another site; only a path, query or fragment
		// stays on this listener.
		if u.Host != "" {
			return loc
		}
		if !s.External {
			u.RawQuery = withToken(u.RawQuery, s.Token)
		}
		return u.String()
	}
	if u.Scheme != "http" {
		return loc
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "0.0.0.0", "::1":
	default:
		return loc
	}
	port := 80
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return loc
		}
	}
	target := s
	if port != s.RemotePort {
		b.mu.Lock()
		target, err = b.site(s.ServerID, port)
		b.mu.Unlock()
		if err != nil {
			return loc
		}
	}
	u.Host = target.Host
	switch {
	case !target.External:
		u.RawQuery = withToken(u.RawQuery, target.Token)
	case target != s:
		u.RawQuery = withToken(u.RawQuery, target.newToken())
	}
	return u.String()
}

// withoutToken is query with the token taken out, the rest left as it was.
func withoutToken(query string) string {
	parts := strings.Split(query, "&")
	parts = slices.DeleteFunc(parts, func(p string) bool {
		k, _, _ := strings.Cut(p, "=")
		k, err := url.QueryUnescape(k)
		return err == nil && k == tokenParam
	})
	return strings.Join(parts, "&")
}

// withToken is query with the token added, the rest left as it was.
func withToken(query, token string) string {
	if query == "" {
		return tokenParam + "=" + token
	}
	return query + "&" + tokenParam + "=" + token
}
