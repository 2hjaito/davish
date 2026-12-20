package vault

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
)

// The Secret Key and the recovery key are shown once and typed back later
// (sync spec 5.1). They are written in Crockford's base32, which has no I,
// L, O or U, and read back forgiving the look-alikes (O for 0, I and L for
// 1), case, spaces and dashes. A check computed from the key catches most
// typing mistakes before any key derivation runs.

const (
	// SecretKeyLen is the size of the Secret Key: 128 random bits.
	SecretKeyLen = 16
	// RecoveryKeyLen is the size of the recovery key: 256 random bits.
	RecoveryKeyLen = 32

	secretPrefix  = "DK1"
	secretChars   = 26 // 128 bits in 5-bit characters
	secretCheck   = 1
	recoveryChars = 52 // 256 bits
	recoveryCheck = 4
	recoveryGroup = 4
	crockford     = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	checkLabelSK  = "davish/secret-key/check/v1"
	checkLabelRK  = "davish/recovery-key/check/v1"
)

// secretGroups splits the Secret Key's 26 characters for reading aloud.
var secretGroups = []int{5, 5, 5, 5, 6}

// ErrKeyCode means a typed Secret Key or recovery key is malformed or fails
// its check: a typing mistake, most likely. It reveals nothing about any
// account, so it may be told apart from a wrong key.
var ErrKeyCode = errors.New("vault: the key was not typed correctly")

// NewSecretKey makes a Secret Key.
func NewSecretKey() ([]byte, error) { return random(SecretKeyLen) }

// NewRecoveryKey makes a recovery key.
func NewRecoveryKey() ([]byte, error) { return random(RecoveryKeyLen) }

func random(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("vault: random key: %w", err)
	}
	return b, nil
}

// FormatSecretKey writes a Secret Key as DK1-XXXXX-XXXXX-XXXXX-XXXXX-XXXXXX-C:
// the 26 characters of the key in groups of 5, 5, 5, 5 and 6, then the check.
func FormatSecretKey(k []byte) string {
	if len(k) != SecretKeyLen {
		return ""
	}
	body := encode(k)
	parts := []string{secretPrefix}
	at := 0
	for _, n := range secretGroups {
		parts = append(parts, body[at:at+n])
		at += n
	}
	parts = append(parts, check(checkLabelSK, k, secretCheck))
	return strings.Join(parts, "-")
}

// ParseSecretKey reads a typed Secret Key, with or without its DK1 prefix.
func ParseSecretKey(s string) ([]byte, error) {
	c := normalize(s)
	// A key's own characters can start with DK1 too, so the prefix is only
	// taken off when it is there on top of a whole key.
	if len(c) > secretChars+secretCheck {
		c = strings.TrimPrefix(c, secretPrefix)
	}
	return decodeChecked(c, secretChars, secretCheck, SecretKeyLen, checkLabelSK)
}

// FormatRecoveryKey writes a recovery key as 13 groups of four characters and
// a group of four check characters.
func FormatRecoveryKey(k []byte) string {
	if len(k) != RecoveryKeyLen {
		return ""
	}
	body := encode(k) + check(checkLabelRK, k, recoveryCheck)
	var parts []string
	for i := 0; i < len(body); i += recoveryGroup {
		parts = append(parts, body[i:i+recoveryGroup])
	}
	return strings.Join(parts, "-")
}

// ParseRecoveryKey reads a typed recovery key.
func ParseRecoveryKey(s string) ([]byte, error) {
	return decodeChecked(normalize(s), recoveryChars, recoveryCheck, RecoveryKeyLen, checkLabelRK)
}

// normalize upper-cases, drops spaces and dashes, and maps the look-alikes
// Crockford's base32 leaves out to the characters they stand for.
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case ' ', '-', '\t', '\n', '\r':
		case 'O':
			b.WriteByte('0')
		case 'I', 'L':
			b.WriteByte('1')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func decodeChecked(c string, chars, checks, size int, label string) ([]byte, error) {
	if len(c) != chars+checks {
		return nil, ErrKeyCode
	}
	k, ok := decode(c[:chars], size)
	if !ok || c[chars:] != check(label, k, checks) {
		return nil, ErrKeyCode
	}
	return k, nil
}

// encode writes b in 5-bit groups, most significant first, padding the last
// group with zero bits.
func encode(b []byte) string {
	var out strings.Builder
	var acc uint32
	bits := 0
	for _, x := range b {
		acc = acc<<8 | uint32(x)
		bits += 8
		for bits >= 5 {
			out.WriteByte(crockford[(acc>>(bits-5))&31])
			bits -= 5
		}
	}
	if bits > 0 {
		out.WriteByte(crockford[(acc<<(5-bits))&31])
	}
	return out.String()
}

// decode reads size bytes from s. The padding bits must be zero, so every
// key has exactly one spelling.
func decode(s string, size int) ([]byte, bool) {
	out := make([]byte, 0, size)
	var acc uint32
	bits := 0
	for i := 0; i < len(s); i++ {
		v := strings.IndexByte(crockford, s[i])
		if v < 0 {
			return nil, false
		}
		acc = acc<<5 | uint32(v) //nolint:gosec // v is 0..31, checked above
		bits += 5
		if bits >= 8 {
			out = append(out, byte(acc>>(bits-8))) //nolint:gosec // keeping the low 8 bits is the point
			bits -= 8
		}
	}
	if len(out) != size || acc&(1<<bits-1) != 0 {
		return nil, false
	}
	return out, true
}

// check is n characters taken from SHA-256(label ‖ key).
func check(label string, k []byte, n int) string {
	sum := sha256.Sum256(append([]byte(label), k...))
	return encode(sum[:])[:n]
}
