package database

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A file named with a new line must not reach the listing: it would read as
// several paths, one of them a fake "ok<TAB>size<TAB>path" line.
func TestFindSkipsNamesWithNewLines(t *testing.T) {
	if _, err := exec.LookPath("find"); err != nil {
		t.Skip("no find")
	}
	root := t.TempDir()
	good := filepath.Join(root, "app", "data.db")
	evil := filepath.Join(root, "x\nok\t99\t/etc/shadow\n.db")
	evilDir := filepath.Join(root, "dir\nname", "inner.db")
	for _, p := range []string{good, evil, evilDir} {
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Skipf("file system refuses the name: %v", err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Skipf("file system refuses the name: %v", err)
		}
	}
	script := `find "$1" \( -name .git -o ` + skipNewlineNames + ` \) -prune -o -type f -name '*.db' -print`
	out, err := exec.Command("sh", "-c", script, "sh", root).Output() //nolint:gosec // fixed script, temp dir
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != good {
		t.Errorf("listing = %q, want only %q", got, good)
	}
	if !strings.Contains(findLine, skipNewlineNames) {
		t.Error("the find line does not skip names with new lines")
	}
}
