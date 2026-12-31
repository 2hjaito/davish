// Package keyx moves one SSH private key from a computer to a phone (ADR
// 0053) without a secret built into Davish: each transfer makes its own
// X25519 keys, the person types on the computer the six digits the phone
// shows, and only then is the key sealed to that phone's key.
//
// The QR code holds no key: a slot id S, a secret T, the computer's
// ephemeral public key and its name. The phone claims the slot with its own
// ephemeral key and an HMAC under T, so a claim proves it read the code.
// Both sides derive the same short code from the shared X25519 secret and
// both public keys: a phone that is not the one in the person's hand shows
// other digits. The relay (davish-api, or the LAN) sees public keys, MACs
// and ciphertext only.
package keyx

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

const (
	qrPrefix = "davish-key1:"
	idLen    = 16
	keyLen   = 32
	// MaxName bounds a device name in the code and in a claim.
	MaxName = 64
	// MaxKey bounds the private key file sent: an RSA-4096 key is about 3.3 KiB.
	MaxKey = 16 << 10
	// Attempts is how many wrong codes the computer takes before it gives up.
	Attempts  = 3
	sealMagic = "DKX1"
)

var (
	// ErrBadCode is a QR code that is not a key transfer.
	ErrBadCode = errors.New("keyx: not a key transfer code")
	// ErrBadClaim is a claim whose MAC does not check under T: whoever sent
	// it never read the code.
	ErrBadClaim = errors.New("keyx: the claim does not match the code")
	// ErrWrongDigits is a typed code that does not match the phone's.
	ErrWrongDigits = errors.New("keyx: the digits do not match")
	// ErrTooManyTries ends the transfer after Attempts wrong codes.
	ErrTooManyTries = errors.New("keyx: too many wrong codes")
	// ErrNotConfirmed is a seal asked for before the digits were typed.
	ErrNotConfirmed = errors.New("keyx: the digits have not been confirmed")
	// ErrSecondClaim is a claim after the first: the code was read twice.
	ErrSecondClaim = errors.New("keyx: a second device claimed the code")
	// ErrBadSeal is ciphertext that does not open with this transfer's key.
	ErrBadSeal = errors.New("keyx: the key does not open")
)

// Ticket is what the QR code carries.
type Ticket struct {
	Slot   []byte // idLen bytes: the relay's slot
	Secret []byte // idLen bytes: T, never sent to the relay
	Pub    []byte // the computer's ephemeral X25519 public key
	Name   string // the computer's name, to show on the phone
}

// Claim is what the phone sends to the slot.
type Claim struct {
	Pub  []byte // the phone's ephemeral X25519 public key
	Name string // the phone's model, to show on the computer
	MAC  []byte // HMAC-SHA256(T, "claim" || Pub || Name)
}

// Offer is the computer's side of one transfer.
type Offer struct {
	ticket    Ticket
	priv      []byte
	shared    []byte
	peer      []byte
	tries     int
	confirmed bool
	spent     bool
}

// NewOffer starts a transfer from the computer named name.
func NewOffer(name string, rnd io.Reader) (*Offer, error) {
	if rnd == nil {
		rnd = rand.Reader
	}
	if err := checkName(name); err != nil {
		return nil, err
	}
	o := &Offer{priv: make([]byte, keyLen)}
	t := Ticket{Slot: make([]byte, idLen), Secret: make([]byte, idLen), Name: name}
	for _, b := range [][]byte{t.Slot, t.Secret, o.priv} {
		if _, err := io.ReadFull(rnd, b); err != nil {
			return nil, err
		}
	}
	pub, err := curve25519.X25519(o.priv, curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	t.Pub = pub
	o.ticket = t
	return o, nil
}

// Ticket is the content of this offer's QR code.
func (o *Offer) Ticket() Ticket { return o.ticket }

// Verifier is what the relay keeps to know the slot's creator: SHA-256 of T.
func (t Ticket) Verifier() []byte {
	v := sha256.Sum256(t.Secret)
	return v[:]
}

// Encode is the QR code's text.
func (t Ticket) Encode() string {
	body := append(append(append([]byte{}, t.Slot...), t.Secret...), t.Pub...)
	return qrPrefix + b64(body) + "." + b64([]byte(t.Name))
}

// ParseTicket reads a QR code's text.
func ParseTicket(s string) (Ticket, error) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), qrPrefix)
	if !ok {
		return Ticket{}, ErrBadCode
	}
	body, name, ok := strings.Cut(rest, ".")
	if !ok {
		return Ticket{}, ErrBadCode
	}
	b, err := unb64(body)
	if err != nil || len(b) != 2*idLen+keyLen {
		return Ticket{}, ErrBadCode
	}
	n, err := unb64(name)
	if err != nil || checkName(string(n)) != nil {
		return Ticket{}, ErrBadCode
	}
	return Ticket{Slot: b[:idLen], Secret: b[idLen : 2*idLen], Pub: b[2*idLen:], Name: string(n)}, nil
}

// Receiver is the phone's side of one transfer.
type Receiver struct {
	ticket Ticket
	priv   []byte
	pub    []byte
	shared []byte
}

