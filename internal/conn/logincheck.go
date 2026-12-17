package conn

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// LoginCheck is the conn:login-check payload. The server sent a banner with
// a link during login and holds the login until the person finishes there,
// as Tailscale SSH in check mode does (#432). The UI shows Message and opens
// URL only when the person asks.
type LoginCheck struct {
	ServerID string `json:"serverID"`
	// Host is the address that sent it: a jump host's when the check comes
	// from a hop, so the person knows which machine is asking.
	Host    string `json:"host"`
	Message string `json:"message"`
	URL     string `json:"url"`
}

// maxBanner caps the banner text the UI is given. A login banner is a few
// lines; anything past this is not read by anyone.
const maxBanner = 2048

// maxLink caps a link taken from a banner.
const maxLink = 2048

var bannerLink = regexp.MustCompile(`https://[^\s<>"'` + "`" + `]+`)

// loginLink returns the first https link in a banner, or "" when it has
// none. Only https: the link is opened in the browser to sign in, and a
// banner is text from a server the person has not logged in to yet. A link
// with a user name in it is skipped, as is one that does not parse.
func loginLink(banner string) string {
	for _, m := range bannerLink.FindAllString(banner, 8) {
		m = strings.TrimRight(m, ".,;:!?)]}")
		if len(m) > maxLink {
			continue
		}
		u, err := url.Parse(m)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			continue
		}
		return u.String()
	}
	return ""
}

// cleanBanner is the banner as the UI shows it: valid UTF-8, no control
// characters other than line breaks and tabs (a banner can carry terminal
// escapes), and at most maxBanner bytes.
func cleanBanner(banner string) string {
	banner = strings.ToValidUTF8(banner, "�")
	var b strings.Builder
	for _, r := range banner {
		if r == '\r' {
			continue
		}
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			continue
		}
		if b.Len()+utf8.RuneLen(r) > maxBanner {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}
