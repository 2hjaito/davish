package store

import (
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
)

func TestSecretsRoundTrip(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)

	if has, err := s.Has("srv1", SecretPassword); err != nil || has {
		t.Fatalf("Has before Set = %v, %v; want false, nil", has, err)
	}
	if err := s.Set("srv1", SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get("srv1", SecretPassword); err != nil || got != "pw" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if _, ok := kr.m["davish|srv1:password"]; !ok {
		t.Errorf("keychain keys = %v; want davish|srv1:password", kr.m)
	}
	if _, err := s.Get("srv1", SecretPassphrase); !errors.Is(err, ErrNoSecret) {
		t.Errorf("Get passphrase err = %v; want ErrNoSecret", err)
	}
}

func TestSecretsRejectBadInput(t *testing.T) {
	s := NewSecrets(newFakeKeyring())
	for name, err := range map[string]error{
		"unknown kind": s.Set("srv1", "token", "x"),
		"empty value":  s.Set("srv1", SecretPassword, ""),
	} {
		if codeOf(err) != apperr.InvalidInput {
			t.Errorf("%s: err = %v; want INVALID_INPUT", name, err)
		}
	}
}

func TestKeychainErrorsHideSecret(t *testing.T) {
	kr := newFakeKeyring()
	kr.err = errors.New("dbus: no secret service")
	s := NewSecrets(kr)

	err := s.Set("srv1", SecretPassword, "hunter2-very-secret")
	if codeOf(err) != apperr.KeychainUnavailable {
		t.Fatalf("err = %v; want KEYCHAIN_UNAVAILABLE", err)
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Error("error message contains the secret")
	}
	if _, err := s.Has("srv1", SecretPassword); codeOf(err) != apperr.KeychainUnavailable {
		t.Errorf("Has err = %v; want KEYCHAIN_UNAVAILABLE", err)
	}
}

// Removing a server, or the app lock's reset, also removes its MongoDB login.
func TestDeleteAllRemovesDatabaseLogin(t *testing.T) {
	s := NewSecrets(newFakeKeyring())
	if err := s.Set("srv", SecretMongo, "mongodb://u:p@127.0.0.1/admin"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("other", SecretMongo); err != nil {
		t.Fatalf("missing secret: %v", err)
	}
	if err := s.DeleteAll("srv"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("srv", SecretMongo); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("after DeleteAll: %v", err)
	}
}

// A Linux desktop without a Secret Service (i3, sway, a headless box) has no
// keychain to read. The server list still loads: nothing counts as saved,
// and the error comes back for the log.
func TestSavedWithoutKeychain(t *testing.T) {
	kr := newFakeKeyring()
	s := NewSecrets(kr)
	if err := s.Set("srv1", SecretPassphrase, "pp"); err != nil {
		t.Fatal(err)
	}
	if pw, pp, err := s.Saved("srv1"); err != nil || pw || !pp {
		t.Fatalf("Saved = %v, %v, %v; want false, true, nil", pw, pp, err)
	}

	kr.err = errors.New("The name org.freedesktop.secrets was not provided by any .service files")
	pw, pp, err := s.Saved("srv1")
	if pw || pp {
		t.Errorf("Saved without a keychain = %v, %v; want false, false", pw, pp)
	}
	if codeOf(err) != apperr.KeychainUnavailable {
		t.Errorf("err = %v; want KEYCHAIN_UNAVAILABLE", err)
	}
}
