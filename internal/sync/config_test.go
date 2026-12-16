package sync

import (
	"testing"

	"davish/internal/portable"
)

func TestResolveURL(t *testing.T) {
	if u, err := resolveURL(""); err != nil || u != "https://api.davish.app" {
		t.Fatalf("default = %q, %v", u, err)
	}
	if u, err := resolveURL("http://127.0.0.1:8080/"); err != nil || u != "http://127.0.0.1:8080" {
		t.Fatalf("local = %q, %v", u, err)
	}
	for _, bad := range []string{"http://api.davish.app", "ftp://x", "https://x/path"} {
		if _, err := resolveURL(bad); err == nil {
			t.Errorf("resolveURL(%q) accepted", bad)
		}
	}
}

// Nothing that turns sync on or points it elsewhere may travel in a .davish
// file or, later, in sync itself (spec 9, rule 5).
func TestSyncSwitchesNeverTravel(t *testing.T) {
	for _, key := range []string{"syncBeta", "sync", "syncURL", "syncEnabled"} {
		if portable.Travels(key) {
			t.Errorf("setting %q travels", key)
		}
	}
}

func TestNoAccountTakesTheFeaturesOut(t *testing.T) {
	t.Setenv(EnvNoAccount, "")
	if AccountsRemoved() {
		t.Fatal("a plain build and run should offer the account features")
	}
	t.Setenv(EnvNoAccount, "1")
	if !AccountsRemoved() {
		t.Fatal("DAVISH_NO_ACCOUNT=1 left the account features in")
	}
	t.Setenv(EnvNoAccount, "")
	old := NoAccount
	NoAccount = "1"
	t.Cleanup(func() { NoAccount = old })
	if !AccountsRemoved() {
		t.Fatal("a build with NoAccount=1 left the account features in")
	}
}
