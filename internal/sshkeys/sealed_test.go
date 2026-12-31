package sshkeys

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"davish/internal/keyfile"
)

func TestSealLocalThenImport(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	k, err := GenerateLocal(from, "id_phone", "phone", "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := SealLocal(from, "id_phone")
	if err != nil {
		t.Fatal(err)
	}
	if s.Fingerprint != k.Fingerprint || len(s.Code) != keyfile.CodeWords {
		t.Fatalf("sealed %+v for %s", s, k.Fingerprint)
	}
	info, err := keyfile.Peek(s.File)
	if err != nil || info.Fingerprint != k.Fingerprint {
		t.Fatalf("Peek %+v %v", info, err)
	}
	var o keyfile.Opener
	opened, err := o.Open(s.File, strings.Join(s.Code, " "))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ImportOpened(to, opened)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "id_phone" || got.Fingerprint != k.Fingerprint {
		t.Fatalf("imported %+v", got)
	}
	want, _ := os.ReadFile(filepath.Join(from, "id_phone")) //nolint:gosec // a test temp dir
	have, _ := os.ReadFile(filepath.Join(to, "id_phone"))   //nolint:gosec // a test temp dir
	if string(want) != string(have) {
		t.Fatal("the key changed on the way")
	}
	// The same file again: a second name, the first key untouched.
	again, err := ImportOpened(to, opened)
	if err != nil || again.Name != "id_phone-2" {
		t.Fatalf("again: %+v %v", again, err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "id_phone")); string(b) != string(want) { //nolint:gosec // a test temp dir
		t.Fatal("the first import was overwritten")
	}
}

func TestSealLocalKeepsPassphrase(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	k, err := GenerateLocal(from, "id_locked", "", "a passphrase")
	if err != nil {
		t.Fatal(err)
	}
	s, err := SealLocal(from, "id_locked")
	if err != nil || s.Fingerprint != k.Fingerprint {
		t.Fatalf("%+v %v", s, err)
	}
	var o keyfile.Opener
	opened, err := o.Open(s.File, strings.Join(s.Code, " "))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ImportOpened(to, opened)
	if err != nil || !got.Encrypted {
		t.Fatalf("imported %+v %v", got, err)
	}
}

func TestImportOpenedRefusesOtherKey(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	if _, err := GenerateLocal(from, "id_a", "", ""); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(from, "id_a")) //nolint:gosec // a test temp dir
	_, err := ImportOpened(to, keyfile.Opened{Name: "id_a", Key: data, Fingerprint: "SHA256:someoneelse"})
	if !errors.Is(err, ErrFingerprintMismatch) {
		t.Fatalf("got %v", err)
	}
	if entries, _ := os.ReadDir(to); len(entries) != 0 {
		t.Fatalf("wrote %d files", len(entries))
	}
}

func TestSealLocalRefusesLinkOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("not for the file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "id_link")); err != nil {
		t.Fatal(err)
	}
	if _, err := SealLocal(dir, "id_link"); err == nil {
		t.Fatal("sealed a file outside ~/.ssh through a link")
	}
	for _, bad := range []string{"../secret", "known_hosts", "id.pub", ""} {
		if _, err := SealLocal(dir, bad); err == nil {
			t.Fatalf("sealed %q", bad)
		}
	}
}
