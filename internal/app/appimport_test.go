package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"davish/internal/conn"
	"davish/internal/store"
)

// bindingExport is a dummy Voltius export: the password is a marker, not a
// secret.
const bindingExport = `{"version":1,"connections":[
 {"_eid":"own","name":"own","host":"own.example","username":"u","auth_type":"password","password":"SECRET-MARKER-own"}]}`

// voltiusApp is an App with just what the Voltius bindings use, over an
// in-memory keychain and a fresh config dir.
func voltiusApp(t *testing.T) *App {
	t.Helper()
	lk, st, secrets := launch(memKeyring{}, t.TempDir())
	t.Cleanup(voltiusMemo.Clear)
	return &App{ctx: context.Background(), store: st, secrets: secrets, lock: lk,
		conns: &conn.Manager{}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// The box decides at import time: a listing read with passwords is never
// used by an import without them, and one read without is read again.
func TestImportVoltiusPasswordsFlag(t *testing.T) {
	for _, c := range []struct {
		name            string
		listed, imports bool
	}{
		{"listed with, imported without", true, false},
		{"listed with, imported with", true, true},
		{"listed without, imported with", false, true},
		{"listed without, imported without", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := voltiusApp(t)
			path := filepath.Join(t.TempDir(), "export.json")
			if err := os.WriteFile(path, []byte(bindingExport), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := a.VoltiusConnections(path, "", c.listed); err != nil {
				t.Fatal(err)
			}
			views, err := a.ImportVoltiusConnections(path, []string{"own"}, c.imports)
			if err != nil || len(views) != 1 {
				t.Fatalf("views %+v, err %v", views, err)
			}
			if views[0].HasPassword != c.imports {
				t.Errorf("HasPassword = %v, want %v", views[0].HasPassword, c.imports)
			}
			pw, err := a.secrets.Get(views[0].ID, store.SecretPassword)
			if c.imports && (err != nil || pw != "SECRET-MARKER-own") {
				t.Errorf("keychain: %q, %v", pw, err)
			}
		})
	}
}
