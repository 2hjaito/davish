package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"davish/internal/apperr"
	"davish/internal/lock"
	"davish/internal/store"
)

type memKeyring map[string]string

func (k memKeyring) Set(s, u, v string) error { k[s+"/"+u] = v; return nil }
func (k memKeyring) Get(s, u string) (string, error) {
	if v, ok := k[s+"/"+u]; ok {
		return v, nil
	}
	return "", store.ErrNoSecret
}
func (k memKeyring) Delete(s, u string) error { delete(k, s+"/"+u); return nil }

type wiringEmit struct{}

func (wiringEmit) Emit(string, any) {}

// launch builds the lock and the secrets the way New does, over one keyring
// and one config dir, as a fresh launch of the app would.
func launch(kr memKeyring, dir string) (*lock.Service, *store.Store, *store.Secrets) {
	secrets := store.NewSecrets(kr)
	st := store.New(dir, secrets)
	lk := lock.New(kr, lock.NewBiometric(), wiringEmit{}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		func() error { return nil },
		lockOptions(st, secrets, lock.Options{MarkerPath: filepath.Join(dir, "lock.on")}))
	return lk, st, secrets
}

// This proves the lock-to-secrets wiring, not an SSH connect.
// Connect reads the saved password through Secrets. With the lock on it must
// be sealed: unreadable (APP_LOCKED) after a relaunch until the lock password
// opens it, then the original password.
func TestSavedPasswordIsSealedAcrossRelaunch(t *testing.T) {
	kr, dir := memKeyring{}, t.TempDir()
	lk, st, secrets := launch(kr, dir)
	srv, err := st.Save(context.Background(), store.Server{
		Name: "s", Host: "h", Port: 22, User: "u", Auth: store.AuthPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := secrets.Set(srv.ID, store.SecretPassword, "hunter2"); err != nil {
		t.Fatal(err)
	}
	if err := lk.SetPassword("", "correct horse battery"); err != nil {
		t.Fatal(err)
	}

	lk, _, secrets = launch(kr, dir) // relaunch
	if _, err := secrets.Get(srv.ID, store.SecretPassword); !isLocked(err) {
		t.Fatalf("locked relaunch: got %v, want APP_LOCKED", err)
	}
	if err := lk.Unlock("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	got, err := secrets.Get(srv.ID, store.SecretPassword)
	if err != nil || got != "hunter2" {
		t.Fatalf("after unlock: got %q, %v; want the saved password", got, err)
	}
}

func isLocked(err error) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == apperr.AppLocked
}

// A saved credential's password is sealed by the lock like a server's
// (ADR 0045): turning the lock on seals the one already saved.
func TestCredentialSecretIsSealedAcrossRelaunch(t *testing.T) {
	kr, dir := memKeyring{}, t.TempDir()
	lk, st, _ := launch(kr, dir)
	c, err := st.SaveCredential(context.Background(), store.Credential{Name: "c", User: "u", Auth: store.AuthPassword}, "hunter3")
	if err != nil {
		t.Fatal(err)
	}
	if err := lk.SetPassword("", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	lk, _, secrets := launch(kr, dir)
	id := store.CredentialSecretID(c.ID)
	if _, err := secrets.Get(id, store.SecretPassword); !isLocked(err) {
		t.Fatalf("locked relaunch: got %v, want APP_LOCKED", err)
	}
	if err := lk.Unlock("correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if got, err := secrets.Get(id, store.SecretPassword); err != nil || got != "hunter3" {
		t.Fatalf("after unlock: got %q, %v", got, err)
	}
}
