// Package access signs short-lived OpenSSH user certificates for Davish
// Access (ADR 0051, docs/access-spec.md): the owner's device holds a CA key
// in its keychain and signs a certificate valid for one access user on one
// server, for at most MaxDuration. The server's sshd enforces it.
//
// Every limit of section 4 of the spec is enforced here, whatever a request
// asks for: the duration cap, one principal of an access user, the member key
// types, and permit-pty as the only extension.
package access

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	// DefaultDuration is how long a certificate lives when the request
	// names no duration.
	DefaultDuration = time.Hour
	// MaxDuration caps every certificate, whatever was asked (threat A1).
	MaxDuration = 8 * time.Hour
	// MinDuration is the shortest certificate worth signing.
	MinDuration = 5 * time.Minute
	// Backdate makes a certificate valid slightly before it was signed, for
	// a server clock a little behind (threat A10).
	Backdate = 5 * time.Minute

	// UserPrefix starts the name of every access user; sshd's
	// "Match User davish-*" block applies to exactly these.
	UserPrefix = "davish-"
	// minRSABits is the smallest RSA member key accepted (threat A5).
	minRSABits = 3072
)

// userName is an access user: the prefix, then a lower-case letter and 1 to
// 20 lower-case letters, digits or dashes (threat C6).
var userName = regexp.MustCompile(`^davish-[a-z][a-z0-9-]{1,20}$`)

// serverID is Davish's id of a server: 16 lower-case hex characters
// (internal/store).
var serverID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// memberID is an identity key's fingerprint as ssh.FingerprintSHA256
// writes it: unpadded base64 of a SHA-256.
var memberID = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// requestID is 128 random bits as 32 lower-case hex characters.
var requestID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Errors a request can fail with. None of them quotes key material.
var (
	ErrUser      = errors.New("access: not an access user name")
	ErrServer    = errors.New("access: not a server id")
	ErrRequestID = errors.New("access: not a request id")
	ErrMember    = errors.New("access: not a member identity")
	ErrKeyType   = errors.New("access: member key type not accepted")
	ErrDuration  = errors.New("access: duration out of range")
)

// ValidUser reports whether name is an access user name.
func ValidUser(name string) bool { return userName.MatchString(name) }

// Principal is the only principal a certificate for user on server carries,
// and the only line of that user's principals file on that server: binding
// the server id stops a certificate for one server from opening another
// that trusts the same CA (threat A3).
func Principal(user, server string) (string, error) {
	if !ValidUser(user) {
		return "", ErrUser
	}
	if !serverID.MatchString(server) {
		return "", ErrServer
	}
	return user + "@" + server, nil
}

// Request is what an approved request asks to be signed.
type Request struct {
	// ID is the request's random id (threat B3), in the certificate's KeyId.
	ID string
	// Member is the fingerprint of the member's identity key
	// (ssh.FingerprintSHA256 form), in the KeyId (threat A7, E4).
	Member string
	// User is the access user on the server.
	User string
	// Server is Davish's id of the server.
	Server string
	// Key is the member's SSH public key, the one the certificate certifies.
	Key ssh.PublicKey
	// Duration asked for; zero means DefaultDuration, more than MaxDuration
	// is cut to it.
	Duration time.Duration
}

// Policy is what a certificate will be, checked before signing; the
// approval screen shows it, so what the owner approves is what is signed.
type Policy struct {
	Principal   string
	KeyID       string
	ValidAfter  time.Time
	ValidBefore time.Time
}

// Check validates r and works out the certificate it would get at now.
func Check(r Request, now time.Time) (Policy, error) {
	if !requestID.MatchString(r.ID) {
		return Policy{}, ErrRequestID
	}
	if !memberID.MatchString(r.Member) {
		return Policy{}, ErrMember
	}
	principal, err := Principal(r.User, r.Server)
	if err != nil {
		return Policy{}, err
	}
	if err := checkKey(r.Key); err != nil {
		return Policy{}, err
	}
	d := r.Duration
	switch {
	case d == 0:
		d = DefaultDuration
	case d < 0:
		return Policy{}, ErrDuration
	case d < MinDuration:
		d = MinDuration
	case d > MaxDuration:
		d = MaxDuration
	}
	return Policy{
		Principal:   principal,
		KeyID:       "davish:" + r.Member + ":" + r.ID,
		ValidAfter:  now.Add(-Backdate).Truncate(time.Second),
		ValidBefore: now.Add(d).Truncate(time.Second),
	}, nil
}

// checkKey accepts Ed25519, ECDSA P-256 and RSA of minRSABits or more; a
// certificate is never itself certified (threat A5).
func checkKey(k ssh.PublicKey) error {
	if k == nil {
		return ErrKeyType
	}
	if _, ok := k.(*ssh.Certificate); ok {
		return ErrKeyType
	}
	switch k.Type() {
	case ssh.KeyAlgoED25519:
		return nil
	case ssh.KeyAlgoECDSA256:
		ck, ok := k.(ssh.CryptoPublicKey)
		if !ok {
			return ErrKeyType
		}
		if ec, ok := ck.CryptoPublicKey().(*ecdsa.PublicKey); ok && ec.Curve == elliptic.P256() {
			return nil
		}
	case ssh.KeyAlgoRSA:
		ck, ok := k.(ssh.CryptoPublicKey)
		if !ok {
			return ErrKeyType
		}
		if rk, ok := ck.CryptoPublicKey().(*rsa.PublicKey); ok && rk.N.BitLen() >= minRSABits {
			return nil
		}
	}
	return ErrKeyType
}

// Sign makes the certificate for r with the CA signer, at now, with a random
// 64-bit serial read from rnd. Only permit-pty is granted and no critical
// option is set: whatever else a request asks for is ignored (threat A4).
func Sign(ca ssh.Signer, r Request, now time.Time, rnd io.Reader) (*ssh.Certificate, error) {
	p, err := Check(r, now)
	if err != nil {
		return nil, err
	}
	serial, err := randomSerial(rnd)
	if err != nil {
		return nil, err
	}
	cert := &ssh.Certificate{
		Key:             r.Key,
		Serial:          serial,
		CertType:        ssh.UserCert,
		KeyId:           p.KeyID,
		ValidPrincipals: []string{p.Principal},
		ValidAfter:      uint64(p.ValidAfter.Unix()),  //nolint:gosec // a time after 1970
		ValidBefore:     uint64(p.ValidBefore.Unix()), //nolint:gosec // a time after 1970
		Permissions: ssh.Permissions{
			Extensions: map[string]string{"permit-pty": ""},
		},
	}
	signer := ca
	if as, ok := ca.(ssh.AlgorithmSigner); ok && ca.PublicKey().Type() == ssh.KeyAlgoRSA {
		// An RSA CA signs with SHA-512, never SHA-1.
		if s, err := ssh.NewSignerWithAlgorithms(as, []string{ssh.KeyAlgoRSASHA512}); err == nil {
			signer = s
		}
	}
	if err := cert.SignCert(rnd, signer); err != nil {
		return nil, fmt.Errorf("access: sign: %w", err)
	}
	return cert, nil
}

// randomSerial is 64 random bits, never zero (threat A11; RevocationSpec
// leaves zero out).
func randomSerial(rnd io.Reader) (uint64, error) {
	for range 4 {
		var b [8]byte
		if _, err := io.ReadFull(rnd, b[:]); err != nil {
			return 0, fmt.Errorf("access: serial: %w", err)
		}
		if n := binary.BigEndian.Uint64(b[:]); n != 0 {
			return n, nil
		}
	}
	return 0, errors.New("access: serial: the random source gives only zeros")
}
