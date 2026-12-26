package term

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The tmux line runs in a real sh: tmux when the server has it, the login
// shell when it does not, and the start folder in both cases.
func TestShellCommandTmux(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell line")
	}
	bin := t.TempDir()
	dir := t.TempDir()
	shell := filepath.Join(bin, "fakeshell")
	write := func(p, body string) {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil { //nolint:gosec // a test script
			t.Fatal(err)
		}
	}
	write(shell, `echo "shell in $(pwd)"`)
	run := func(path string) string {
		cmd := exec.Command("/bin/sh", "-c", shellCommand(false, dir, "davish-1")) //nolint:gosec // the line under test
		cmd.Env = []string{"PATH=" + path, "SHELL=" + shell}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	resolved, _ := filepath.EvalSymlinks(dir)

	// PATH is only bin: sh and the fake shell are run by absolute path and
	// use builtins, and a real tmux on the machine (CI runners have one) must
	// not be found.
	// No tmux on PATH: the login shell, in the folder.
	if got := run(bin); got != "shell in "+resolved && got != "shell in "+dir {
		t.Errorf("without tmux: %q", got)
	}

	write(filepath.Join(bin, "tmux"), `echo "tmux $* in $(pwd)"`)
	want := "tmux new-session -A -s davish-1 ; set-option -t davish-1 mouse on in "
	if got := run(bin); got != want+resolved && got != want+dir {
		t.Errorf("with tmux: %q", got)
	}
}

func TestTmuxName(t *testing.T) {
	for name, ok := range map[string]bool{"davish-1": true, "a_b": true, "": false, "a b": false, "a;b": false, "x.y": false, "s:1": false} {
		if tmuxName.MatchString(name) != ok {
			t.Errorf("tmuxName(%q) = %v", name, !ok)
		}
	}
}
