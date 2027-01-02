//go:build integration

package packages_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/packages"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

func code(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// A change run on a host with no terminal goes through the same shell and the
// same audit log as every other command, as root: sudo asks for a password
// first, then apt runs, and what it printed and how it exited are the answer.
func TestRunAsRootThroughSudo(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	log := audit.New(discard{})
	runner := audit.NewRunner(audit.SSHSource(m), log)
	s := packages.New(runner, discard{})
	keeper := sudo.New(runner)
	s.UseRoot(keeper)

	// Nothing is asked of the user by Davish itself: sudo without a password
	// is tried first, and its refusal is what the UI answers with.
	out, err := s.Run(ctx, id, packages.Apt, packages.OpInstall, []string{"davish-nothing"}, false)
	if code(err) != apperr.SudoPasswordRequired {
		t.Fatalf("before the password: %v", err)
	}
	if !strings.Contains(out.Stderr, "a password is required") {
		t.Errorf("stderr = %q", out.Stderr)
	}
	if err := keeper.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}

	out, err = s.Run(ctx, id, packages.Apt, packages.OpInstall, []string{"davish-nothing"}, false)
	if err != nil {
		t.Fatalf("after the password: %v", err)
	}
	// A package that does not exist: apt says so, and reports it by exit code.
	if out.Exit == 0 {
		t.Errorf("apt installed a package that does not exist, exit %d, stdout %q", out.Exit, out.Stdout)
	}
	if !strings.Contains(out.Stderr, "Unable to locate package davish-nothing") {
		t.Errorf("stderr = %q", out.Stderr)
	}
	if want := "sudo env DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none " +
		"apt-get install -y -o Dpkg::Options::=--force-confdef " +
		"-o Dpkg::Options::=--force-confold davish-nothing"; out.Command != want {
		t.Errorf("command = %q; want %q", out.Command, want)
	}

	// The change is in the command log, with its exit, like anything Davish
	// runs: the panel is not the only record of it. The earlier entries are
	// sudo asked without a password, which exited 1; the last one is the
	// command that ran.
	var ran *audit.Entry
	entries := log.Entries()
	for i, e := range entries {
		if strings.Contains(e.Command, testsshd.SudoPassword) {
			t.Errorf("the password reached the log: %s", e.Command)
		}
		if e.App == "packages" && strings.Contains(e.Command, "apt-get install") &&
			strings.Contains(e.Command, "davish-nothing") {
			ran = &entries[i]
		}
	}
	if ran == nil {
		t.Fatal("the change is not in the command log")
	}
	if ran.Exit != out.Exit {
		t.Errorf("logged exit %d, want %d", ran.Exit, out.Exit)
	}
}
