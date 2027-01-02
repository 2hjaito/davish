package disk

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// dfWSL is what df -kP prints for a Windows drive attached at /mnt/c: the
// filesystem column is the drive, the numbers are Windows' own.
const dfWSL = "Filesystem 1024-blocks Used Available Capacity Mounted on\n" +
	"C:\\ 476000000 452000000 24000000 95% /mnt/c"

// A Windows disk that WSL attaches at /mnt/<letter> is not walked: the
// overview names the reason, and offers no sudo scan that would not happen
// either (#705).
func TestOverviewSkipsAWindowsDrive(t *testing.T) {
	run := &lineRunner{res: audit.Result{Stdout: nul(
		"as:user",
		"--skip--", skippedWindowsDrive,
		"--df--", dfWSL,
	)}}
	s := New(run, nil)
	// A sudo that wants a password must not turn into "measure with sudo…":
	// that scan would answer the same.
	s.UseRoot(&fakeRoot{err: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")})

	o, err := s.Overview(context.Background(), "wsl", "/mnt/c", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Skipped != skippedWindowsDrive {
		t.Errorf("Skipped = %q; want %q", o.Skipped, skippedWindowsDrive)
	}
	if o.AskSudo {
		t.Error("AskSudo is set: the password would buy no measurement")
	}
	if o.Measured != 0 || o.Partial || len(o.Dirs) != 0 || len(o.Files) != 0 || len(o.Deleted) != 0 {
		t.Errorf("overview = %+v; want nothing measured", o)
	}
	// The numbers the list already shows stay, and what they do not account
	// for is all of it: the UI draws the reason, not hatching.
	if o.Mount.Path != "/mnt/c" || o.Mount.Used != 452000000<<10 || o.Mount.Total != 476000000<<10 {
		t.Errorf("mount = %+v", o.Mount)
	}
	if o.Unmeasured != o.Mount.Used {
		t.Errorf("Unmeasured = %d; want the whole used size %d", o.Unmeasured, o.Mount.Used)
	}
	if o.Dirs == nil || o.Files == nil || o.Unreadable == nil || o.Deleted == nil {
		t.Error("lists must be empty, not nil, for the frontend")
	}
	// The refusal is asked of the mount itself, in the same command that
	// would have measured it: one round trip, no fancy detection.
	if len(run.ran) != 1 || !strings.Contains(run.ran[0], "9p:/mnt/?|drvfs:/mnt/?") {
		t.Errorf("ran %v; want the overview line with the Windows-drive guard", run.ran)
	}
}

// A script that refused a mount without naming why still says it was not
// measured, so no window draws an empty disk.
func TestParseOverviewSkipWithoutACode(t *testing.T) {
	o := parseOverview(nul("as:user", "--skip--", "", "--df--", dfWSL), "/mnt/c")
	if o.Skipped != skippedOther {
		t.Errorf("Skipped = %q; want %q", o.Skipped, skippedOther)
	}
	if o.Measured != 0 || o.Mount.Path != "/mnt/c" {
		t.Errorf("overview = %+v", o)
	}
	// A mount that was measured is not skipped.
	if o := parseOverview(nul("as:user", "--du--", "100\t/srv", "exit:0"), "/srv"); o.Skipped != "" {
		t.Errorf("Skipped = %q for a measured mount", o.Skipped)
	}
}

// The distribution's own root is measured the way any server's is: du and
// find arrive as one line, with their own timeouts, and what comes back is
// parsed into folders, large files and deleted-but-open files (#705).
func TestOverviewMeasuresTheDistroRoot(t *testing.T) {
	run := &lineRunner{res: audit.Result{Stdout: nul(
		"as:user",
		"--df--", "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sdd 1048576 419430 600000 42% /",
		"--du--",
		"209715\t/usr",
		"104857\t/var",
		"4096\t/home",
		"419430\t/",
		"exit:0",
		"--duerr--", "",
		"--files--", "104857600\t/home/me/vm.img",
		"--deleted--", "536870912\t42\twslhost\t/var/log/app.log (deleted)",
	)}}
	s := New(run, nil)

	o, err := s.Overview(context.Background(), "wsl", "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Skipped != "" || o.AskSudo || o.Mount.Path != "/" {
		t.Errorf("overview = %+v; want the distribution's root measured", o)
	}
	if o.Measured != 419430<<10 {
		t.Errorf("Measured = %d; want %d", o.Measured, 419430<<10)
	}
	if len(o.Dirs) != 3 || o.Dirs[0].Path != "/usr" || o.Dirs[2].Path != "/home" {
		t.Errorf("dirs = %+v", o.Dirs)
	}
	if len(o.Files) != 1 || len(o.Deleted) != 1 || len(o.Unreadable) != 0 {
		t.Errorf("files = %+v, deleted = %+v, unreadable = %v", o.Files, o.Deleted, o.Unreadable)
	}
	line := run.ran[0]
	for _, want := range []string{
		// du and find stay on the root's own filesystem, so nothing under
		// /mnt/c is entered.
		"timeout 90 du -x -d 3 -k -0",
		"timeout 90 find \"$m\" -xdev -type f -size +50M",
		"--deleted--",
		"9p:/mnt/?|drvfs:/mnt/?",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("line is missing %q: %s", want, line)
		}
	}
}

// The script itself, run by a real sh: a Windows drive is answered with the
// reason and no walking, and a mount WSL did not attach is measured as
// before. Fake mounted-filesystem lists stand in for /proc/mounts.
func TestOverviewScriptRefusesAWindowsDrive(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh, du and awk")
	}
	dir := t.TempDir()
	for _, name := range []string{"big.bin", "sub/small.bin"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 3<<20), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mounts := filepath.Join(t.TempDir(), "mounts")
	// A WSL 2 line, a WSL 1 line, the same drive path on a plain filesystem
	// (which is measured), and something else entirely.
	body := "C:\\ /mnt/c 9p rw,noatime,aname=drvfs;path=C:\\;uid=1000 0 0\n" +
		"D: /mnt/d drvfs rw,noatime,uid=1000 0 0\n" +
		"/dev/sde /mnt/e ext4 rw,relatime 0 0\n" +
		"host /srv/export 9p rw 0 0\n"
	if err := os.WriteFile(mounts, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(mount string) string {
		t.Helper()
		// sh -c <script> sh <mount> <mounted filesystems>
		line := "sh -c " + shellx.Quote(overviewScript) + " sh " + shellx.Quote(mount) + " " + shellx.Quote(mounts)
		out, err := exec.Command("sh", "-c", line).Output() //nolint:gosec // a fixed script run on what the test made
		if err != nil {
			t.Fatalf("%s: %v", mount, err)
		}
		return string(out)
	}

	for _, mount := range []string{"/mnt/c", "/mnt/d"} {
		out := run(mount)
		if !strings.Contains(out, "--skip--\x00"+skippedWindowsDrive+"\x00--df--") {
			t.Errorf("%s: output does not name the reason: %q", mount, out)
		}
		for _, not := range []string{"--du--", "--files--", "--deleted--"} {
			if strings.Contains(out, not) {
				t.Errorf("%s: walked a Windows drive: %q", mount, out)
			}
		}
	}
	for _, mount := range []string{"/srv/export", dir} {
		out := run(mount)
		if strings.Contains(out, "--skip--") {
			t.Errorf("%s: skipped a filesystem that is not a Windows drive: %q", mount, out)
		}
		if !strings.Contains(out, "--du--") || !strings.Contains(out, "exit:") {
			t.Errorf("%s: not measured: %q", mount, out)
		}
	}
	// The measured tree really arrived, sizes and all.
	o := parseOverview([]byte(run(dir)), dir)
	if o.Skipped != "" || o.Partial || o.Measured < 6<<20 {
		t.Errorf("overview of a temp tree = %+v", o)
	}
}
