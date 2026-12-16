package fs

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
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

func TestSFTPOnlyRemoveAndRenameDoNotRunACommand(t *testing.T) {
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

	if _, err = svc.PlanRemove(ctx, "s", box); codeOf(err) != apperr.SFTPDirNotEmpty {
		t.Fatalf("non-empty dir = %v, want SFTP_DIR_NONEMPTY", err)
	}
	if _, err := os.Lstat(filepath.Join(box, "sub", "a.txt")); err != nil {
		t.Fatalf("refusing the folder removed something inside it: %v", err)
	}
	empty := filepath.Join(dir, "empty")
	if err := os.Mkdir(empty, 0o750); err != nil {
		t.Fatal(err)
	}
	plan, err = svc.PlanRemove(ctx, "s", empty)
	if err != nil {
		t.Fatal(err)
	}
	if plan.NonEmpty || plan.Command != "sftp rmdir "+shellx.Quote(empty) {
		t.Fatalf("empty dir plan = %+v", plan)
	}
	if err := svc.Remove(ctx, "s", empty, plan.Command); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(empty); !os.IsNotExist(err) {
		t.Fatalf("empty directory still there: %v", err)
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

	renamed := filepath.Join(dir, "renamed.txt")
	if err := os.WriteFile(renamed+".src", []byte("m"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.Rename(ctx, "s", renamed+".src", renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(renamed + ".src"); !os.IsNotExist(err) {
		t.Fatalf("old name still there: %v", err)
	}
	if _, err := os.Lstat(renamed); err != nil {
		t.Fatal(err)
	}
	if len(run.lines) != 0 {
		t.Fatalf("SFTP-only file operations ran commands: %v", run.lines)
	}
}

func TestAccessOverSFTPUsesTheTargetNotTheLink(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "ro.txt")
	if err := os.WriteFile(file, []byte("x"), 0o400); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	got, err := New(sftpOnlyConns{sc}, &recRun{}, quietLog()).Access(context.Background(), "s", link)
	if err != nil {
		t.Fatal(err)
	}
	if got.Writable {
		t.Fatal("a link to a read-only file looked writable")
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
