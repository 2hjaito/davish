package access

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// What passes between the owner's and the member's devices (spec 5): an
// invitation from the owner, a request from the member, and the certificate
// back. Each is a short text, shown as a QR code or pasted, signed by the
// sender's identity key. None of them holds a secret: a stolen one opens
// nothing without the private key that stayed on its device.

const (
	prefix = "DAVISH-ACCESS1:"
	// keyIdentity is this installation's identity key in the keychain.
	keyIdentity = "access:identity"
	// RequestTTL is how long a request may wait for approval (threat B3).
	RequestTTL = 10 * time.Minute
	// InviteTTL is how long an invitation may be used.
	InviteTTL = 7 * 24 * time.Hour
	// maxMessage bounds a pasted or scanned text, and maxList a shared list
	// (which travels only through the mailbox).
	maxMessage = 8 << 10
	maxList    = 60 << 10
	maxReason  = 200
	maxName    = 64
)

// Identity is this installation's Ed25519 identity key: it signs what this
// device sends and is how the other side recognises it.
type Identity struct {
	priv ed25519.PrivateKey
}

// LoadIdentity reads this device's identity key, making it the first time.
func LoadIdentity(kr store.Keyring, rnd io.Reader) (*Identity, error) {
	raw, err := kr.Get(keyService, keyIdentity)
	if err == nil {
		seed, derr := base64.StdEncoding.DecodeString(raw)
		if derr != nil || len(seed) != ed25519.SeedSize {
			return nil, errors.New("access: the stored identity key is damaged")
		}
		return &Identity{priv: ed25519.NewKeyFromSeed(seed)}, nil
	}
	if !errors.Is(err, store.ErrNoSecret) {
		return nil, fmt.Errorf("access: read identity key: %w", err)
	}
	_, priv, err := ed25519.GenerateKey(rnd)
	if err != nil {
		return nil, err
	}
	if err := kr.Set(keyService, keyIdentity, base64.StdEncoding.EncodeToString(priv.Seed())); err != nil {
		return nil, fmt.Errorf("access: store identity key: %w", err)
	}
	return &Identity{priv: priv}, nil
}

