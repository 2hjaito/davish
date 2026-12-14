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
		Password: marker, Fullscreen: true,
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
	want := []string{"xfreerdp", "/v:win.example", "/u:ada", "/d:CORP", "/from-stdin"}
	if strings.Join(p.Argv, " ") != strings.Join(want, " ") {
		t.Fatalf("argv = %q", p.Argv)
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
	if err != nil {
		t.Fatal(err)
	}
	if l.Stdin != "" || strings.Contains(strings.Join(l.Argv, " "), "from-stdin") {
		t.Fatalf("linux = %+v", l)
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
