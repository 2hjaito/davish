package access

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/ssh"

	"davish/internal/store"
)

const (
	keyService = "davish"
	// keyCA is the keychain entry of this device's CA private key: the
	// Ed25519 seed, base64. It is never synced (ADR 0051): each device has
	// its own CA, so a lost one is removed from the servers on its own
	// (threat A9).
	keyCA = "access:ca"
)

// ErrNoCA means this device has no CA key yet.
var ErrNoCA = errors.New("access: no CA key on this device")

// CA is this device's certificate authority.
type CA struct {
	signer ssh.Signer
}

// PublicKey is the line for the servers' ca.pub.
func (c *CA) PublicKey() ssh.PublicKey { return c.signer.PublicKey() }

// Signer signs certificates. Callers ask for the person's authentication
// before each use (threat A8).
func (c *CA) Signer() ssh.Signer { return c.signer }

// LoadCA reads this device's CA from the keychain; ErrNoCA when there is none.
func LoadCA(kr store.Keyring) (*CA, error) {
	raw, err := kr.Get(keyService, keyCA)
	if errors.Is(err, store.ErrNoSecret) {
		return nil, ErrNoCA
	}
	if err != nil {
		return nil, fmt.Errorf("access: read CA key: %w", err)
	}
	seed, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(seed) != ed25519.SeedSize {
		// Never quote the stored value.
		return nil, errors.New("access: the stored CA key is damaged")
	}
	return newCA(ed25519.NewKeyFromSeed(seed))
}

// CreateCA makes this device's CA and stores it. It refuses to replace an
// existing one: servers trust that key, and a new one would leave them
// trusting a key nobody holds.
func CreateCA(kr store.Keyring, rnd io.Reader) (*CA, error) {
	if _, err := kr.Get(keyService, keyCA); err == nil {
		return nil, errors.New("access: this device already has a CA key")
	} else if !errors.Is(err, store.ErrNoSecret) {
		return nil, fmt.Errorf("access: read CA key: %w", err)
	}
	_, priv, err := ed25519.GenerateKey(rnd)
	if err != nil {
		return nil, fmt.Errorf("access: make CA key: %w", err)
	}
	if err := kr.Set(keyService, keyCA, base64.StdEncoding.EncodeToString(priv.Seed())); err != nil {
		return nil, fmt.Errorf("access: store CA key: %w", err)
	}
	return newCA(priv)
}

func newCA(priv ed25519.PrivateKey) (*CA, error) {
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, fmt.Errorf("access: CA signer: %w", err)
	}
	return &CA{signer: s}, nil
}