// Public is the identity's public key as an authorized_keys line.
func (i *Identity) Public() string {
	k, _ := ssh.NewPublicKey(i.priv.Public())
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

// Fingerprint is the identity's SHA256 fingerprint.
func (i *Identity) Fingerprint() string {
	k, _ := ssh.NewPublicKey(i.priv.Public())
	return ssh.FingerprintSHA256(k)
}

// SafetyNumber is 12 digits both devices show, made from both identities in
// a fixed order, to compare by eye when they first meet (threat B2).
func SafetyNumber(a, b string) string {
	x, y := []byte(a), []byte(b)
	if bytes.Compare(x, y) > 0 {
		x, y = y, x
	}
	h := sha256.Sum256(append(append(append([]byte("davish/safety/v1\x00"), x...), 0), y...))
	n := binary.BigEndian.Uint64(h[:8]) % 1_000_000_000_000
	s := fmt.Sprintf("%012d", n)
	return s[0:4] + " " + s[4:8] + " " + s[8:12]
}

// Invite is what the owner gives a member once an access user exists: where
// the server is, how to recognise it, and whom to ask.
type Invite struct {
	// Server is the owner's id of the server, for the principal.
	Server string `json:"server"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	User   string `json:"user"`
	// HostKey is the server's host key line, so the member's device does
	// not have to trust the first key it sees.
	HostKey string `json:"hostKey"`
	// CAs are the owner's CA lines; a certificate must come from one.
	CAs []string `json:"cas"`
	// Owner is the owner's identity line, and OwnerName how to call them.
	Owner     string `json:"owner"`
	OwnerName string `json:"ownerName"`
	Expires   int64  `json:"expires"`
	// Account and Box, when the owner is signed in to davish.app, let the
	// member send requests through the account mailbox: the owner's
	// account id and the box key to seal them to.
	Account string `json:"account,omitempty"`
	Box     string `json:"box,omitempty"`
}

// Ask is a member's request for a certificate.
type Ask struct {
	ID      string `json:"id"`
	Server  string `json:"server"`
	User    string `json:"user"`
	Key     string `json:"key"`
	Seconds int64  `json:"seconds"`
	Reason  string `json:"reason"`
	Member  string `json:"member"`
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
	// Account and Box let the owner send the reply through the mailbox.
	Account  string `json:"account,omitempty"`
	Box      string `json:"box,omitempty"`
	Identity string `json:"-"`
}

// Reply carries the certificate back.
type Reply struct {
	Request string `json:"request"`
	Cert    string `json:"cert"`
}

// seal signs payload as kind with id: PREFIX kind . body . signature.
func seal(id *Identity, kind string, v any) (string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(id.priv, signed(kind, body))
	enc := base64.RawURLEncoding
	return prefix + kind + "." + enc.EncodeToString(body) + "." + enc.EncodeToString(sig), nil
}

func signed(kind string, body []byte) []byte {
	return append([]byte("davish/access/v1/"+kind+"\x00"), body...)
}

// open splits a sealed text of kind into its body and signature; verify
// checks the signature against the identity the caller trusts.
func open(text, kind string) (body, sig []byte, err error) {
	text = strings.TrimSpace(text)
	limit := maxMessage
	if kind == "list" {
		limit = maxList
	}
	if len(text) > limit || !strings.HasPrefix(text, prefix+kind+".") {
		return nil, nil, apperr.New(apperr.InvalidInput, "this is not a Davish Access "+kind)
	}
	parts := strings.Split(strings.TrimPrefix(text, prefix+kind+"."), ".")
	if len(parts) != 2 {
		return nil, nil, apperr.New(apperr.InvalidInput, "this "+kind+" is damaged")
	}
	enc := base64.RawURLEncoding
	body, err1 := enc.DecodeString(parts[0])
	sig, err2 := enc.DecodeString(parts[1])
	if err1 != nil || err2 != nil || len(sig) != ed25519.SignatureSize {
		return nil, nil, apperr.New(apperr.InvalidInput, "this "+kind+" is damaged")
	}
	return body, sig, nil
}

func verify(identityLine, kind string, body, sig []byte) error {
	pub, err := identityKey(identityLine)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, signed(kind, body), sig) {
		return apperr.New(apperr.InvalidInput, "the signature does not match")
	}
	return nil
}

func identityKey(line string) (ed25519.PublicKey, error) {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil || k.Type() != ssh.KeyAlgoED25519 {
		return nil, apperr.New(apperr.InvalidInput, "not an identity key")
	}
	ck, ok := k.(ssh.CryptoPublicKey)
	if !ok {
		return nil, apperr.New(apperr.InvalidInput, "not an identity key")
	}
	pub, ok := ck.CryptoPublicKey().(ed25519.PublicKey)
	if !ok {
		return nil, apperr.New(apperr.InvalidInput, "not an identity key")
	}
	return pub, nil
}

func identityFingerprint(line string) string {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(k)
}

// mailboxFields accepts an empty pair or an account id with a box key.
func mailboxFields(account, box string) bool {
	if account == "" && box == "" {
		return true
	}
	if !uuidText.MatchString(account) {
		return false
	}
	_, err := decodeBox(box)
	return err == nil
}

var uuidText = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func cleanText(s string, limit int) bool {
	return len(s) <= limit && !strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// MakeInvite seals an invitation for an access user that exists on server.
func MakeInvite(id *Identity, inv Invite, now time.Time) (string, error) {
	inv.Owner = id.Public()
	inv.Expires = now.Add(InviteTTL).Unix()
	if err := inv.check(); err != nil {
		return "", err
	}
	return seal(id, "invite", inv)
}

func (inv Invite) check() error {
	if _, err := Principal(inv.User, inv.Server); err != nil {
		return err
	}
	if !store.ValidHost(inv.Host) || inv.Port < 1 || inv.Port > 65535 || !cleanText(inv.Name, maxName) || !cleanText(inv.OwnerName, maxName) {
		return apperr.New(apperr.InvalidInput, "the invitation's server details are not valid")
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(inv.HostKey)); err != nil {
		return apperr.New(apperr.InvalidInput, "the invitation has no valid host key")
	}
	if !mailboxFields(inv.Account, inv.Box) {
		return apperr.New(apperr.InvalidInput, "the invitation's account details are not valid")
	}
	if len(inv.CAs) == 0 || len(inv.CAs) > 8 {
		return apperr.New(apperr.InvalidInput, "the invitation names no CA")
	}
	for _, c := range inv.CAs {
		if k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c)); err != nil || k.Type() != ssh.KeyAlgoED25519 {
			return apperr.New(apperr.InvalidInput, "the invitation has an invalid CA")
		}
	}
	return nil
}

// OpenInvite checks an invitation's signature (by the owner key it carries)
// and its expiry. The member's device shows the owner's safety number with
// it, to compare in person.
func OpenInvite(text string, now time.Time) (Invite, error) {
	body, sig, err := open(text, "invite")
	if err != nil {
		return Invite{}, err
	}
	var inv Invite
	if err := json.Unmarshal(body, &inv); err != nil {
		return Invite{}, apperr.New(apperr.InvalidInput, "this invitation is damaged")
	}
	if err := verify(inv.Owner, "invite", body, sig); err != nil {
		return Invite{}, err
	}
	if err := inv.check(); err != nil {
		return Invite{}, err
	}
	if now.Unix() > inv.Expires {
		return Invite{}, apperr.New(apperr.InvalidInput, "this invitation has expired")
	}
	return inv, nil
}

// MakeRequest seals a request for inv's account with this device's key.
func MakeRequest(id *Identity, inv Invite, key ssh.PublicKey, d time.Duration, reason, name, account string, now time.Time, rnd io.Reader) (string, Ask, error) {
	var b [16]byte
	if _, err := io.ReadFull(rnd, b[:]); err != nil {
		return "", Ask{}, err
	}
	r := Ask{
		ID: hex.EncodeToString(b[:]), Server: inv.Server, User: inv.User,
		Key:     strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))),
		Seconds: int64(d / time.Second), Reason: strings.TrimSpace(reason), Member: id.Public(),
		Name: strings.TrimSpace(name), Expires: now.Add(RequestTTL).Unix(),
	}
	if account != "" {
		r.Account, r.Box = account, id.BoxPublic()
	}
	if !cleanText(r.Reason, maxReason) || !cleanText(r.Name, maxName) {
		return "", Ask{}, apperr.New(apperr.InvalidInput, "the reason or the name is too long")
	}
	text, err := seal(id, "request", r)
	return text, r, err
}

// OpenRequest checks a request's signature (by the member identity it
// carries) and expiry. Whether that identity is a known member is the
// Book's call.
func OpenRequest(text string, now time.Time) (Ask, error) {
	body, sig, err := open(text, "request")
	if err != nil {
		return Ask{}, err
	}
	var r Ask
	if err := json.Unmarshal(body, &r); err != nil {
		return Ask{}, apperr.New(apperr.InvalidInput, "this request is damaged")
	}
	if err := verify(r.Member, "request", body, sig); err != nil {
		return Ask{}, err
	}
	if now.Unix() > r.Expires || r.Expires > now.Add(RequestTTL+time.Minute).Unix() {
		return Ask{}, apperr.New(apperr.InvalidInput, "this request has expired; ask for a new one")
	}
	if !cleanText(r.Reason, maxReason) || !cleanText(r.Name, maxName) || !mailboxFields(r.Account, r.Box) {
		return Ask{}, apperr.New(apperr.InvalidInput, "this request is damaged")
	}
	r.Identity = identityFingerprint(r.Member)
	return r, nil
}

// SignRequest turns an approved request into a certificate. It is Sign with
// the request's fields; the caller has checked the member and the request
// id with the Book and asked for the owner's authentication.
func SignRequest(ca *CA, r Ask, now time.Time, rnd io.Reader) (*ssh.Certificate, error) {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(r.Key))
	if err != nil {
		return nil, ErrKeyType
	}
	return Sign(ca.Signer(), Request{ID: r.ID, Member: r.Identity, User: r.User, Server: r.Server, Key: key, Duration: time.Duration(r.Seconds) * time.Second}, now, rnd)
}

// MakeReply seals the certificate for the member.
func MakeReply(id *Identity, r Ask, cert *ssh.Certificate) (string, error) {
	return seal(id, "reply", Reply{Request: r.ID, Cert: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(cert)))})
}

// OpenReply checks a reply against the invitation it answers: signed by
// that owner, and a certificate from one of that owner's CAs.
func OpenReply(text string, inv Invite) (Reply, error) {
	body, sig, err := open(text, "reply")
	if err != nil {
		return Reply{}, err
	}
	if err := verify(inv.Owner, "reply", body, sig); err != nil {
		return Reply{}, err
	}
	var rep Reply
	if err := json.Unmarshal(body, &rep); err != nil {
		return Reply{}, apperr.New(apperr.InvalidInput, "this reply is damaged")
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(rep.Cert))
	cert, ok := pub.(*ssh.Certificate)
	if err != nil || !ok {
		return Reply{}, apperr.New(apperr.InvalidInput, "this reply holds no certificate")
	}
	for _, c := range inv.CAs {
		k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c))
		if err == nil && bytes.Equal(k.Marshal(), cert.SignatureKey.Marshal()) {
			return rep, nil
		}
	}
	return Reply{}, apperr.New(apperr.InvalidInput, "this certificate is not from the server's owner")
}
