package fs

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"

	"davish/internal/audit"
	"davish/internal/shellx"
)

// sftpOnlyConns is an SFTP connection that must not run a command.
type sftpOnlyConns struct{ c *sftp.Client }

func (s sftpOnlyConns) SFTP(string) (*sftp.Client, error) { return s.c, nil }
func (s sftpOnlyConns) SFTPOnly(string) bool              { return true }

// shellConns is a full SSH login: delete still goes through the runner.
type shellConns struct{ c *sftp.Client }

func (s shellConns) SFTP(string) (*sftp.Client, error) { return s.c, nil }

type recRun struct{ lines []string }

func (r *recRun) RunLine(_ context.Context, _, _, line string) (audit.Result, error) {
	r.lines = append(r.lines, line)
	return audit.Result{}, nil
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSFTPOnlyRemoveRenameAndChmodDoNotRunACommand(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	box := filepath.Join(dir, "box")
	if err := os.MkdirAll(filepath.Join(box, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(box, "sub", "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(keep, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "to-keep")
	if err := os.Symlink(keep, link); err != nil {
		t.Fatal(err)
	}

	run := &recRun{}
	svc := New(sftpOnlyConns{sc}, run, quietLog())
	ctx := context.Background()

	plan, err := svc.PlanRemove(ctx, "s", file)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Sudo != "" || plan.Command != "sftp remove "+shellx.Quote(file) {
		t.Fatalf("plan = %+v", plan)
	}
	if err := svc.Remove(ctx, "s", file, plan.Command); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}

	plan, err = svc.PlanRemove(ctx, "s", box)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.NonEmpty || !strings.Contains(plan.Command, "sftp remove -r ") {
		t.Fatalf("dir plan = %+v", plan)
	}
	if err := svc.Remove(ctx, "s", box, plan.Command); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(box); !os.IsNotExist(err) {
		t.Fatalf("directory still there: %v", err)
	}
	if _, err := os.Lstat(keep); err != nil {
		t.Fatalf("a file outside the directory was removed: %v", err)
	}

	plan, err = svc.PlanRemove(ctx, "s", link)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(ctx, "s", link, plan.Command); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("link still there: %v", err)
	}
	if _, err := os.Lstat(keep); err != nil {
		t.Fatalf("removing a link removed its target: %v", err)
	}

	modeFile := filepath.Join(dir, "mode.txt")
	if err := os.WriteFile(modeFile, []byte("m"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.Chmod(ctx, "s", modeFile, 0o400); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(modeFile)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o400 {
		t.Fatalf("mode = %o", st.Mode().Perm())
	}
	renamed := filepath.Join(dir, "renamed.txt")
	if err := svc.Rename(ctx, "s", modeFile, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(modeFile); !os.IsNotExist(err) {
		t.Fatalf("old name still there: %v", err)
	}
	if _, err := os.Lstat(renamed); err != nil {
		t.Fatal(err)
	}
	if len(run.lines) != 0 {
		t.Fatalf("SFTP-only file operations ran commands: %v", run.lines)
	}
}

func TestSSHRemoveStillRunsRm(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := &recRun{}
	svc := New(shellConns{sc}, run, quietLog())
	ctx := context.Background()
	plan, err := svc.PlanRemove(ctx, "s", file)
	if err != nil {
		t.Fatal(err)
	}
	want := shellx.Cmd("rm", "--", file).String()
	if plan.Command != want || plan.Sudo == "" {
		t.Fatalf("plan command %q sudo %q", plan.Command, plan.Sudo)
	}
	if err := svc.Remove(ctx, "s", file, plan.Command); err != nil {
		t.Fatal(err)
	}
	if len(run.lines) != 1 || run.lines[0] != want {
		t.Fatalf("ran %v, want %q", run.lines, want)
	}
	if _, err := os.Lstat(file); err != nil {
		t.Fatalf("a full SSH delete removed the file over SFTP: %v", err)
	}
}
