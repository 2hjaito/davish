package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"davish/internal/apperr"
	"davish/internal/vault"
)

func codeOf(t *testing.T, err error) apperr.Code {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v; want an *apperr.Error", err)
	}
	return ae.Code
}

func TestReadExportErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good, err := vault.SealWith([]byte(`{"format":"davish-export","version":1,"servers":[]}`), []byte("correct horse"), vault.Params{Time: 1, Memory: 64, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	newer, _ := vault.SealWith([]byte(`{"format":"davish-export","version":9}`), []byte("correct horse"), vault.Params{Time: 1, Memory: 64, Threads: 1})
	other, _ := vault.SealWith([]byte(`{"hello":"world"}`), []byte("correct horse"), vault.Params{Time: 1, Memory: 64, Threads: 1})

	if _, err := readExport(write("good.davish", good), "correct horse"); err != nil {
		t.Fatalf("good file: %v", err)
	}
	// A path with spaces, as under "OneDrive - …", must still open.
	spaced := filepath.Join(dir, "OneDrive - Unifarma Dist", "setup.davish")
	if err := os.MkdirAll(filepath.Dir(spaced), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spaced, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readExport(spaced, "correct horse"); err != nil {
		t.Fatalf("path with spaces: %v", err)
	}
	for name, tc := range map[string]struct {
		data []byte
		pass string
		want apperr.Code
	}{
		"wrong passphrase": {good, "battery staple", apperr.ImportPassphraseWrong},
		"not a vault":      {[]byte("hello"), "correct horse", apperr.ImportFormatUnknown},
		"truncated":        {good[:len(good)/2], "correct horse", apperr.ImportFormatUnknown},
		"newer export":     {newer, "correct horse", apperr.ImportFileNewer},
		"other plaintext":  {other, "correct horse", apperr.ImportFormatUnknown},
	} {
		_, err := readExport(write(name+".davish", tc.data), tc.pass)
		if err == nil || codeOf(t, err) != tc.want {
			t.Errorf("%s: err = %v; want %s", name, err, tc.want)
		}
	}
}
