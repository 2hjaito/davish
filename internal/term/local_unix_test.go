//go:build !windows

package term

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLocalShellRunsOnAPTY(t *testing.T) {
	r := newRecorder()
	s := newLocalService(r)
	_, err := s.openLocal(80, 24, "/bin/sh", []string{"-c", "stty size; printf 'term=%s\\n' \"$TERM\"; exit 3"}, localEnv())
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
	id, err := s.openLocal(80, 24, "/bin/sh", []string{"-c", "printf ready; read x; stty size"}, localEnv())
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
	id, err := s.openLocal(80, 24, "/bin/sh", []string{"-c", "printf ready; sleep 30"}, localEnv())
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

func TestLocalZshGetsThePromptAfterTheUsersFiles(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh here")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("ZDOTDIR", "")
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("echo user-rc-loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newRecorder()
	s := newLocalService(r)
	args, env := s.withPrompt(zsh, []string{"-l"}, localEnv())
	id, err := s.openLocal(80, 24, zsh, append(args, "-i"), env)
	if err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "user-rc-loaded")
	r.waitFor(t, "❯") // the prompt's mark, drawn after the user's files
	if err := s.Write(id, "echo zdot=${ZDOTDIR:-unset}; exit\n"); err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "zdot=unset")
	r.waitExit(t)
	s.CloseAll()
}

func TestLocalPromptLeavesOtherShellsAlone(t *testing.T) {
	s := newLocalService(newRecorder())
	args, env := s.withPrompt("/bin/sh", []string{"-l"}, []string{"A=1"})
	if len(args) != 1 || len(env) != 1 {
		t.Fatalf("sh changed: %v %v", args, env)
	}
}

func TestLocalBashFourGetsThePrompt(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || bashMajor(bash) < 4 {
		t.Skip("no bash 4 or later here")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	r := newRecorder()
	s := newLocalService(r)
	args, env := s.withPrompt(bash, []string{"-l"}, localEnv())
	if _, err := s.openLocal(80, 24, bash, args, env); err != nil {
		t.Fatal(err)
	}
	r.waitFor(t, "❯")
	s.CloseAll()
}
