package audit

import (
	"context"
	"errors"
	"testing"

	"davish/internal/apperr"
)

// fakeShell is a host that runs nothing: it records the lines it was given
// and answers with what the test decides.
type fakeShell struct {
	lines  []string
	stdins [][]byte
	res    Result
	err    error
}

func (f *fakeShell) Run(_ context.Context, line string, stdin []byte) (Result, error) {
	f.lines = append(f.lines, line)
	f.stdins = append(f.stdins, stdin)
	return f.res, f.err
}

type fakeShells struct {
	shell *fakeShell
	err   error
}

func (f fakeShells) Shell(string) (Shell, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.shell, nil
}

// A module that only runs lines asks the runner, and the runner asks the
// host for its shell: that is the seam a WSL distribution plugs into, with
// the line reaching it exactly as the module wrote it.
func TestRunnerRunsOnTheHostsShell(t *testing.T) {
	sh := &fakeShell{res: Result{Stdout: []byte("ok\n"), Exit: 2}}
	log := New(&recorder{})
	r := NewRunner(fakeShells{shell: sh}, log)

	res, err := r.RunInput(context.Background(), "s", "test", "du -x -d1 /home", []byte("in\n"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Exit != 2 || string(res.Stdout) != "ok\n" {
		t.Errorf("res = %+v; want the shell's answer", res)
	}
	if len(sh.lines) != 1 || sh.lines[0] != "du -x -d1 /home" {
		t.Errorf("shell got %q, want the line as written", sh.lines)
	}
	if len(sh.stdins) != 1 || string(sh.stdins[0]) != "in\n" {
		t.Errorf("stdin = %q, want the caller's", sh.stdins)
	}
	e := log.Entries()
	if len(e) != 1 || e[0].Command != "du -x -d1 /home" || e[0].Exit != 2 {
		t.Errorf("log = %+v; want one entry with the line and exit 2", e)
	}
}

// A host that cannot run commands at all (a WSL distribution on a computer
// without wsl.exe) says so, and nothing is logged as if it ran.
func TestRunnerReportsAMissingShell(t *testing.T) {
	log := New(&recorder{})
	r := NewRunner(fakeShells{err: apperr.New(apperr.WSLUnavailable, "no wsl.exe here")}, log)
	if _, err := r.RunLine(context.Background(), "s", "test", "uptime"); err == nil {
		t.Fatal("err = nil, want WSL_UNAVAILABLE")
	} else {
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.WSLUnavailable {
			t.Errorf("err = %v, want WSL_UNAVAILABLE", err)
		}
	}
	if e := log.Entries(); len(e) != 0 {
		t.Errorf("log = %+v; want nothing recorded", e)
	}
}

// A command that could not run is an error, and the entry says so with -1.
func TestRunnerLogsAFailedCommand(t *testing.T) {
	sh := &fakeShell{err: apperr.New(apperr.CmdFailed, "wsl.exe did not finish the command")}
	log := New(&recorder{})
	r := NewRunner(fakeShells{shell: sh}, log)
	if _, err := r.RunLine(context.Background(), "s", "test", "docker ps"); err == nil {
		t.Fatal("err = nil, want the shell's error")
	}
	e := log.Entries()
	if len(e) != 1 || e[0].Exit != -1 {
		t.Errorf("log = %+v; want one entry with exit -1", e)
	}
}
