package vault

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestSecretKeyCodeRoundTrip(t *testing.T) {
	for range 200 {
		k := mustSecret(t)
		s := FormatSecretKey(k)
		if !strings.HasPrefix(s, "DK1-") || len(strings.ReplaceAll(s, "-", "")) != 3+26+1 {
			t.Fatalf("format = %q", s)
		}
		for _, typed := range []string{s, strings.ToLower(s), strings.TrimPrefix(s, "DK1-"), strings.ReplaceAll(s, "-", " ")} {
			got, err := ParseSecretKey(typed)
			if err != nil || !bytes.Equal(got, k) {
				t.Fatalf("parse %q = %x, %v", typed, got, err)
			}
		}
	}
}

// One key in 32768 has a body that itself starts with DK1. Typed without the
// prefix, it must not lose those characters.
func TestSecretKeyBodyLikeThePrefix(t *testing.T) {
	k := []byte{0x6c, 0xc2, 0x10, 0x84, 0x21, 0x08, 0x42, 0x10, 0x84, 0x21, 0x08, 0x42, 0x10, 0x84, 0x21, 0x08}
	s := FormatSecretKey(k)
	body := strings.TrimPrefix(s, "DK1-")
	if !strings.HasPrefix(body, "DK1") {
		t.Fatalf("the key's body does not start with DK1: %q", s)
	}
	for _, typed := range []string{s, body, strings.ToLower(body), strings.ReplaceAll(body, "-", " ")} {
		got, err := ParseSecretKey(typed)
		if err != nil || !bytes.Equal(got, k) {
			t.Errorf("parse %q = %x, %v", typed, got, err)
		}
	}
}

func TestRecoveryKeyCodeRoundTrip(t *testing.T) {
	for range 200 {
		k, _ := NewRecoveryKey()
		s := FormatRecoveryKey(k)
		groups := strings.Split(s, "-")
		if len(groups) != 14 {
			t.Fatalf("format = %q", s)
		}
		got, err := ParseRecoveryKey(strings.ToLower(s))
		if err != nil || !bytes.Equal(got, k) {
			t.Fatalf("parse = %v", err)
		}
	}
}

// The characters Crockford's base32 leaves out read as the ones they look like.
func TestLookAlikesAreForgiven(t *testing.T) {
	k := []byte{0x00, 0x42, 0x10, 0x84, 0x21, 0x08, 0x42, 0x10, 0x84, 0x21, 0x08, 0x42, 0x10, 0x84, 0x21, 0x08}
	s := FormatSecretKey(k)
	typed := strings.NewReplacer("0", "O", "1", "l").Replace(strings.TrimPrefix(s, "DK1-"))
	if got, err := ParseSecretKey(typed); err != nil || !bytes.Equal(got, k) {
		t.Fatalf("parse %q = %v", typed, err)
	}
}

// A single wrong character is caught by the check almost always for the
// Secret Key (5 bits) and always in practice for the recovery key (20 bits),
// and never turns into another valid key silently more often than that.
func TestTyposAreCaught(t *testing.T) {
	sk := mustSecret(t)
	rk, _ := NewRecoveryKey()
	for name, tc := range map[string]struct {
		s     string
		parse func(string) ([]byte, error)
		min   float64
	}{
		"secret":   {strings.TrimPrefix(FormatSecretKey(sk), "DK1-"), ParseSecretKey, 0.9},
		"recovery": {FormatRecoveryKey(rk), ParseRecoveryKey, 0.999},
	} {
		caught, total := 0, 0
		for i := 0; i < len(tc.s); i++ {
			if tc.s[i] == '-' {
				continue
			}
			for j := 0; j < len(crockford); j++ {
				if crockford[j] == tc.s[i] {
					continue
				}
				typo := tc.s[:i] + string(crockford[j]) + tc.s[i+1:]
				total++
				if _, err := tc.parse(typo); errors.Is(err, ErrKeyCode) {
					caught++
				}
			}
		}
		if rate := float64(caught) / float64(total); rate < tc.min {
			t.Errorf("%s: caught %d of %d typos (%.3f)", name, caught, total, rate)
		}
	}
}

func TestMalformedCodes(t *testing.T) {
	sk := FormatSecretKey(mustSecret(t))
	for _, bad := range []string{"", "DK1-", sk[:len(sk)-1], sk + "X", strings.Replace(sk, "-", "U", 1), "DK1-!!!!!-AAAAA-AAAAA-AAAAA-AAAAAA-A"} {
		if _, err := ParseSecretKey(bad); !errors.Is(err, ErrKeyCode) {
			t.Errorf("ParseSecretKey(%q) = %v", bad, err)
		}
	}
	if FormatSecretKey([]byte{1, 2}) != "" || FormatRecoveryKey([]byte{1}) != "" {
		t.Error("a key of the wrong size must not format")
	}
}

// Padding bits must be zero, so each key has exactly one spelling.
func TestOneSpellingPerKey(t *testing.T) {
	k := make([]byte, SecretKeyLen)
	s := strings.ReplaceAll(strings.TrimPrefix(FormatSecretKey(k), "DK1-"), "-", "")
	// The last data character carries 3 bits of key and 2 of padding.
	body := []byte(s[:26])
	body[25] = crockford[1] // sets a padding bit
	if _, err := ParseSecretKey(string(body) + s[26:]); !errors.Is(err, ErrKeyCode) {
		t.Fatalf("non-zero padding accepted: %v", err)
	}
}
