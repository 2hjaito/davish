//go:build windows

package term

import (
	"os"
	"testing"
)

func cmdExe() string {
	if c := os.Getenv("ComSpec"); c != "" {
		return c
	}
	return `C:\Windows\System32\cmd.exe`
}

func TestLocalShellRunsOnAConPTY(t *testing.T) {
	r := newRecorder()
	s := newLocalService(r)
	_, err := s.openLocal(80, 24, cmdExe(), []string{"/c", "echo davish-ok& exit 3"}, localEnv())
	if err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "davish-ok")
	if e := r.waitExit(t); e.Code != 3 {
		t.Fatalf("exit code %d, want 3", e.Code)
	}
	s.CloseAll()
}

func TestLocalCloseEndsTheShell(t *testing.T) {
	r := newRecorder()
	s := newLocalService(r)
	id, err := s.openLocal(80, 24, cmdExe(), []string{"/k", "echo ready"}, localEnv())
	if err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "ready")
	if err := s.Resize(id, 100, 40); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(id); err != nil {
		t.Fatal(err)
	}
	r.waitExit(t)
	s.CloseAll()
}

func TestLocalShellIsOneThatExists(t *testing.T) {
	name, _ := localShell()
	if _, err := os.Stat(name); err != nil {
		t.Fatalf("shell %q: %v", name, err)
	}
}
