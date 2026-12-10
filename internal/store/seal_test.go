package store

import (
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// testSecret is long enough that base64 text cannot contain it by chance.
const testSecret = "correct-horse-battery-staple"

func testKey(b byte) []byte {
	k := make([]byte, 32)
	for i := range k {
		k[i] = b
	}
	return k
}

func rawOf(kr *fakeKeyring, id string, kind SecretKind) string {
	return kr.m[keychainService+"|"+account(id, kind)]
}

func TestSealedSecretIsNotPlainInTheKeychain(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	s.UseKey(testKey(1))
	if err := s.Set("s1", SecretPassword, testSecret); err != nil {
		t.Fatal(err)
	}
	raw := rawOf(kr, "s1", SecretPassword)
	if !strings.HasPrefix(raw, sealedPrefix) {
		t.Fatalf("raw value %q lacks the sealed prefix", raw)
	}
	if strings.Contains(raw, testSecret) {
		t.Fatalf("raw value %q contains the secret", raw)
	}
	got, err := s.Get("s1", SecretPassword)
	if err != nil || got != testSecret {
		t.Fatalf("Get = %q, %v", got, err)
	}
}

func TestSealedSecretNeedsTheKey(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	s.UseKey(testKey(1))
	if err := s.Set("s1", SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	locked := NewSecrets(kr)
	_, err := locked.Get("s1", SecretPassword)
	if codeOf(err) != apperr.AppLocked {
		t.Fatalf("code = %q, want APP_LOCKED (%v)", codeOf(err), err)
	}
}

func TestSealedSecretIsBoundToItsAccount(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	s.UseKey(testKey(1))
	if err := s.Set("s1", SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	kr.m[keychainService+"|"+account("s2", SecretPassword)] = rawOf(kr, "s1", SecretPassword)
	got, err := s.Get("s2", SecretPassword)
	if codeOf(err) != apperr.KeychainUnavailable || got != "" {
		t.Fatalf("Get = %q, %v; want KEYCHAIN_UNAVAILABLE", got, err)
	}
}

func TestWrongKeyOpensNothing(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	s.UseKey(testKey(1))
	if err := s.Set("s1", SecretPassword, testSecret); err != nil {
		t.Fatal(err)
	}
	other := NewSecrets(kr)
	other.UseKey(testKey(2))
	got, err := other.Get("s1", SecretPassword)
	if codeOf(err) != apperr.KeychainUnavailable || got != "" {
		t.Fatalf("Get = %q, %v; want KEYCHAIN_UNAVAILABLE", got, err)
	}
	if strings.Contains(err.Error(), testSecret) {
		t.Fatalf("error leaks the secret: %v", err)
	}
}

func seedAll(t *testing.T, s *Secrets) map[string]string {
	t.Helper()
	want := map[string]string{}
	for _, id := range []string{"a", "b"} {
		for _, kind := range secretKinds {
			v := "v-" + id + "-" + string(kind)
			if err := s.Set(id, kind, v); err != nil {
				t.Fatal(err)
			}
			want[account(id, kind)] = v
		}
	}
	return want
}

func TestResealPlainToSealedAndBack(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	want := seedAll(t, s)
	ids := []string{"a", "b"}

	if err := s.Reseal(ids, testKey(1)); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		for _, kind := range secretKinds {
			if !strings.HasPrefix(rawOf(kr, id, kind), sealedPrefix) {
				t.Fatalf("%s:%s not sealed", id, kind)
			}
			got, err := s.Get(id, kind)
			if err != nil || got != want[account(id, kind)] {
				t.Fatalf("Get %s:%s = %q, %v", id, kind, got, err)
			}
		}
	}

	if err := s.Reseal(ids, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		for _, kind := range secretKinds {
			if raw := rawOf(kr, id, kind); raw != want[account(id, kind)] {
				t.Fatalf("%s:%s = %q, want plain", id, kind, raw)
			}
		}
	}
}

func TestGetOpensAMixOfPlainAndSealed(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	want := seedAll(t, s)
	k := testKey(1)
	// Only server "a" is resealed; "b" stays plain.
	if err := s.Reseal([]string{"a"}, k); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		for _, kind := range secretKinds {
			got, err := s.Get(id, kind)
			if err != nil || got != want[account(id, kind)] {
				t.Fatalf("Get %s:%s = %q, %v", id, kind, got, err)
			}
		}
	}
}

func TestHasCountsASealedSecret(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	s.UseKey(testKey(1))
	if err := s.Set("s1", SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	s.UseKey(nil)
	ok, err := s.Has("s1", SecretPassword)
	if err != nil || !ok {
		t.Fatalf("Has = %v, %v", ok, err)
	}
	pw, pp, err := s.Saved("s1")
	if err != nil || !pw || pp {
		t.Fatalf("Saved = %v %v %v", pw, pp, err)
	}
}

func TestResealStopsAtTheFirstErrorAndKeepsTheKey(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	k1 := testKey(1)
	s.UseKey(k1)
	if err := s.Set("a", SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	kr.err = errors.New("keychain busy")
	err := s.Reseal([]string{"a"}, testKey(2))
	if codeOf(err) != apperr.KeychainUnavailable {
		t.Fatalf("err = %v", err)
	}
	kr.err = nil
	got, gerr := s.Get("a", SecretPassword)
	if gerr != nil || got != "pw" {
		t.Fatalf("old key no longer in use: %q, %v", got, gerr)
	}
}

// A value sealed under a key that is gone cannot be read by anyone; Reseal
// leaves it as it is and goes on with the rest instead of stopping there.
func TestResealSkipsAnItemSealedUnderAnotherKey(t *testing.T) {
	for _, current := range [][]byte{testKey(1), nil} {
		kr := newFakeKeyring()
		lost := NewSecrets(kr)
		lost.UseKey(testKey(9))
		if err := lost.Set("a", SecretPassword, "lost"); err != nil {
			t.Fatal(err)
		}
		shut := rawOf(kr, "a", SecretPassword)
		s := NewSecrets(kr)
		if err := s.Set("b", SecretPassword, testSecret); err != nil {
			t.Fatal(err)
		}
		s.UseKey(current)
		k := testKey(2)
		if err := s.Reseal([]string{"a", "b"}, k); err != nil {
			t.Fatalf("current key %x: Reseal = %v", current, err)
		}
		if rawOf(kr, "a", SecretPassword) != shut {
			t.Errorf("current key %x: the value under the lost key was rewritten", current)
		}
		if !strings.HasPrefix(rawOf(kr, "b", SecretPassword), sealedPrefix) {
			t.Errorf("current key %x: the plain value after it was not sealed", current)
		}
		if got, err := s.Get("b", SecretPassword); err != nil || got != testSecret {
			t.Errorf("current key %x: Get b = %q, %v", current, got, err)
		}
		if got, err := s.Get("a", SecretPassword); err == nil || got == "lost" {
			t.Errorf("current key %x: Get a = %q, %v; want an error", current, got, err)
		}
	}
}
