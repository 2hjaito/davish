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
	got, ok := m.Get(path, false)
	if !ok || len(got.Sessions) != 1 || got.Sessions[0].ID != "a" {
		t.Fatalf("same file: %v %+v", ok, got)
	}
	if _, ok := m.Get(filepath.Join(dir, "other.json"), false); ok {
		t.Error("other path kept")
	}

	write(`{"version":1,"connections":[]}`)
	if _, ok := m.Get(path, false); ok {
		t.Error("rewritten file kept")
	}

	m.Put(path, found)
	now = now.Add(9 * time.Minute)
	if _, ok := m.Get(path, false); !ok {
		t.Error("lost within 10 minutes")
	}
	now = now.Add(2 * time.Minute)
	if _, ok := m.Get(path, false); ok {
		t.Error("kept after 11 minutes")
	}

	m.Put(path, found)
	m.Clear()
	if _, ok := m.Get(path, false); ok {
		t.Error("kept after Clear")
	}

	m.Put(path, found)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Get(path, false); ok {
		t.Error("kept after the file is gone")
	}
}

func TestMemoPasswordsFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.json")
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Memo{}
	m.Put(path, Sessions{Path: path, Passwords: true})
	if _, ok := m.Get(path, true); !ok {
		t.Error("a listing with passwords is lost for an import that wants them")
	}
	if _, ok := m.Get(path, false); ok {
		t.Error("a listing with passwords is used for an import without them")
	}
	m.Put(path, Sessions{Path: path})
	if _, ok := m.Get(path, true); ok {
		t.Error("a listing without passwords is used for an import that wants them")
	}
	if _, ok := m.Get(path, false); !ok {
		t.Error("a listing without passwords is lost")
	}
}

func TestMemoZero(t *testing.T) {
	var m Memo
	if _, ok := m.Get("", false); ok {
		t.Error("empty memo hit")
	}
	missing := filepath.Join(t.TempDir(), "missing.json")
	m.Put(missing, Sessions{})
	if _, ok := m.Get(missing, false); ok {
		t.Error("missing file kept")
	}
}

// held reports whether m still keeps sessions, whatever Get would answer.
func held(m *Memo) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.found.Sessions != nil || m.path != ""
}

func TestMemoLetsGoOfPasswords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.json")
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	withPw := Sessions{Path: path, Passwords: true, Sessions: []Session{{ID: "a", password: newPassword("SECRET-MARKER")}}}
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	m := &Memo{Now: func() time.Time { return now }}

	// An import without passwords: what was read with them is dropped.
	m.Put(path, withPw)
	if _, ok := m.Get(path, false); ok {
		t.Fatal("passwords handed to an import without them")
	}
	if held(m) {
		t.Error("passwords kept after an import without them")
	}

	// Past its time: dropped on the next look.
	m.Put(path, withPw)
	now = now.Add(11 * time.Minute)
	if _, ok := m.Get(path, true); ok {
		t.Fatal("kept after 11 minutes")
	}
	if held(m) {
		t.Error("passwords kept after they expired")
	}
}

func TestMemoExpiresUnasked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.json")
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Memo{ttl: 20 * time.Millisecond}
	m.Put(path, Sessions{Path: path, Passwords: true, Sessions: []Session{{ID: "a", password: newPassword("SECRET-MARKER")}}})
	deadline := time.Now().Add(2 * time.Second)
	for held(m) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if held(m) {
		t.Error("kept past its time with nobody asking")
	}

	// A newer Put is not cleared by the older one's timer.
	m.Put(path, Sessions{Path: path})
	m.ttl = time.Hour
	m.Put(path, Sessions{Path: path})
	time.Sleep(60 * time.Millisecond)
	if !held(m) {
		t.Error("an older timer cleared a newer Put")
	}
	m.Clear()
}
