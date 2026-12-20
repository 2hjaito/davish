package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSaveText(t *testing.T) {
	p := filepath.Join(t.TempDir(), "web-1.md")
	if err := SaveText(p, "# web-1\n"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p) //nolint:gosec // the test's own temp file
	if err != nil || string(b) != "# web-1\n" {
		t.Fatalf("read %q, %v", b, err)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", fi.Mode().Perm())
	}
	if err := SaveText("relative.md", "x"); err == nil {
		t.Error("a relative path was written")
	}
}
