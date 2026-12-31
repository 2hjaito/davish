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
	// upPrefix starts a code shown by the device that receives (ADR 0058):
	// the one that scans it sends. An older Davish does not read it, so it
	// cannot take it for the other direction.
	upPrefix = "davish-keyr1:"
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
	// Up is a code shown by the device that receives the key: the one that
	// scans it sends (ADR 0058). Its digits and key are derived apart.
	Up bool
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

// NewAwait starts a transfer to this device (ADR 0058): the device named
// name shows the code, the one that scans it sends.
func NewAwait(name string, rnd io.Reader) (*Offer, error) {
	o, err := NewOffer(name, rnd)
	if err != nil {
		return nil, err
	}
	o.ticket.Up = true
	return o, nil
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
	prefix := qrPrefix
	if t.Up {
		prefix = upPrefix
	}
	return prefix + b64(body) + "." + b64([]byte(t.Name))
}

// ParseTicket reads a QR code's text.
func ParseTicket(s string) (Ticket, error) {
	s = strings.TrimSpace(s)
	rest, ok := strings.CutPrefix(s, qrPrefix)
	up := false
	if !ok {
		rest, up = strings.CutPrefix(s, upPrefix)
		if !up {
			return Ticket{}, ErrBadCode
		}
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
	return Ticket{Slot: b[:idLen], Secret: b[idLen : 2*idLen], Pub: b[2*idLen:], Name: string(n), Up: up}, nil
}

// Receiver is the phone's side of one transfer.
type Receiver struct {
	ticket Ticket
	priv   []byte
	pub    []byte
	shared []byte
	// For an Up ticket the scanning device sends: the digits the person
	// types here, as Offer's.
	tries     int
	confirmed bool
	spent     bool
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
func (r *Receiver) Digits() string { return digits(r.ticket.Up, r.shared, r.ticket.Pub, r.pub) }

// Open reads the sealed key file.
func (r *Receiver) Open(sealed []byte) ([]byte, error) {
	if r.ticket.Up {
		return nil, ErrBadSeal
	}
	return open(false, r.shared, r.ticket.Pub, r.pub, sealed)
}

// Confirm checks the digits typed on the device that scanned an Up code:
// the ones the receiving device shows. After Attempts wrong ones it is
// spent. The sender always types: the key goes only to the device in the
// person's hand.
func (r *Receiver) Confirm(typed string) error {
	if !r.ticket.Up || r.spent {
		return ErrTooManyTries
	}
	if checkDigits(typed, digits(true, r.shared, r.ticket.Pub, r.pub)) {
		r.confirmed = true
		return nil
	}
	r.tries++
	if r.tries >= Attempts {
		r.spent = true
		return ErrTooManyTries
	}
	return ErrWrongDigits
}

// Tries is how many wrong codes were typed.
func (r *Receiver) Tries() int { return r.tries }

// Seal encrypts the key file for the device that showed the Up code.
func (r *Receiver) Seal(keyFile []byte, rnd io.Reader) ([]byte, error) {
	if !r.ticket.Up || !r.confirmed || r.spent {
		return nil, ErrNotConfirmed
	}
	return seal(true, r.shared, r.ticket.Pub, r.pub, keyFile, rnd)
}

// Spend ends the sender's side: nothing more can be sealed.
func (r *Receiver) Spend() { r.spent = true }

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
	if o.ticket.Up {
		return ErrNotConfirmed
	}
	if checkDigits(typed, digits(false, o.shared, o.ticket.Pub, o.peer)) {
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
	if o.ticket.Up || !o.confirmed || o.spent {
		return nil, ErrNotConfirmed
	}
	return seal(false, o.shared, o.ticket.Pub, o.peer, keyFile, rnd)
}

// Digits is the code the receiving device shows for an Up ticket, once a
// claim was taken: the person types it on the device that sends.
func (o *Offer) Digits() string {
	if !o.ticket.Up || o.shared == nil {
		return ""
	}
	return digits(true, o.shared, o.ticket.Pub, o.peer)
}

// Open reads the key file the claiming device sealed to an Up ticket.
func (o *Offer) Open(sealed []byte) ([]byte, error) {
	if !o.ticket.Up || o.shared == nil || o.spent {
		return nil, ErrBadSeal
	}
	return open(true, o.shared, o.ticket.Pub, o.peer, sealed)
}

func seal(up bool, shared, offerPub, claimPub, keyFile []byte, rnd io.Reader) ([]byte, error) {
	if len(keyFile) == 0 || len(keyFile) > MaxKey {
		return nil, fmt.Errorf("keyx: a key file of %d bytes", len(keyFile))
	}
	if rnd == nil {
		rnd = rand.Reader
	}
	aead, ad, err := cipherFor(up, shared, offerPub, claimPub)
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

func checkDigits(typed, want string) bool {
	got := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, typed)
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// Spend ends the offer: nothing more can be confirmed or sealed. Call it
// once the key is sent, or when the transfer is cancelled.
func (o *Offer) Spend() { o.spent = true }

func open(up bool, shared, offerPub, claimPub, sealed []byte) ([]byte, error) {
	aead, ad, err := cipherFor(up, shared, offerPub, claimPub)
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

// info names a derivation, apart for each direction (ADR 0058).
func info(up bool, what string) string {
	if up {
		return "davish/keyx/up/" + what
	}
	return "davish/keyx/" + what
}

func cipherFor(up bool, shared, offerPub, claimPub []byte) (interface {
	NonceSize() int
	Overhead() int
	Seal(dst, nonce, plaintext, ad []byte) []byte
	Open(dst, nonce, ciphertext, ad []byte) ([]byte, error)
}, []byte, error) {
	ad := append(append([]byte{}, offerPub...), claimPub...)
	k := derive(shared, ad, info(up, "key"), chacha20poly1305.KeySize)
	aead, err := chacha20poly1305.NewX(k)
	return aead, ad, err
}

func digits(up bool, shared, offerPub, claimPub []byte) string {
	b := derive(shared, append(append([]byte{}, offerPub...), claimPub...), info(up, "sas"), 8)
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
