//go:build !windows

package term

import "testing"

func TestLocalShellRunsOnAPTY(t *testing.T) {
	r := newRecorder()
	s := newLocalService(r)
	_, err := s.openLocal(80, 24, "/bin/sh", []string{"-c", "stty size; printf 'term=%s\\n' \"$TERM\"; exit 3"})
	if err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "24 80")
	r.waitFor(t, "term=xterm-256color")
	if e := r.waitExit(t); e.Code != 3 {
		t.Fatalf("exit code %d, want 3", e.Code)
	}
	s.CloseAll()
}

func TestLocalResizeReachesTheShell(t *testing.T) {
	r := newRecorder()
	s := newLocalService(r)
	id, err := s.openLocal(80, 24, "/bin/sh", []string{"-c", "printf ready; read x; stty size"})
	if err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "ready")
	if err := s.Resize(id, 100, 40); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(id, "\n"); err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "40 100")
	r.waitExit(t)
	s.CloseAll()
}

func TestLocalCloseEndsTheShell(t *testing.T) {
	r := newRecorder()
	s := newLocalService(r)
	id, err := s.openLocal(80, 24, "/bin/sh", []string{"-c", "printf ready; sleep 30"})
	if err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "ready")
	if err := s.Close(id); err != nil {
		t.Fatal(err)
	}
	if e := r.waitExit(t); e.Code == 0 {
		t.Fatalf("a hung-up shell reported success")
	}
	if err := s.Write(id, "x"); err == nil {
		t.Fatal("writing to a closed session should fail")
	}
	s.CloseAll()
}

func TestLocalShellIsOneThatExists(t *testing.T) {
	name, _ := localShell()
	if name == "" {
		t.Fatal("no shell")
	}
}
