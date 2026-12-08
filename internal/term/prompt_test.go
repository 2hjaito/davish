//go:build !windows

package term

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/runmark"
)

// The Deploy button and script shortcuts type a line that defines its own
// mark function and removes it at the end (internal/runmark). It must not
// remove anything the prompt needs: the prompt's DEBUG trap runs before every
// command, and a missing function there printed "command not found" on every
// line typed afterwards.
func TestPromptSurvivesARunMarkLine(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	rc := filepath.Join(t.TempDir(), "prompt.bash")
	if err := os.WriteFile(rc, []byte(promptScript), 0o600); err != nil {
		t.Fatal(err)
	}
	line := runmark.Define + "; " + runmark.Mark("n0", "begin;1") + "; true; " + runmark.Mark("n0", "end;0") + "; " + runmark.Undefine
	// Source the prompt as the terminal does, run the line, then two more
	// commands as a person typing on would; the prompt's clock must remain.
	script := `source "$1"; eval "$2"; true; ls / >/dev/null; declare -F __davish_clock >/dev/null && echo done`
	out, err := exec.Command(bash, "--norc", "--noprofile", "-c", script, "bash", rc, line).CombinedOutput() //nolint:gosec // a fixed script; the prompt file and line are the test's own
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "not found") || !strings.Contains(string(out), "done") {
		t.Fatalf("the prompt broke after a run-mark line:\n%s", out)
	}
}

// Every function the prompt defines is its own: nothing else typed into the
// terminal may define or remove the same name.
func TestPromptNamesDoNotClashWithRunMarks(t *testing.T) {
	if strings.Contains(promptScript, "__davish_mark") {
		t.Fatal("prompt.bash uses __davish_mark, the name the run marks define and unset")
	}
}
