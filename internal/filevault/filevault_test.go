package filevault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"davish/internal/store"
)

const pw = "correct horse"

func made(t *testing.T) (*Vault, string) {
	t.Helper()
	dir := t.TempDir()
	v := New(dir)
	if err := v.Create(pw); err != nil {
		t.Fatal(err)
	}
	return v, dir
}

func want(t *testing.T, v *Vault, user, secret string) {
	t.Helper()
	if got, err := v.Get("davish", user); err != nil || got != secret {
		t.Errorf("Get(%s) = %q, %v", user, got, err)
	}
}

func TestSecretsSurviveARestart(t *testing.T) {
	v, dir := made(t)
	if err := errors.Join(v.Set("davish", "a", "hunter2-secret"), v.Set("davish", "b", "x"), v.Delete("davish", "b")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, FileName)
	b, err := os.ReadFile(p) //nolint:gosec // a test folder
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"hunter2", pw, "davish\":"} {
		if bytes.Contains(b, []byte(s)) {
			t.Errorf("the file holds %q in the clear", s)
		}
	}
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode())
	}
	v = New(dir)
	if _, err := v.Get("davish", "a"); !errors.Is(err, ErrShut) {
		t.Errorf("before the password: %v", err)
	}
	if err := v.Open("wrong horse"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	if err := v.Open(pw); err != nil {
		t.Fatal(err)
	}
	want(t, v, "a", "hunter2-secret")
	if _, err := v.Get("davish", "b"); !errors.Is(err, store.ErrNoSecret) {
		t.Errorf("deleted: %v", err)
	}
	// An open vault still checks the password of the next one who asks.
	if err := v.Open("wrong horse"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("open, wrong password: %v", err)
	}
}

func TestCreateRefuses(t *testing.T) {
	v, dir := made(t)
	for _, w := range []*Vault{v, New(dir)} {
		if err := w.Create("another one"); !errors.Is(err, ErrExists) {
			t.Errorf("second Create: %v", err)
		}
	}
	if err := New(t.TempDir()).Create("1234567"); !errors.Is(err, ErrShortPassword) {
		t.Errorf("short: %v", err)
	}
}

func TestChange(t *testing.T) {
	v, dir := made(t)
	if err := v.Set("davish", "a", "s"); err != nil {
		t.Fatal(err)
	}
	if err := v.Change("wrong horse", "next password"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong old: %v", err)
	}
	if err := v.Change(pw, "short"); !errors.Is(err, ErrShortPassword) {
		t.Errorf("short new: %v", err)
	}
	if err := v.Change(pw, "next password"); err != nil {
		t.Fatal(err)
	}
	v = New(dir)
	if err := v.Open(pw); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("old password after the change: %v", err)
	}
	if err := v.Open("next password"); err != nil {
		t.Fatal(err)
	}
	want(t, v, "a", "s")
}

func TestDamagedFile(t *testing.T) {
	_, dir := made(t)
	p := filepath.Join(dir, FileName)
	good, err := os.ReadFile(p) //nolint:gosec // a test folder
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*file){
		"data":    func(f *file) { f.Data[len(f.Data)-1] ^= 1 },
		"no data": func(f *file) { f.Data = nil },
		"version": func(f *file) { f.Version = 9 },
		"salt":    func(f *file) { f.Salt = nil },
	} {
		var f file
		if err := json.Unmarshal(good, &f); err != nil {
			t.Fatal(err)
		}
		edit(&f)
		b, _ := json.Marshal(f)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		v := New(dir)
		if err := v.Open(pw); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
		if err := v.Create(pw); !errors.Is(err, ErrExists) {
			t.Errorf("%s: a damaged vault was replaced: %v", name, err)
		}
	}
}

// What did not reach the disk must not look saved.
func TestFailedWriteChangesNothing(t *testing.T) {
	v, dir := made(t)
	if err := v.Set("davish", "a", "old"); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	v.dir = blocked
	if v.Set("davish", "a", "new") == nil || v.Delete("davish", "a") == nil || v.Change(pw, "next password") == nil {
		t.Fatal("a write into a file's folder succeeded")
	}
	want(t, v, "a", "old")
	if err := v.Open(pw); err != nil {
		t.Errorf("the password changed: %v", err)
	}
}

func TestForgetMovesOnlyTheVault(t *testing.T) {
	v, dir := made(t)
	if err := v.Set("davish", "a", "s"); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"servers.json", "known_hosts", "vault.json.forgotten-old"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	to, err := Forget(dir, now)
	if err != nil || filepath.Base(to) != "vault.json.forgotten-20270102-030405" {
		t.Fatalf("%s, %v", to, err)
	}
	for _, n := range []string{"servers.json", "known_hosts", "vault.json.forgotten-old"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err != nil || string(b) != n { //nolint:gosec // a test folder
			t.Errorf("%s: %q, %v", n, b, err)
		}
	}
	if _, err := Forget(dir, now); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("nothing to forget: %v", err)
	}
	if err := New(dir).Create("new password"); err != nil {
		t.Fatal(err)
	}
	if _, err := Forget(dir, now); err == nil {
		t.Error("wrote over an older forgotten vault")
	}
	// Put back, it opens with the old password.
	if err := os.Rename(to, filepath.Join(dir, FileName)); err != nil {
		t.Fatal(err)
	}
	v = New(dir)
	if err := v.Open(pw); err != nil {
		t.Fatal(err)
	}
	want(t, v, "a", "s")
}
