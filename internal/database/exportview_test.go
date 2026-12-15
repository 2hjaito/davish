package database

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func exportedService(t *testing.T, name, body string) (*Service, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return &Service{exported: map[string]bool{p: true}}, p
}

func TestPreviewExportReadsAnExportedFile(t *testing.T) {
	s, p := exportedService(t, "users.json", `[{"id":1}]`)
	got, err := s.PreviewExport(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != `[{"id":1}]` || got.Truncated || got.Bytes != 10 {
		t.Fatalf("got %+v", got)
	}
}

func TestPreviewExportRefusesOtherFiles(t *testing.T) {
	s, p := exportedService(t, "users.json", "x")
	other := filepath.Join(filepath.Dir(p), "secret.txt")
	if err := os.WriteFile(other, []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PreviewExport(other); err == nil {
		t.Fatal("read a file no export wrote")
	}
	if err := s.RevealExport(t.Context(), other); err == nil {
		t.Fatal("revealed a file no export wrote")
	}
}

func TestPreviewExportRefusesALinkSwappedIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	s, p := exportedService(t, "users.json", "x")
	target := filepath.Join(t.TempDir(), "id_rsa")
	if err := os.WriteFile(target, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
	got, err := s.PreviewExport(p)
	if err == nil {
		t.Fatalf("followed a link: %q", got.Text)
	}
}

func TestPreviewExportCutsLongFilesOnACharacter(t *testing.T) {
	body := strings.Repeat("a", exportPreviewMax-1) + "é" + "tail"
	s, p := exportedService(t, "big.csv", body)
	got, err := s.PreviewExport(p)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || len(got.Text) != exportPreviewMax-1 || strings.ContainsRune(got.Text, '�') {
		t.Fatalf("truncated=%v len=%d", got.Truncated, len(got.Text))
	}
}
