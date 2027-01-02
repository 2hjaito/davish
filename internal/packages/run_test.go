package packages

import (
	"context"
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/wsl"
)

// asRoot stands in for sudo.Keeper: it keeps the line and the input it was
// given, and answers with res or err.
type asRoot struct {
	line  string
	stdin []byte
	res   audit.Result
	err   error
}

func (r *asRoot) Run(_ context.Context, _, _, line string, stdin []byte) (audit.Result, error) {
	r.line, r.stdin = line, stdin
	return r.res, r.err
}

func codeOf(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// discardEmitter keeps no events: a change reports what it did in its Outcome,
// not as an alert.
type discardEmitter struct{}

func (discardEmitter) Emit(string, any) {}

// aptRun is what apt is told when Davish runs it: yes to its own question, and
// dpkg keeping the configuration file that is on the disk.
const (
	aptRun = "-y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"
	aptEnv = "env DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none"
)

// The command the confirmation shows and the one that runs are the same line,
// from the same builder: the panel's Outcome.Command is what PackagesRunPlan
// gave the dialog, byte for byte, and the only thing taken off it is the sudo
// the keeper adds itself.
func TestTheConfirmationShowsTheCommandThatRuns(t *testing.T) {
	root := &asRoot{res: audit.Result{
		Stdout: []byte("Reading package lists...\nBuilding dependency tree...\n"),
		Exit:   0,
	}}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	names := []string{"openssl", "curl"}
	out, err := s.Run(context.Background(), "wsl", Apt, OpUpgrade, names, false)
	if err != nil {
		t.Fatal(err)
	}
	// What the dialog is given, from the binding it calls (PackagesRunPlan).
	shown, err := PlanRun(Apt, OpUpgrade, names, false)
	if err != nil {
		t.Fatal(err)
	}
	// With -y and dpkg's options, not the tidied-up line a terminal would get.
	want := "sudo " + aptEnv + " apt-get install --only-upgrade " + aptRun + " openssl curl"
	if shown != want {
		t.Errorf("the dialog is given %q; want %q", shown, want)
	}
	if out.Command != shown {
		t.Errorf("command = %q; want exactly what the dialog showed, %q", out.Command, shown)
	}
	// sudo is the keeper's business on every path, so the line it gets is the
	// same commands with that sudo taken off — and nothing else differs.
	asRoot, err := PlanRun(Apt, OpUpgrade, names, true)
	if err != nil {
		t.Fatal(err)
	}
	if root.line != asRoot {
		t.Errorf("ran %q; want %q", root.line, asRoot)
	}
	if withoutSudo(shown) != root.line {
		t.Errorf("%q without sudo is %q; want the line that ran, %q", shown, withoutSudo(shown), root.line)
	}
	if want := "Reading package lists...\nBuilding dependency tree...\n"; out.Stdout != want {
		t.Errorf("stdout = %q; want %q", out.Stdout, want)
	}
	if out.Exit != 0 {
		t.Errorf("exit = %d", out.Exit)
	}
}

// A login that is already root is shown the command it will get: no sudo, since
// there is none to add.
func TestARootLoginIsShownTheCommandWithoutSudo(t *testing.T) {
	root := &asRoot{res: audit.Result{Exit: 0}}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	names := []string{"nginx"}
	out, err := s.Run(context.Background(), "wsl", Apt, OpRemove, names, true)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := PlanRun(Apt, OpRemove, names, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(shown, "sudo ") || out.Command != shown {
		t.Errorf("command = %q, shown = %q; want one line, with no sudo", out.Command, shown)
	}
	if root.line != shown {
		t.Errorf("ran %q; want %q", root.line, shown)
	}
}

// Upgrading everything is two commands on apt, and they go as one line, as the
// plan writes them.
func TestRunPassesBothStepsOfAnAptUpgrade(t *testing.T) {
	root := &asRoot{}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	if _, err := s.Run(context.Background(), "wsl", Apt, OpUpgradeAll, nil, false); err != nil {
		t.Fatal(err)
	}
	want := "env DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none apt-get update -y " +
		"-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold && " +
		"env DEBIAN_FRONTEND=noninteractive APT_LISTCHANGES_FRONTEND=none apt-get upgrade " +
		"--with-new-pkgs -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold"
	if root.line != want {
		t.Errorf("ran %q; want %q", root.line, want)
	}
}

// Every manager is told not to ask: the flags differ, the intent does not.
func TestPlanRunAnswersWhatEachManagerAsks(t *testing.T) {
	tests := []struct {
		m, op string
		names []string
		want  string
	}{
		{Apt, OpInstall, []string{"nginx"},
			"sudo " + aptEnv + " apt-get install " + aptRun + " nginx"},
		{Apt, OpRemove, []string{"nginx"},
			"sudo " + aptEnv + " apt-get remove " + aptRun + " nginx"},
		{Apt, OpRefresh, nil,
			"sudo " + aptEnv + " apt-get update " + aptRun},
		{Dnf, OpUpgradeAll, nil, "sudo " + aptEnv + " dnf upgrade -y"},
		{Dnf, OpUpgradeSecurity, nil, "sudo " + aptEnv + " dnf upgrade --security -y"},
		{Yum, OpInstall, []string{"httpd"}, "sudo " + aptEnv + " yum install -y httpd"},
		{Apk, OpUpgrade, []string{"musl"}, "sudo " + aptEnv + " apk --no-progress add -u musl"},
		{Apk, OpUpgradeAll, nil,
			"sudo " + aptEnv + " apk --no-progress update && sudo " + aptEnv + " apk --no-progress upgrade"},
		{Zypper, OpUpgrade, []string{"curl"}, "sudo " + aptEnv + " zypper --non-interactive update curl"},
		{Zypper, OpUpgradeSecurity, nil,
			"sudo " + aptEnv + " zypper --non-interactive patch --category security"},
		{ZypperDup, OpUpgradeAll, nil,
			"sudo " + aptEnv + " zypper --non-interactive refresh && sudo " + aptEnv +
				" zypper --non-interactive dist-upgrade"},
	}
	for _, tt := range tests {
		got, err := PlanRun(tt.m, tt.op, tt.names, false)
		if err != nil || got != tt.want {
			t.Errorf("PlanRun %s %s %v = %q, %v; want %q", tt.m, tt.op, tt.names, got, err, tt.want)
		}
	}
}

// The terminal path is the command a person types, and stays that: Run's flags
// and environment belong to Run alone. A change to PlanAction would show up
// here as well as in its own table.
func TestPlanActionIsUnchangedByPlanRun(t *testing.T) {
	tests := []struct {
		m, op string
		names []string
		want  string
	}{
		{Apt, OpUpgradeAll, nil, "sudo apt-get update && sudo apt-get upgrade --with-new-pkgs"},
		{Apt, OpInstall, []string{"nginx"}, "sudo apt-get install nginx"},
		{Dnf, OpUpgradeSecurity, nil, "sudo dnf upgrade --security"},
		{Apk, OpUpgradeAll, nil, "sudo apk update && sudo apk upgrade"},
		{ZypperDup, OpUpgradeAll, nil, "sudo zypper refresh && sudo zypper dist-upgrade"},
	}
	for _, tt := range tests {
		got, err := PlanAction(tt.m, tt.op, tt.names, false)
		if err != nil || got != tt.want {
			t.Errorf("PlanAction %s %s %v = %q, %v; want %q", tt.m, tt.op, tt.names, got, err, tt.want)
		}
	}
}

// Nothing of this process's input reaches the command: a program that asks
// anyway reads end of file, so the change ends instead of waiting for a key
// nobody can press.
func TestRunGivesTheCommandNoInput(t *testing.T) {
	root := &asRoot{}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	if _, err := s.Run(context.Background(), "wsl", Apt, OpRefresh, nil, false); err != nil {
		t.Fatal(err)
	}
	if root.stdin != nil {
		t.Errorf("the command was given %q on its input", root.stdin)
	}
}

// A command that ran and failed is an exit code and stderr, not an error: the
// panel shows what apt said.
func TestRunKeepsAFailedCommandsOutput(t *testing.T) {
	root := &asRoot{res: audit.Result{
		Stderr: []byte("E: Unable to locate package davish-nothing\n"),
		Exit:   100,
	}}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	out, err := s.Run(context.Background(), "wsl", Apt, OpInstall, []string{"davish-nothing"}, false)
	if err != nil {
		t.Fatalf("a failing command reached the caller as %v", err)
	}
	if out.Exit != 100 {
		t.Errorf("exit = %d; want 100", out.Exit)
	}
	if want := "E: Unable to locate package davish-nothing\n"; out.Stderr != want {
		t.Errorf("stderr = %q; want %q", out.Stderr, want)
	}
}

// wsl.exe's note about this computer's localhost proxy is off the command's
// error stream — it is not the command's error, and beside one it reads as
// the reason — and comes back once as a hint. Everything the command said,
// apt's own lines and dpkg's word on a configuration file, stays as it came.
func TestRunKeepsWSLsOwnWordsOutOfTheError(t *testing.T) {
	const own = "wsl: Localhost proxy detected, but not mirrored in WSL. WSL in NAT mode does not support localhost proxies."
	apt := "W: Skipping acquire of configured file 'main/binary-i386/Packages'\n" +
		"Configuration file '/etc/nginx/nginx.conf'\n" +
		" ==> Modified (by you or by a script) since installation.\n" +
		" ==> Keeping old version as you requested.\n"
	// The shell that ran wsl.exe is what splits the two apart; the result it
	// handed back is what Run sees (internal/wsl.Shell.Run does exactly this).
	kept, notes := wsl.SplitOwn([]byte(own + "\n" + apt + own + "\n"))
	root := &asRoot{res: audit.Result{Stderr: kept, Notes: notes, Exit: 0}}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	out, err := s.Run(context.Background(), "wsl", Apt, OpUpgradeAll, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Stderr != apt {
		t.Errorf("stderr = %q; want %q", out.Stderr, apt)
	}
	// The same warning twice is said once.
	if out.Notice != own {
		t.Errorf("notice = %q; want the one line %q", out.Notice, own)
	}
	if strings.Contains(out.Stderr, "wsl:") {
		t.Errorf("wsl.exe's own line is still in the error output: %q", out.Stderr)
	}
}

// sudo asking for a password is passed on for the UI to ask: nothing ran, and
// the message is sudo's own.
func TestRunPassesOnSudoAskingForAPassword(t *testing.T) {
	root := &asRoot{
		res: audit.Result{Stderr: []byte("sudo: a password is required\n"), Exit: 1},
		err: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password"),
	}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	out, err := s.Run(context.Background(), "wsl", Apt, OpRefresh, nil, false)
	if codeOf(err) != apperr.SudoPasswordRequired {
		t.Fatalf("code = %q, %v", codeOf(err), err)
	}
	if !strings.Contains(out.Stderr, "a password is required") {
		t.Errorf("stderr = %q", out.Stderr)
	}
}

// A user who may not use sudo at all is told so, rather than the app pretending
// it could run the change.
func TestRunWithoutSudoSaysWhy(t *testing.T) {
	root := &asRoot{err: apperr.New(apperr.CmdNeedsRoot, "this user cannot use sudo")}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	if _, err := s.Run(context.Background(), "wsl", Apt, OpRefresh, nil, false); codeOf(err) != apperr.CmdNeedsRoot {
		t.Fatalf("code = %q, %v", codeOf(err), err)
	}
}

// With nothing that can run as root, Run refuses instead of running the change
// as the login user, which would fail halfway.
func TestRunNeedsAWayToRoot(t *testing.T) {
	s := New(nil, discardEmitter{})
	if _, err := s.Run(context.Background(), "wsl", Apt, OpRefresh, nil, false); codeOf(err) != apperr.CmdNeedsRoot {
		t.Fatalf("code = %q, %v", codeOf(err), err)
	}
}

// Names are checked before anything runs, as on the terminal path.
func TestRunChecksThePackagesFirst(t *testing.T) {
	root := &asRoot{}
	s := New(nil, discardEmitter{})
	s.UseRoot(root)

	if _, err := s.Run(context.Background(), "wsl", Apt, OpInstall, []string{"nginx; reboot"}, false); codeOf(err) != apperr.InvalidInput {
		t.Fatalf("code = %q, %v", codeOf(err), err)
	}
	if root.line != "" {
		t.Errorf("ran %q", root.line)
	}
}

// withoutSudo is what the dialog promises with the sudo taken off: one command
// per step, as the keeper runs them. It is what makes "the dialog shows the
// command that runs" checkable rather than a claim.
func withoutSudo(line string) string {
	steps := strings.Split(line, " && ")
	for i, step := range steps {
		steps[i] = strings.TrimPrefix(step, "sudo ")
	}
	return strings.Join(steps, " && ")
}