// NewReceiver answers a scanned ticket from the phone named name, and
// returns the claim to send.
func NewReceiver(t Ticket, name string, rnd io.Reader) (*Receiver, Claim, error) {
	if rnd == nil {
		rnd = rand.Reader
	}
	if err := checkName(name); err != nil {
		return nil, Claim{}, err
	}
	r := &Receiver{ticket: t, priv: make([]byte, keyLen)}
	if _, err := io.ReadFull(rnd, r.priv); err != nil {
		return nil, Claim{}, err
	}
	pub, err := curve25519.X25519(r.priv, curve25519.Basepoint)
	if err != nil {
		return nil, Claim{}, err
	}
	shared, err := curve25519.X25519(r.priv, t.Pub)
	if err != nil {
		return nil, Claim{}, err
	}
	r.pub, r.shared = pub, shared
	return r, Claim{Pub: pub, Name: name, MAC: claimMAC(t.Secret, pub, name)}, nil
}

// Digits is the code the phone shows for the person to type on the computer.
func (r *Receiver) Digits() string { return digits(r.shared, r.ticket.Pub, r.pub) }

// Open reads the sealed key file.
func (r *Receiver) Open(sealed []byte) ([]byte, error) {
	return open(r.shared, r.ticket.Pub, r.pub, sealed)
}

// Accept takes the phone's claim. A claim whose MAC does not check is
// refused. Only one claim is ever taken: a second one, even a valid one,
// means someone else read the code, and the caller must end the transfer.
func (o *Offer) Accept(c Claim) error {
	if o.spent {
		return ErrTooManyTries
	}
	if o.shared != nil {
		return ErrSecondClaim
	}
	if checkName(c.Name) != nil || len(c.Pub) != keyLen {
		return ErrBadClaim
	}
	if !hmac.Equal(c.MAC, claimMAC(o.ticket.Secret, c.Pub, c.Name)) {
		return ErrBadClaim
	}
	shared, err := curve25519.X25519(o.priv, c.Pub)
	if err != nil {
		return ErrBadClaim
	}
	o.shared, o.peer = shared, append([]byte{}, c.Pub...)
	return nil
}

// Confirm checks the digits the person typed. After Attempts wrong ones the
// offer is spent and nothing can be sealed.
func (o *Offer) Confirm(typed string) error {
	if o.shared == nil {
		return ErrNotConfirmed
	}
	if o.spent {
		return ErrTooManyTries
	}
	want := digits(o.shared, o.ticket.Pub, o.peer)
	got := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, typed)
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 {
		o.confirmed = true
		return nil
	}
	o.tries++
	if o.tries >= Attempts {
		o.spent = true
		return ErrTooManyTries
	}
	return ErrWrongDigits
}

// Seal encrypts the key file for the confirmed phone.
func (o *Offer) Seal(keyFile []byte, rnd io.Reader) ([]byte, error) {
	if !o.confirmed || o.spent {
		return nil, ErrNotConfirmed
	}
	if len(keyFile) == 0 || len(keyFile) > MaxKey {
		return nil, fmt.Errorf("keyx: a key file of %d bytes", len(keyFile))
	}
	if rnd == nil {
		rnd = rand.Reader
	}
	aead, ad, err := cipherFor(o.shared, o.ticket.Pub, o.peer)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rnd, nonce); err != nil {
		return nil, err
	}
	out := append([]byte(sealMagic), nonce...)
	return aead.Seal(out, nonce, keyFile, ad), nil
}

// Spend ends the offer: nothing more can be confirmed or sealed. Call it
// once the key is sent, or when the transfer is cancelled.
func (o *Offer) Spend() { o.spent = true }

func open(shared, offerPub, claimPub, sealed []byte) ([]byte, error) {
	aead, ad, err := cipherFor(shared, offerPub, claimPub)
	if err != nil {
		return nil, err
	}
	head := len(sealMagic) + aead.NonceSize()
	if len(sealed) < head+aead.Overhead() || !bytes.HasPrefix(sealed, []byte(sealMagic)) {
		return nil, ErrBadSeal
	}
	msg, err := aead.Open(nil, sealed[len(sealMagic):head], sealed[head:], ad)
	if err != nil {
		return nil, ErrBadSeal
	}
	return msg, nil
}

func cipherFor(shared, offerPub, claimPub []byte) (interface {
	NonceSize() int
	Overhead() int
	Seal(dst, nonce, plaintext, ad []byte) []byte
	Open(dst, nonce, ciphertext, ad []byte) ([]byte, error)
}, []byte, error) {
	ad := append(append([]byte{}, offerPub...), claimPub...)
	k := derive(shared, ad, "davish/keyx/key", chacha20poly1305.KeySize)
	aead, err := chacha20poly1305.NewX(k)
	return aead, ad, err
}

func digits(shared, offerPub, claimPub []byte) string {
	b := derive(shared, append(append([]byte{}, offerPub...), claimPub...), "davish/keyx/sas", 8)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint64(b)%1_000_000)
}

func derive(secret, salt []byte, info string, n int) []byte {
	r := hkdf.New(sha256.New, secret, salt, []byte(info))
	out := make([]byte, n)
	_, _ = io.ReadFull(r, out)
	return out
}

func claimMAC(secret, pub []byte, name string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("claim"))
	m.Write(pub)
	m.Write([]byte(name))
	return m.Sum(nil)
}

func checkName(name string) error {
	if name == "" || len(name) > MaxName || !utf8.ValidString(name) {
		return errors.New("keyx: a device name must be 1 to 64 bytes of text")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("keyx: a device name has a control character")
		}
	}
	return nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
