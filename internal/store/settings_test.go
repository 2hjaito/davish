package store

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/apperr"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewSettings(dir, quietLog())
	all, err := s.All()
	if err != nil || len(all) != 0 {
		t.Fatalf("empty All = %v, %v", all, err)
	}
	if err := s.Set("windows", `{"files":{"x":1}}`); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("files", `{"order":"name"}`); err != nil {
		t.Fatal(err)
	}

	// A fresh instance reads what the first one wrote.
	all, err = NewSettings(dir, quietLog()).All()
	if err != nil {
		t.Fatal(err)
	}
	if all["windows"] != `{"files":{"x":1}}` || all["files"] != `{"order":"name"}` {
		t.Errorf("All = %s", all)
	}
	data, _ := os.ReadFile(filepath.Join(dir, settingsFile)) //nolint:gosec // test temp dir
	if !strings.Contains(string(data), `"version": 1`) {
		t.Errorf("file = %s", data)
	}
}

func TestSettingsRejectsBadInput(t *testing.T) {
	s := NewSettings(t.TempDir(), quietLog())
	tests := []struct {
		key   string
		value string
	}{
		{"", `1`},
		{"../x", `1`},
		{"ok", `{not json`},
		{"ok", `"` + strings.Repeat("a", maxSettingValue) + `"`},
	}
	for _, tt := range tests {
		var ae *apperr.Error
		if err := s.Set(tt.key, tt.value); !errors.As(err, &ae) || ae.Code != apperr.InvalidInput {
			t.Errorf("Set(%q, %.20q) = %v", tt.key, tt.value, err)
		}
	}
}

func TestSettingsSetsBrokenFileAside(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, settingsFile)
	if err := os.WriteFile(p, []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewSettings(dir, quietLog())
	all, err := s.All()
	if err != nil || len(all) != 0 {
		t.Fatalf("All = %v, %v", all, err)
	}
	matches, _ := filepath.Glob(p + ".broken-*")
	if len(matches) != 1 {
		t.Errorf("broken file not kept aside: %v", matches)
	}
	if err := s.Set("k", `true`); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsKeys(t *testing.T) {
	s := NewSettings(t.TempDir(), quietLog())
	for _, k := range []string{"dock:pinned", "logs:srv-1", "update:skip"} {
		if err := s.Set(k, `1`); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
	for _, k := range []string{"", "a/b", "a b", strings.Repeat("x", 65)} {
		if err := s.Set(k, `1`); err == nil {
			t.Errorf("%q accepted", k)
		}
	}
}

func TestSettingsUpdateAndReplace(t *testing.T) {
	dir := t.TempDir()
	s := NewSettings(dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := s.Set("a", `1`); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("b", `2`); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(map[string]string{"c": `{ "x" : 3 }`, "b": `20`}, []string{"a", "missing"}); err != nil {
		t.Fatal(err)
	}
	// A fresh reader sees the same file.
	all, err := NewSettings(dir, slog.New(slog.NewTextHandler(io.Discard, nil))).All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all["b"] != `20` || all["c"] != `{"x":3}` {
		t.Errorf("after update: %v", all)
	}
	// One bad value refuses the whole change.
	if err := s.Update(map[string]string{"d": `1`, "bad key!": `1`}, nil); err == nil {
		t.Error("a bad key was accepted")
	}
	if err := s.Update(map[string]string{"d": `{nope`}, nil); err == nil {
		t.Error("a bad value was accepted")
	}
	if all, _ := s.All(); len(all) != 2 {
		t.Errorf("a refused update wrote: %v", all)
	}
	if err := s.Replace(map[string]string{"z": `true`}); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.All(); len(all) != 1 || all["z"] != `true` {
		t.Errorf("after replace: %v", all)
	}
}
