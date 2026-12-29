package api

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Limits of what the client sends and accepts. They follow davish-api
// (spec 8.3) and bound what a hostile server can make the client hold.
const (
	NonceLen        = 24
	MaxRecordBytes  = 128 << 10
	MinRecordBytes  = 16 // an AEAD tag at least
	MaxPushRecords  = 100
	MaxPushBytes    = 4 << 20
	DefaultPull     = 200
	minWrapped      = 32
	maxWrapped      = 128
	minSalt         = 16
	maxSalt         = 64
	maxRotation     = 64
	maxCursor       = 256
	maxDeviceName   = 64
	maxShortField   = 32
	maxEmail        = 254
	maxNameBytes    = 400
	maxDevices      = 100
	maxHistory      = 100
	maxPollInterval = 60
	maxCodeLifetime = 3600
)

var (
	uuidShape     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	tokenShape    = regexp.MustCompile(`^[A-Za-z0-9_-]{20,100}$`)
	userCodeShape = regexp.MustCompile(`^[BCDFGHJKMPQRTVWXY346789]{4}-[BCDFGHJKMPQRTVWXY346789]{4}$`)
	cursorShape   = regexp.MustCompile(`^[A-Za-z0-9_-]*$`)
)

// ValidID reports whether id is a record or device id as the server writes it.
func ValidID(id string) bool { return uuidShape.MatchString(id) }

// CheckBaseURL accepts the API's origin: https with a host, or plain http on
// the loopback (a davish-api in Docker on this computer). No credentials,
// query or fragment, and no path, so every route is the server's own.
func CheckBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil {
		return nil, fmt.Errorf("sync url: %w", err)
	}
	switch {
	case u.Host == "" || u.Hostname() == "":
		return nil, fmt.Errorf("sync url: no host")
	case u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "":
		return nil, fmt.Errorf("sync url: only an origin is allowed")
	case u.Path != "":
		return nil, fmt.Errorf("sync url: a path is not allowed")
	case u.Scheme == "https":
	case u.Scheme == "http" && loopback(u.Hostname()):
	default:
		return nil, fmt.Errorf("sync url: must be https")
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// webURL accepts a link the server asks the app to open in the browser: https
// only (or loopback http in development), with no credentials. The app shows
// the user code next to it, and S2 checks the host too.
func webURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || len(raw) > 2048 {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && loopback(u.Hostname()))
}

func shortText(s string, limit int) bool {
	return s != "" && len(s) <= limit*4 && !strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func (c DeviceCode) valid() bool {
	return tokenShape.MatchString(c.DeviceCode) && userCodeShape.MatchString(c.UserCode) &&
		webURL(c.VerificationURI) && (c.VerificationURIComplete == "" || webURL(c.VerificationURIComplete)) &&
		c.ExpiresIn > 0 && c.ExpiresIn <= maxCodeLifetime && c.Interval > 0 && c.Interval <= maxPollInterval
}

func (u User) valid() bool {
	return ValidID(u.ID) && len(u.Email) <= maxEmail
}

func (t Tokens) valid() bool {
	return tokenShape.MatchString(t.AccessToken) && tokenShape.MatchString(t.RefreshToken) &&
		strings.EqualFold(t.TokenType, "bearer") && t.ExpiresIn > 0 && ValidID(t.DeviceID) && t.User.valid()
}

func (a Account) valid() bool {
	return ValidID(a.ID) && len(a.Email) <= maxEmail && len(a.Name) <= maxNameBytes
}

func (d Device) valid() bool {
	return ValidID(d.ID) && shortText(d.Name, maxDeviceName) && len(d.OS) <= 4*maxShortField && len(d.AppVersion) <= 4*maxShortField
}

func (e Envelope) valid(kind string, epoch int) bool {
	if e.Kind != kind || e.Epoch != epoch || len(e.Nonce) != NonceLen ||
		len(e.Wrapped) < minWrapped || len(e.Wrapped) > maxWrapped || len(e.Rotation) > maxRotation {
		return false
	}
	if kind == "recovery" {
		return e.KDF == nil
	}
	k := e.KDF
	return k != nil && k.Alg == "argon2id" && len(k.Salt) >= minSalt && len(k.Salt) <= maxSalt &&
		k.T > 0 && k.M > 0 && k.P > 0
}

// maxEpoch matches vault.MaxEpoch: an epoch must fit in the 32 bits the AAD
// gives it.
const maxEpoch = 1<<31 - 1

func (k Keys) valid() bool {
	return k.Epoch >= 1 && k.Epoch <= maxEpoch && k.Version >= 1 &&
		k.Passphrase.valid("passphrase", k.Epoch) && k.Recovery.valid("recovery", k.Epoch)
}

func (r Record) valid() bool {
	return ValidID(r.ID) && r.Version >= 1 && r.Epoch >= 1 && r.Epoch <= maxEpoch && r.Seq >= 0 && len(r.Nonce) == NonceLen &&
		len(r.Ciphertext) >= MinRecordBytes && len(r.Ciphertext) <= MaxRecordBytes
}

func (p PullPage) valid(limit int) bool {
	if len(p.Records) > limit || p.Epoch < 1 || len(p.Cursor) > maxCursor || !cursorShape.MatchString(p.Cursor) {
		return false
	}
	for _, r := range p.Records {
		if !r.valid() {
			return false
		}
	}
	return true
}

// checkItem refuses a record before it is sent, so a bug never reaches the
// server as a malformed push.
func checkItem(it PushItem, epoch int) error {
	if !ValidID(it.ID) || it.BaseVersion < 0 || it.Epoch != epoch || len(it.Nonce) != NonceLen ||
		len(it.Ciphertext) < MinRecordBytes || len(it.Ciphertext) > MaxRecordBytes {
		return fmt.Errorf("sync push: invalid record %q", it.ID)
	}
	return nil
}

// The hosts the API gives pictures from: Cloudinary for uploaded ones,
// GitHub and Google for an account made with them.
const (
	avatarCDNHost    = "res.cloudinary.com"
	avatarGitHubHost = "avatars.githubusercontent.com"
	avatarGoogleTail = ".googleusercontent.com"
	avatarUploadHost = "api.cloudinary.com"
	maxAvatarURL     = 2048
	maxTicketFields  = 32
	maxTicketField   = 1024
)

// AvatarURLAllowed reports whether u is a picture address the app may
// download: https, no credentials, on one of the API's picture hosts.
func AvatarURLAllowed(u string) bool {
	if u == "" || len(u) > maxAvatarURL {
		return false
	}
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || p.User != nil || p.Port() != "" {
		return false
	}
	h := p.Hostname()
	return h == avatarCDNHost || h == avatarGitHubHost ||
		(strings.HasSuffix(h, avatarGoogleTail) && len(h) > len(avatarGoogleTail))
}

func (t AvatarTicket) valid() bool {
	p, err := url.Parse(t.URL)
	if err != nil || p.Scheme != "https" || p.User != nil || p.Port() != "" || p.Hostname() != avatarUploadHost ||
		len(t.URL) > maxAvatarURL || len(t.Fields) == 0 || len(t.Fields) > maxTicketFields {
		return false
	}
	for k, v := range t.Fields {
		if k == "" || k == "file" || len(k) > maxTicketField || len(v) > maxTicketField {
			return false
		}
	}
	return true
}
