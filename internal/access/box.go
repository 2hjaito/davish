package access

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

// Sealing a request or a reply for the account mailbox (threat B6): an
// ephemeral X25519 key against the recipient's box key, HKDF-SHA256, and
// XChaCha20-Poly1305. The text inside is already signed by its sender, so
// the box only hides it from the server; the recipient checks the
// signature as for a QR code. Each identity's box key is derived from its
// seed and published inside the signed invitation or request.

const (
	boxMagic  = "DAB1"
	boxInfo   = "davish/access/box/v1"
	boxKeyLen = 32
)

// boxPrivate derives this identity's X25519 private key.
func (i *Identity) boxPrivate() []byte {
	r := hkdf.New(sha256.New, i.priv.Seed(), nil, []byte(boxInfo))
	k := make([]byte, boxKeyLen)
	_, _ = io.ReadFull(r, k)
	return k
}

// BoxPublic is this identity's box key, base64, for others to seal to.
func (i *Identity) BoxPublic() string {
	pub, _ := curve25519.X25519(i.boxPrivate(), curve25519.Basepoint)
	return base64.StdEncoding.EncodeToString(pub)
}

func boxKey(shared, eph, recipient []byte) ([]byte, error) {
	r := hkdf.New(sha256.New, shared, append(append([]byte{}, eph...), recipient...), []byte(boxInfo+"/key"))
	k := make([]byte, chacha20poly1305.KeySize)
	if _, err := io.ReadFull(r, k); err != nil {
		return nil, err
	}
	return k, nil
}

func decodeBox(pub string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(pub)
	if err != nil || len(b) != boxKeyLen {
		return nil, errors.New("access: not a box key")
	}
	return b, nil
}

// SealBox seals msg to the box key pub.
func SealBox(pub string, msg []byte, rnd io.Reader) ([]byte, error) {
	recipient, err := decodeBox(pub)
	if err != nil {
		return nil, err
	}
	eph := make([]byte, boxKeyLen)
	if _, err := io.ReadFull(rnd, eph); err != nil {
		return nil, err
	}
	ephPub, err := curve25519.X25519(eph, curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	shared, err := curve25519.X25519(eph, recipient)
	if err != nil {
		return nil, err
	}
	key, err := boxKey(shared, ephPub, recipient)
	if err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rnd, nonce); err != nil {
		return nil, err
	}
	out := append([]byte(boxMagic), ephPub...)
	out = append(out, nonce...)
	return aead.Seal(out, nonce, msg, append(append([]byte{}, ephPub...), recipient...)), nil
}

// OpenBox opens a box sealed to this identity.
func (i *Identity) OpenBox(box []byte) ([]byte, error) {
	head := len(boxMagic) + boxKeyLen + chacha20poly1305.NonceSizeX
	if len(box) < head+chacha20poly1305.Overhead || !bytes.HasPrefix(box, []byte(boxMagic)) {
		return nil, errors.New("access: not a sealed message")
	}
	ephPub := box[len(boxMagic) : len(boxMagic)+boxKeyLen]
	nonce := box[len(boxMagic)+boxKeyLen : head]
	priv := i.boxPrivate()
	mine, err := curve25519.X25519(priv, curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	shared, err := curve25519.X25519(priv, ephPub)
	if err != nil {
		return nil, err
	}
	key, err := boxKey(shared, ephPub, mine)
	if err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	msg, err := aead.Open(nil, nonce, box[head:], append(append([]byte{}, ephPub...), mine...))
	if err != nil {
		return nil, errors.New("access: the sealed message does not open")
	}
	return msg, nil
}
