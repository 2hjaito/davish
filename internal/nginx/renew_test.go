package nginx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const showUbuntu = `certbot=yes
crond=yes
Id=certbot.timer
LoadState=loaded
UnitFileState=enabled
ActiveState=active
NextElapseUSecRealtime=Fri 2026-12-18 21:43:07 UTC

Id=certbot-renew.timer
LoadState=not-found
UnitFileState=
ActiveState=inactive
NextElapseUSecRealtime=

Id=snap.certbot.renew.timer
LoadState=not-found
UnitFileState=
ActiveState=inactive
NextElapseUSecRealtime=
`

const showFedora = `certbot=yes
Id=certbot.timer
LoadState=not-found
ActiveState=inactive

Id=certbot-renew.timer
LoadState=loaded
UnitFileState=disabled
ActiveState=inactive
NextElapseUSecRealtime=
`

const showNone = `certbot=yes
crond=yes
Id=certbot.timer
LoadState=not-found
ActiveState=inactive
`

func TestParseRenew(t *testing.T) {
	r := parseRenew(showUbuntu, "")
	if !r.Certbot || r.State != RenewTimer || r.Timer != "certbot.timer" || r.Next != "Fri 2026-12-18 21:43:07 UTC" || r.Enable != "" {
		t.Errorf("ubuntu: %+v", r)
	}
	if r.DryRun != "sudo certbot renew --dry-run" {
		t.Errorf("dry run: %q", r.DryRun)
	}

	r = parseRenew(showFedora, "")
	if r.State != RenewOff || r.Timer != "certbot-renew.timer" || r.Enable != "sudo systemctl enable --now certbot-renew.timer" {
		t.Errorf("fedora: %+v", r)
	}

	// A cron file renews even with the timer off.
	r = parseRenew(showFedora, "/etc/cron.d/certbot")
	if r.State != RenewCron || r.Cron != "/etc/cron.d/certbot" || r.Enable != "" {
		t.Errorf("cron: %+v", r)
	}

	r = parseRenew(showNone, "")
	if r.State != RenewOff || !strings.HasPrefix(r.Enable, "sudo sh -c ") || !strings.Contains(r.Enable, RenewCronFile) {
		t.Errorf("none: %+v", r)
	}

	// No systemd, no /etc/cron.d: nothing Davish can offer.
	r = parseRenew("certbot=yes\n", "")
	if r.State != RenewUnknown || r.Enable != "" {
		t.Errorf("unknown: %+v", r)
	}
	if r := parseRenew("crond=yes\n", ""); r.Certbot {
		t.Errorf("certbot found where it is missing: %+v", r)
	}
}

// The cron file is written once, with the lines meant, and a file already
// there (Davish's or anyone's) is never replaced.
func TestRenewCronScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the line runs in a POSIX shell on the server")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "davish-certbot-renew")
	if out, err := runScript(file); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	b, err := readTemp(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); got != strings.Join(renewCronLines, "\n")+"\n" {
		t.Errorf("file = %q", got)
	}

	other := filepath.Join(dir, "someone-else")
	if err := os.WriteFile(other, []byte("keep me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runScriptErr(other); err == nil {
		t.Error("an existing file was written over")
	}
	if b, _ := readTemp(other); string(b) != "keep me\n" {
		t.Errorf("existing file changed: %q", b)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "target"), link); err != nil {
		t.Skip("no symlinks")
	}
	if err := runScriptErr(link); err == nil {
		t.Error("written through a link")
	}
	if _, err := os.Stat(filepath.Join(dir, "target")); err == nil {
		t.Error("the link's target was created")
	}
}

// runScript runs the cron script for file in a temporary folder of the test.
func runScript(file string) ([]byte, error) {
	return exec.Command("sh", "-c", renewCronScript(file)).CombinedOutput() //nolint:gosec // the test's own script, on its temp dir
}

func runScriptErr(file string) error {
	_, err := runScript(file)
	return err
}

func readTemp(file string) ([]byte, error) {
	return os.ReadFile(file) //nolint:gosec // a file the test made in its temp dir
}
