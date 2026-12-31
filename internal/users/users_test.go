package users

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/sudo"
)

func pubKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk)))
}

func TestParseList(t *testing.T) {
	out := "U\thood\t1001\t/home/hood\t/bin/bash\thood davish-users docker\t2\tL\tJan 31, 2027\n" +
		"U\tdang\t1000\t/home/dang\t/bin/zsh\tdang sudo\t-1\tP\tnever\n" +
		"U\tbroken\tx\t/home/b\t/bin/sh\tb\t0\tP\tnever\n" +
		"noise\nDAVISH_LISTED\n"
	us := ParseList([]byte(out)).Users
	if len(us) != 2 {
		t.Fatalf("got %d users: %+v", len(us), us)
	}
	h := us[0]
	if h.Name != "hood" || h.UID != 1001 || !h.Davish || !h.Locked || h.Keys != 2 || h.Expires != "2027-01-31" || len(h.Groups) != 3 {
		t.Errorf("hood: %+v", h)
	}
	d := us[1]
	if d.Davish || d.Locked || d.Keys != -1 || d.Expires != "" || d.Shell != "/bin/zsh" {
		t.Errorf("dang: %+v", d)
	}
}

func TestLoginFollowsSSHD(t *testing.T) {
	out := "U\thood\t1001\t/home/hood\t/bin/bash\thood davish-users\t1\tL\tnever\n" +
		"U\tdang\t1000\t/home/dang\t/bin/bash\tdang sudo\t1\tP\tnever\n" +
		"S\tallowusers\tdang tester\n"
	ls := ParseList([]byte(out))
	if ls.Users[0].Login != "no" || ls.Users[1].Login != "yes" || len(ls.AllowUsers) != 2 {
		t.Errorf("allowusers: %+v", ls)
	}
	ls = ParseList([]byte(out + "S\tallowgroups\tsudo\n"))
	if ls.Users[0].Login != "no" || ls.Users[1].Login != "yes" {
		t.Errorf("both: %+v", ls.Users)
	}
	ls = ParseList([]byte("U\thood\t1001\t/h\t/bin/bash\thood\t1\tL\tnever\nS\tallowusers\tdev*\n"))
	if ls.Users[0].Login != "unknown" {
		t.Errorf("pattern: %+v", ls.Users)
	}
	ls = ParseList([]byte("U\thood\t1001\t/h\t/bin/bash\thood\t1\tL\tnever\n"))
	if ls.Users[0].Login != "yes" {
		t.Errorf("open: %+v", ls.Users)
	}
}

func TestCleanKey(t *testing.T) {
	k := pubKey(t)
	if got, err := CleanKey("  " + k + " hood@laptop \n"); err != nil || got != k+" hood@laptop" {
		t.Errorf("plain key: %q %v", got, err)
	}
	for _, bad := range []string{
		"",
		"not a key",
		`command="rm -rf /" ` + k,
		`from="1.2.3.4" ` + k,
		k + "\n" + k,
		"-----BEGIN OPENSSH PRIVATE KEY-----",
	} {
		if _, err := CleanKey(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	// A comment that could break out of the quoting is dropped, not kept.
	if got, err := CleanKey(k + " it's"); err != nil || got != k {
		t.Errorf("quote in comment: %q %v", got, err)
	}
}

func TestSpecCheck(t *testing.T) {
	for _, n := range []string{"hood", "a", "_svc", "dev-01", "x_y"} {
		if _, err := (Spec{Name: n}).check(); err != nil {
			t.Errorf("%s refused: %v", n, err)
		}
	}
	for _, n := range []string{"", "Hood", "1abc", "a b", "a;b", "davish-x", strings.Repeat("a", 33), "-x", "tên"} {
		if _, err := (Spec{Name: n}).check(); err == nil {
			t.Errorf("%q accepted", n)
		}
	}
	if _, err := (Spec{Name: "hood", Expires: "31/12/2027"}).check(); err == nil {
		t.Error("bad date accepted")
	}
}

type fakeRoot struct {
	state string
	lines []string
	out   string
	exit  int
}

func (f *fakeRoot) Run(_ context.Context, _, _ string, line string, _ []byte) (audit.Result, error) {
	f.lines = append(f.lines, line)
	return audit.Result{Stdout: []byte(f.out), Exit: f.exit}, nil
}

func (f *fakeRoot) State(context.Context, string) (string, error) { return f.state, nil }

func TestCreateRunsOnlyWhatWasConfirmed(t *testing.T) {
	ctx := context.Background()
	f := &fakeRoot{state: sudo.Root, out: "DAVISH_CREATED\n"}
	s := New(f)
	sp := Spec{Name: "hood", Key: pubKey(t), Expires: "2027-01-31"}
	p, err := s.PlanCreate(ctx, "id", sp)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(p.Command, "sudo") {
		t.Errorf("root login planned sudo: %s", p.Command)
	}
	other := sp
	other.Name = "mallory"
	var ae *apperr.Error
	if err := s.Create(ctx, "id", other, p.Command); !errors.As(err, &ae) || ae.Code != apperr.FSStale {
		t.Fatalf("a different account with another's confirmed command: %v", err)
	}
	if len(f.lines) != 0 {
		t.Fatalf("ran %d lines before the command matched", len(f.lines))
	}
	if err := s.Create(ctx, "id", sp, p.Command); err != nil {
		t.Fatal(err)
	}
	if len(f.lines) != 1 || !strings.Contains(f.lines[0], "chage -E 2027-01-31") || !strings.Contains(f.lines[0], "authorized_keys") {
		t.Errorf("line: %v", f.lines)
	}
}

func TestCreateSaysWhyItStopped(t *testing.T) {
	ctx := context.Background()
	f := &fakeRoot{state: "sudo", out: "DAVISH_EXISTS\n", exit: 3}
	s := New(f)
	sp := Spec{Name: "hood"}
	p, _ := s.PlanCreate(ctx, "id", sp)
	if !strings.HasPrefix(p.Command, "sudo -n ") {
		t.Errorf("sudo login: %s", p.Command)
	}
	err := s.Create(ctx, "id", sp, p.Command)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("err %v", err)
	}
}
