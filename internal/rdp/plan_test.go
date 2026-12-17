package rdp

import (
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// marker is a value that must never show up on a command line or in an .rdp file.
const marker = `s3cret /p:nope "quoted"`

func TestPlanNeverPutsThePasswordOnTheCommandLine(t *testing.T) {
	req := Request{
		Host: "win.example", Port: 3390, User: "ada", Domain: "CORP",
		Password: marker,
	}
	for _, goos := range []string{"windows", "linux"} {
		p, err := PlanFor(req, goos)
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		joined := strings.Join(p.Argv, "\n")
		if p.ContainsSecret(marker) || strings.Contains(joined, "s3cret") || strings.Contains(joined, "/p:") {
			t.Fatalf("%s argv contains the password: %q", goos, p.Argv)
		}
		if strings.Contains(joined, ".rdp") || strings.Contains(joined, "temp") {
			t.Fatalf("%s argv names a file: %q", goos, p.Argv)
		}
		if strings.Contains(p.CredTarget, marker) || strings.Contains(p.CredUser, marker) {
			t.Fatalf("%s credential name contains the password", goos)
		}
	}
}

func TestWindowsUsesCredentialManagerNotStdin(t *testing.T) {
	p, err := PlanFor(Request{Host: "win.example", Port: 3389, User: "ada", Domain: "CORP", Password: marker}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if p.Stdin != "" {
		t.Fatalf("stdin = %q, want empty", p.Stdin)
	}
	if p.CredTarget != "TERMSRV/win.example" || p.CredUser != `CORP\ada` || p.CredPass != marker {
		t.Fatalf("cred = %q %q (pass len %d)", p.CredTarget, p.CredUser, len(p.CredPass))
	}
	if p.Argv[0] != "mstsc" || p.Argv[1] != "/v:win.example" {
		t.Fatalf("argv = %q", p.Argv)
	}
}

func TestWindowsCustomPortMatchesTheCredential(t *testing.T) {
	p, err := PlanFor(Request{Host: "10.0.0.5", Port: 3391, User: "ada", Password: "x"}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if p.Argv[1] != "/v:10.0.0.5:3391" || p.CredTarget != "TERMSRV/10.0.0.5:3391" {
		t.Fatalf("argv %q target %q", p.Argv, p.CredTarget)
	}
}

func TestLinuxPasswordGoesToStdinOnly(t *testing.T) {
	p, err := PlanFor(Request{Host: "win.example", Port: 3389, User: "ada", Domain: "CORP", Password: marker}, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if p.Stdin != marker+"\n" {
		t.Fatal("stdin is not the password line")
	}
	if p.CredPass != "" {
		t.Fatal("linux plan stored a Windows credential")
	}
	want := []string{"xfreerdp", "/v:win.example", "/u:ada", "/d:CORP", "/cert:tofu", "/from-stdin"}
	if strings.Join(p.Argv, " ") != strings.Join(want, " ") {
		t.Fatalf("argv = %q", p.Argv)
	}
	joined := strings.Join(p.Argv, " ")
	if strings.Contains(joined, "/cert:ignore") || strings.Contains(joined, "/p:") || strings.Contains(joined, " /p") {
		t.Fatalf("argv weakens the certificate check or names a password flag: %q", p.Argv)
	}
}

func TestLinuxAlwaysPassesTheDomainSoStdinIsOnlyThePassword(t *testing.T) {
	p, err := PlanFor(Request{Host: "win.example", Port: 3389, User: "ada", Password: "x"}, "linux")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range p.Argv {
		if a == "/d:" {
			found = true
		}
	}
	if !found {
		t.Fatalf("argv = %q, want an empty /d:", p.Argv)
	}
	if p.Stdin != "x\n" {
		t.Fatalf("stdin = %q", p.Stdin)
	}
}

func TestNoPasswordLetsTheClientAsk(t *testing.T) {
	w, err := PlanFor(Request{Host: "win.example", Port: 3389, User: "ada"}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if w.CredPass != "" || w.Stdin != "" || len(w.Argv) != 2 {
		t.Fatalf("windows = %+v", w)
	}
	l, err := PlanFor(Request{Host: "win.example", Port: 3389, User: "ada"}, "linux")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.RDPPasswordNeeded {
		t.Fatalf("linux err = %v", err)
	}
	if l.Stdin != "" || len(l.Argv) != 0 {
		t.Fatalf("linux plan = %+v", l)
	}
}

func TestDecideCredLeavesAUsersOwnEntry(t *testing.T) {
	// No entry yet: a saved password may be written, and there is nothing to delete.
	if got := DecideCred(false, "", true); got != CredWrite {
		t.Fatalf("missing, with password = %v", got)
	}
	if got := DecideCred(false, "", false); got != CredLeave {
		t.Fatalf("missing, no password = %v", got)
	}
	// mstsc "Remember me" has no Davish comment. Never overwrite or delete it.
	for _, comment := range []string{"", "TERMSRV", "Remember me"} {
		if got := DecideCred(true, comment, true); got != CredLeave {
			t.Fatalf("foreign %q with password = %v", comment, got)
		}
		if got := DecideCred(true, comment, false); got != CredLeave {
			t.Fatalf("foreign %q without password = %v", comment, got)
		}
	}
	// An entry Davish wrote may be replaced, or removed when no password is saved.
	if got := DecideCred(true, CredComment, true); got != CredWrite {
		t.Fatalf("ours with password = %v", got)
	}
	if got := DecideCred(true, CredComment, false); got != CredDelete {
		t.Fatalf("ours without password = %v", got)
	}
	if got := DecideCred(true, "davish", true); got != CredLeave {
		t.Fatalf("a lookalike comment was treated as ours: %v", got)
	}
}

func TestMacOSIsUnsupported(t *testing.T) {
	_, err := PlanFor(Request{Host: "win.example", Port: 3389, User: "ada", Password: marker}, "darwin")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.RDPUnsupported {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatal("the error contains the password")
	}
}
