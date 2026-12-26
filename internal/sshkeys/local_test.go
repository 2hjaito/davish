package sshkeys

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
)

func TestGenerateLocal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh")
	plain, err := GenerateLocal(dir, "davish_tsc", "dang@laptop", "")
	if err != nil {
		t.Fatal(err)
	}
	locked, err := GenerateLocal(dir, "davish_locked", "", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if plain.Encrypted || !locked.Encrypted || plain.Type != "ssh-ed25519" || plain.Comment != "dang@laptop" {
		t.Errorf("plain = %+v\nlocked = %+v", plain, locked)
	}

	// Windows reports 0666/0777 whatever was asked: it has no Unix modes.
	for p, want := range map[string]os.FileMode{dir: 0o700, plain.Path: 0o600, plain.Path + ".pub": 0o644} {
		fi, err := os.Stat(p)
		if err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != want) {
			t.Errorf("%s mode = %v, want %v", p, fi.Mode().Perm(), want)
		}
	}

	data, _ := os.ReadFile(locked.Path)
	signer, err := ssh.ParsePrivateKeyWithPassphrase(data, []byte("correct horse"))
	if err != nil || ssh.FingerprintSHA256(signer.PublicKey()) != locked.Fingerprint {
		t.Errorf("encrypted key does not open with its passphrase: %v", err)
	}

	if _, err := GenerateLocal(dir, "davish_tsc", "", ""); !isCode(err, apperr.FSExists) {
		t.Errorf("overwrote an existing key: %v", err)
	}
	if _, err := GenerateLocal(dir, "../evil", "", ""); !isCode(err, apperr.InvalidInput) {
		t.Errorf("bad name accepted: %v", err)
	}

	keys, err := LocalKeys(dir)
	if err != nil || len(keys) != 2 || keys[0].Name != "davish_locked" || keys[1].Public != plain.Public {
		t.Errorf("LocalKeys = %+v, %v", keys, err)
	}
	if keys, err := LocalKeys(filepath.Join(dir, "missing")); err != nil || len(keys) != 0 {
		t.Errorf("missing dir = %+v, %v", keys, err)
	}
}

func isCode(err error, code apperr.Code) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == code
}

func TestImportLocal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".ssh")
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	plainBlock, _ := ssh.MarshalPrivateKey(priv, "phone")
	plain := pem.EncodeToMemory(plainBlock)
	lockedBlock, _ := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("correct horse"))
	locked := pem.EncodeToMemory(lockedBlock)
	signer, _ := ssh.NewSignerFromKey(priv)
	want := ssh.FingerprintSHA256(signer.PublicKey())

	k, err := ImportLocal(dir, "id_phone", plain)
	if err != nil || k.Fingerprint != want || k.Encrypted || k.Type != "ssh-ed25519" {
		t.Fatalf("plain import = %+v, %v", k, err)
	}
	k, err = ImportLocal(dir, "id_locked", locked)
	if err != nil || k.Fingerprint != want || !k.Encrypted {
		t.Fatalf("encrypted import = %+v, %v", k, err)
	}
	// Byte for byte, so the passphrase still guards it.
	if data, _ := os.ReadFile(k.Path); string(data) != string(locked) {
		t.Error("the imported file differs from the one given")
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(k.Path); fi.Mode().Perm() != 0o600 {
			t.Errorf("private key mode = %v", fi.Mode().Perm())
		}
	}

	// Never over a file already there: it stays as it was.
	if _, err := ImportLocal(dir, "id_phone", locked); !isCode(err, apperr.FSExists) {
		t.Errorf("import over an existing key: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "id_phone")); string(data) != string(plain) { //nolint:gosec // a file in the test's temp dir
		t.Error("an existing key was overwritten")
	}

	for name, c := range map[string]struct {
		name string
		data []byte
		code apperr.Code
	}{
		"ppk":         {"id_ppk", []byte("PuTTY-User-Key-File-3: ssh-ed25519\n"), apperr.ConnKeyPPK},
		"not a key":   {"id_text", []byte("hello"), apperr.ConnKeyUnreadable},
		"public only": {"id_pub", []byte(k.Public), apperr.ConnKeyUnreadable},
		"too large":   {"id_big", make([]byte, MaxImport+1), apperr.ConnKeyUnreadable},
		"bad name":    {"../id", plain, apperr.InvalidInput},
		"ssh's file":  {"authorized_keys", plain, apperr.InvalidInput},
		"a .pub name": {"id.pub", plain, apperr.InvalidInput},
	} {
		if _, err := ImportLocal(dir, c.name, c.data); !isCode(err, c.code) {
			t.Errorf("%s: err = %v, want %s", name, err, c.code)
		}
		if _, err := os.Stat(filepath.Join(dir, c.name+".pub")); err == nil && c.code != apperr.InvalidInput {
			t.Errorf("%s: left a .pub behind", name)
		}
	}
}
