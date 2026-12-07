package keybindings

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"davish/internal/apperr"
)

func writeFile(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func isInvalid(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == apperr.InvalidInput
}

func TestLoadMissing(t *testing.T) {
	f, err := New(t.TempDir()).Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Exists || f.Text != "" || f.Error != nil {
		t.Fatalf("got %+v", f)
	}
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	text := "[\n  {\"key\": \"cmd+n\", \"command\": \"terminal.newTab\"}\n]\n"
	if err := s.Save(text); err != nil {
		t.Fatal(err)
	}
	f, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Text != text || !f.Exists || f.Error != nil {
		t.Fatalf("got %+v", f)
	}
	st, err := os.Stat(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no permission bits: it reports every file as 0666.
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
}

func TestLoadSyntaxError(t *testing.T) {
	dir := t.TempDir()
	text := "[\n  {\"key\": \"cmd+n\",\n  }\n]"
	writeFile(t, dir, text)
	f, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Error == nil || f.Error.Line != 3 || f.Error.Column != 3 || f.Error.Message == "" {
		t.Fatalf("got %+v", f.Error)
	}
	if f.Text != text || !f.Exists {
		t.Fatalf("got %+v", f)
	}
}

func TestLoadUnexpectedEnd(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "[\n  {")
	f, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Error == nil || f.Error.Line != 2 || f.Error.Column != 4 {
		t.Fatalf("got %+v", f.Error)
	}
}

func TestLoadNotArray(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, `{"key":"x"}`)
	f, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Error == nil || f.Error.Line != 1 || f.Error.Column != 1 || !strings.Contains(f.Error.Message, "list") {
		t.Fatalf("got %+v", f.Error)
	}
}

func TestLoadNull(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "null")
	f, err := New(dir).Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.Error == nil || f.Error.Line != 1 || f.Error.Column != 1 || !strings.Contains(f.Error.Message, "list") {
		t.Fatalf("got %+v", f.Error)
	}
}

func TestSaveTooLarge(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	// Valid JSON, so only the size cap can reject it.
	text := "[" + strings.Repeat(" ", MaxBytes) + "]"
	if err := s.Save(text); !isInvalid(err) {
		t.Fatalf("Save(%d bytes): %v", len(text), err)
	}
	if _, err := os.Stat(filepath.Join(dir, file)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file should be absent: %v", err)
	}
}

func TestSaveRejects(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	for _, text := range []string{"{}", "not json", "null", " null\n"} {
		if err := s.Save(text); !isInvalid(err) {
			t.Fatalf("Save(%.10q): %v", text, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, file)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file should be absent: %v", err)
	}
}

func TestLoadTooLarge(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, strings.Repeat(" ", MaxBytes+1))
	if _, err := New(dir).Load(); !isInvalid(err) {
		t.Fatalf("got %v", err)
	}
}

func TestEnsure(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	p, err := s.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(p) {
		t.Fatalf("not absolute: %s", p)
	}
	if b, _ := os.ReadFile(p); string(b) != "[]\n" { //nolint:gosec // test temp dir
		t.Fatalf("got %q", b)
	}
	writeFile(t, dir, "[ ]\n// mine")
	if _, err := s.Ensure(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "[ ]\n// mine" { //nolint:gosec // test temp dir
		t.Fatalf("changed: %q", b)
	}
}
