package disk

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// dfRoot is what df -kP prints for the distribution's own root.
const dfRoot = "Filesystem 1024-blocks Used Available Capacity Mounted on\n" +
	"/dev/sdd 1048576 419430 600000 42% /"

// A host whose shell greets its caller before running the line: the greeting
// shares stdout with the records, and the measurement behind it must still
// be read whole (#705).
func TestOverviewMeasuresThroughAGreeting(t *testing.T) {
	run := &lineRunner{res: audit.Result{Stdout: []byte(
		"Welcome to Ubuntu 24.04.1 LTS (GNU/Linux 6.6.87.2-microsoft-standard-WSL2 x86_64)\n" +
			string(nul(
				"as:user",
				"--df--", dfRoot,
				"--du--", "209715\t/usr", "104857\t/var", "419430\t/", "exit:0",
				"--duerr--", "",
				"--files--", "",
				"--deleted--", "",
			)))}}
	s := New(run, nil)

	o, err := s.Overview(context.Background(), "wsl", "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Measured != 419430<<10 || o.Mount.Used != 419430<<10 || len(o.Dirs) != 2 {
		t.Errorf("overview = %+v; the greeting cost the measurement", o)
	}
}

// A scan cut short — the process was killed at the deadline, or the pipe
// broke — still counts what arrived whole, and never turns half a record
// into a folder (#705).
func TestOverviewKeepsWhatArrivedBeforeACut(t *testing.T) {
	out := append(nul(
		"as:user",
		"--df--", dfRoot,
		"--du--", "209715\t/usr", "104857\t/var",
	), []byte("512\t/srv/ho")...)
	s := New(&lineRunner{res: audit.Result{Stdout: out}}, nil)

	o, err := s.Overview(context.Background(), "wsl", "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Measured != 0 || len(o.Dirs) != 2 || o.Dirs[0].Path != "/usr" {
		t.Errorf("overview = %+v; want the two whole records", o)
	}
	for _, d := range o.Dirs {
		if d.Path == "/srv/ho" {
			t.Fatalf("a half-written record became a folder: %+v", o.Dirs)
		}
	}
}

// Nothing measured at all is the one case worth a log line: it says what the
// command actually answered, and the command itself, so a host whose output
// Davish cannot read can be diagnosed from the support log (#705).
func TestOverviewLogsWhatCameBackWhenNothingWasMeasured(t *testing.T) {
	run := &lineRunner{res: audit.Result{
		Stdout: []byte("This account is currently not available.\n"),
		Stderr: []byte(`sh: 1: Syntax error: "if" unexpected` + "\n"),
		Exit:   2,
	}}
	var log bytes.Buffer
	s := New(run, nil)
	s.LogTo(slog.New(slog.NewTextHandler(&log, nil)))
	// sudo wants a password: the user branch runs, which is what came back
	// unreadable above.
	s.UseRoot(&fakeRoot{err: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")})

	o, err := s.Overview(context.Background(), "wsl", "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Measured != 0 || o.Skipped != "" {
		t.Fatalf("overview = %+v", o)
	}
	got := log.String()
	for _, want := range []string{
		"disk overview measured nothing",
		"mount=/",
		"exit=2",
		"This account is currently not available",
		"Syntax error",
		"cmd=",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("log lacks %q:\n%s", want, got)
		}
	}
}

// A skipped mount is not an unreadable measurement: it has a reason, so it
// is not logged as the mystery the log line exists for.
func TestOverviewDoesNotLogASkippedMount(t *testing.T) {
	s := New(&lineRunner{res: audit.Result{Stdout: nul(
		"as:user", "--skip--", skippedWindowsDrive, "--df--", dfWSL,
	)}}, nil)
	var log bytes.Buffer
	s.LogTo(slog.New(slog.NewTextHandler(&log, nil)))
	s.UseRoot(&fakeRoot{err: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")})

	if _, err := s.Overview(context.Background(), "wsl", "/mnt/c", ""); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Errorf("logged a mount that says why it is not measured:\n%s", log.String())
	}
}
