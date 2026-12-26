package access

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// The member's side (docs/access-spec.md 5): the key this device makes for
// one server, and the certificate the owner signs for it. Both live in the
// keychain under the server's id; the private key is never written to a file
// and never leaves this device (threat E2).

// SecretReader reads the keychain (conn's SecretSource, store.Secrets).
type SecretReader interface {
	Get(serverID string, kind store.SecretKind) (string, error)
}

// SecretStore is store.Secrets.
type SecretStore interface {
	SecretReader
	Set(serverID string, kind store.SecretKind, value string) error
}

// MemberKey returns this device's key for serverID, making and storing one
// the first time. Only the public half is returned.
func MemberKey(sec SecretStore, serverID string, rnd io.Reader) (ssh.PublicKey, error) {
	s, err := memberSigner(sec, serverID)
	if err == nil {
		return s.PublicKey(), nil
	}
	if !errors.Is(err, store.ErrNoSecret) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rnd)
	if err != nil {
		return nil, fmt.Errorf("access: make key: %w", err)
	}
	if err := sec.Set(serverID, store.SecretAccessKey, base64.StdEncoding.EncodeToString(priv.Seed())); err != nil {
		return nil, fmt.Errorf("access: store key: %w", err)
	}
	s, err = ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}
	return s.PublicKey(), nil
}

func memberSigner(sec SecretReader, serverID string) (ssh.Signer, error) {
	raw, err := sec.Get(serverID, store.SecretAccessKey)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("access: the stored key is damaged")
	}
	return ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed))
}

// Grant is a certificate this device holds, as the app shows it.
type Grant struct {
	User      string    `json:"user"`
	Principal string    `json:"principal"`
	Expires   time.Time `json:"expires"`
	Serial    uint64    `json:"serial,string"`
}

// ParseGrant reads a certificate in authorized_keys form and checks it is a
// user certificate for key, for one access user's principal, still valid at
// now.
func ParseGrant(text string, key ssh.PublicKey, now time.Time) (*ssh.Certificate, Grant, error) {
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(text)))
	if err != nil {
		return nil, Grant{}, apperr.New(apperr.InvalidInput, "this is not a certificate")
	}
	cert, ok := pub.(*ssh.Certificate)
	if !ok || cert.CertType != ssh.UserCert {
		return nil, Grant{}, apperr.New(apperr.InvalidInput, "this is not a user certificate")
	}
	if string(cert.Key.Marshal()) != string(key.Marshal()) {
		return nil, Grant{}, apperr.New(apperr.InvalidInput, "this certificate is for another key")
	}
	if len(cert.ValidPrincipals) != 1 {
		return nil, Grant{}, apperr.New(apperr.InvalidInput, "this certificate does not name one account")
	}
	user, _, ok := strings.Cut(cert.ValidPrincipals[0], "@")
	if !ok || !ValidUser(user) {
		return nil, Grant{}, apperr.New(apperr.InvalidInput, "this certificate is not for a Davish Access account")
	}
	g := Grant{
		User:      user,
		Principal: cert.ValidPrincipals[0],
		Expires:   time.Unix(int64(cert.ValidBefore), 0), //nolint:gosec // a certificate's time
		Serial:    cert.Serial,
	}
	if !now.Before(g.Expires) {
		return nil, Grant{}, apperr.New(apperr.ConnAccessExpired, "this certificate has expired")
	}
	return cert, g, nil
}

// SaveGrant checks text against this device's key for serverID and stores
// it.
func SaveGrant(sec SecretStore, serverID, text string, now time.Time) (Grant, error) {
	s, err := memberSigner(sec, serverID)
	if errors.Is(err, store.ErrNoSecret) {
		return Grant{}, apperr.New(apperr.InvalidInput, "this device made no key for this server")
	}
	if err != nil {
		return Grant{}, err
	}
	_, g, err := ParseGrant(text, s.PublicKey(), now)
	if err != nil {
		return Grant{}, err
	}
	if err := sec.Set(serverID, store.SecretAccessCert, strings.TrimSpace(text)); err != nil {
		return Grant{}, err
	}
	return g, nil
}

// LoadGrant reads the stored certificate for serverID, expired or not.
func LoadGrant(sec SecretReader, serverID string) (Grant, error) {
	s, err := memberSigner(sec, serverID)
	if err != nil {
		return Grant{}, err
	}
	text, err := sec.Get(serverID, store.SecretAccessCert)
	if err != nil {
		return Grant{}, err
	}
	// Parsed as of the zero time, so an expired one is still described.
	_, g, err := ParseGrant(text, s.PublicKey(), time.Time{})
	return g, err
}

// Signer is what conn logs in with: the key with its certificate. An
// expired or missing certificate is ConnAccessExpired, before any network
// traffic.
func Signer(sec SecretReader, serverID string, now time.Time) (ssh.Signer, error) {
	s, err := memberSigner(sec, serverID)
	if errors.Is(err, store.ErrNoSecret) {
		return nil, apperr.New(apperr.ConnAccessExpired, "no access key on this device")
	}
	if err != nil {
		return nil, err
	}
	text, err := sec.Get(serverID, store.SecretAccessCert)
	if errors.Is(err, store.ErrNoSecret) {
		return nil, apperr.New(apperr.ConnAccessExpired, "no certificate received yet")
	}
	if err != nil {
		return nil, err
	}
	cert, _, err := ParseGrant(text, s.PublicKey(), now)
	if err != nil {
		return nil, err
	}
	return ssh.NewCertSigner(cert, s)
}
