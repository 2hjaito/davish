package appimport

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMemo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "export.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found := Sessions{Path: path, Sessions: []Session{{ID: "a", Name: "web", Address: "web1", Port: 22}}}
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	m := &Memo{Now: func() time.Time { return now }}

	write(`{"version":1}`)
	m.Put(path, found)
	got, ok := m.Get(path)
	if !ok || len(got.Sessions) != 1 || got.Sessions[0].ID != "a" {
		t.Fatalf("same file: %v %+v", ok, got)
	}
	if _, ok := m.Get(filepath.Join(dir, "other.json")); ok {
		t.Error("other path kept")
	}

	write(`{"version":1,"connections":[]}`)
	if _, ok := m.Get(path); ok {
		t.Error("rewritten file kept")
	}

	m.Put(path, found)
	now = now.Add(9 * time.Minute)
	if _, ok := m.Get(path); !ok {
		t.Error("lost within 10 minutes")
	}
	now = now.Add(2 * time.Minute)
	if _, ok := m.Get(path); ok {
		t.Error("kept after 11 minutes")
	}

	m.Put(path, found)
	m.Clear()
	if _, ok := m.Get(path); ok {
		t.Error("kept after Clear")
	}

	m.Put(path, found)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Get(path); ok {
		t.Error("kept after the file is gone")
	}
}

func TestMemoZero(t *testing.T) {
	var m Memo
	if _, ok := m.Get(""); ok {
		t.Error("empty memo hit")
	}
	missing := filepath.Join(t.TempDir(), "missing.json")
	m.Put(missing, Sessions{})
	if _, ok := m.Get(missing); ok {
		t.Error("missing file kept")
	}
}
