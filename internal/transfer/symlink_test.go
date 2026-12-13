package transfer

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
)

// localSFTP serves this computer's files over an in-process SFTP server, so
// the copy code can be tried on real files in a temp folder.
func localSFTP(t *testing.T) *sftp.Client {
	t.Helper()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	srv, err := sftp.NewServer(struct {
		io.Reader
		io.WriteCloser
	}{sr, sw})
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() { _ = srv.Serve(); close(served) }()
	c, err := sftp.NewClientPipe(cr, cw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cw.Close() //nolint:errcheck,gosec // test cleanup: the server sees the end of its input
		<-served
		sw.Close() //nolint:errcheck,gosec // and the client the end of its
		c.Close()  //nolint:errcheck,gosec // test cleanup
	})
	return c
}

func TestNewPartIsNotGuessable(t *testing.T) {
	a, err := newPart("report.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newPart("report.txt")
	if a == b {
		t.Errorf("two runs got the same name %q", a)
	}
	if !strings.HasPrefix(a, ".report.txt.") || !strings.HasSuffix(a, ".davish-part") || a == partName("report.txt") {
		t.Errorf("part name = %q", a)
	}
}

func TestSameFile(t *testing.T) {
	mk := func(mode os.FileMode, uid uint32) os.FileInfo {
		return fakeInfo{mode: mode, st: &sftp.FileStat{UID: uid}}
	}
	want := mk(0o644, 1000)
	for _, c := range []struct {
		name string
		got  os.FileInfo
		ok   bool
	}{
		{"same file, grown", fakeInfo{mode: 0o644, size: 99, st: &sftp.FileStat{UID: 1000}}, true},
		{"another mode, a link to a 0600 secret", mk(0o600, 1000), false},
		{"another owner", mk(0o644, 0), false},
		{"not a regular file", mk(os.ModeDir|0o644, 1000), false},
	} {
		err := sameFile(want, c.got)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v, want ok=%v", c.name, err, c.ok)
		}
		if err != nil && codeOf(err) != apperr.FSChanged {
			t.Errorf("%s: code %v", c.name, codeOf(err))
		}
	}
}

type fakeInfo struct {
	mode os.FileMode
	size int64
	st   *sftp.FileStat
}

func (f fakeInfo) Name() string       { return "f" }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() os.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return f.st }

// A folder is walked, then each file opened by its path. Someone who can
// write the folder swaps a file for a link to a root-only secret in between;
// the copy must not carry the secret across.
func TestCopyRefusesAFileSwappedForALinkAfterTheWalk(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	src := filepath.Join(t.TempDir(), "src")
	dst := t.TempDir()
	if err := os.Mkdir(src, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("root only"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "notes.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	entries, _, err := walkRemote(context.Background(), sc, src, safeName)
	if err != nil || len(entries) != 1 {
		t.Fatalf("walk: %v, %v", entries, err)
	}
	// The swap, after the walk.
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, file); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(dst, "copy")
	_, err = copyFile(context.Background(), sc, sc, file, to, entries[0].info, testMeter(), false)
	if codeOf(err) != apperr.FSChanged {
		t.Fatalf("copy of a swapped file = %v, want FS_CHANGED", err)
	}
	if b, err := os.ReadFile(to); err == nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Errorf("the secret was copied: %q", b)
	}
}

func TestCopyFileKeepsModeOnTheOpenFile(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := t.TempDir()
	from := filepath.Join(dir, "a")
	if err := os.WriteFile(from, []byte("hello"), 0o640); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	fi, _ := os.Lstat(from)
	if err := copyFileInto(context.Background(), sc, sc, from, fi, dir, "b", testMeter()); err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(filepath.Join(dir, "b"))
	if err != nil || got.Mode().Perm() != 0o640 {
		t.Errorf("copy: %v, %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".b.*davish-part")); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

// Only what this run made is removed: a folder planted at the plain name of
// the old leftover, with files in it, is not touched.
func TestCopyDirLeavesAPlantedPartFolderAlone(t *testing.T) {
	sc := localSFTP(t)
	base := realTempDir(t)
	src := filepath.Join(base, "src")
	dstDir := filepath.Join(base, "dst")
	for _, d := range []string{src, dstDir} {
		if err := os.Mkdir(d, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "f"), []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	planted := filepath.Join(dstDir, partName("src"))
	if err := os.Mkdir(planted, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	keep := filepath.Join(planted, "keep")
	if err := os.WriteFile(keep, []byte("not yours"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	s := &Service{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.copyDir(context.Background(), sc, sc, src, dstDir, "src", testMeter()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("the planted folder's file is gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "src", "f")); err != nil {
		t.Errorf("the copy is missing: %v", err)
	}
}

func TestRemovePartDoesNotFollowALink(t *testing.T) {
	sc := localSFTP(t)
	base := t.TempDir()
	victim := filepath.Join(base, "victim")
	if err := os.Mkdir(victim, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	keep := filepath.Join(victim, "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	link := path.Join(base, ".x.davish-part")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if err := removePart(sc, link, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("what the link pointed to lost a file: %v", err)
	}
	if _, err := os.Lstat(link); err == nil {
		t.Error("the link itself is still there")
	}
	if err := removePart(sc, link, 0, nil); err != nil {
		t.Errorf("a part that is already gone: %v", err)
	}
}

// posixHost is whether the test server, which serves this computer's files,
// shows POSIX owners and modes (on Windows it shows them as Windows OpenSSH
// does).
var posixHost = runtime.GOOS != "windows"

// posixOnly skips a test that needs POSIX owners and modes.
func posixOnly(t *testing.T) {
	t.Helper()
	if !posixHost {
		t.Skip("needs POSIX owners and modes")
	}
}

// realTempDir is t.TempDir() with its links resolved. The test server's
// RealPath does not resolve links (OpenSSH's does), and fs.TrustedDir refuses
// a link on the real path; on macOS the temp folder is under /var, a link to
// /private/var.
func realTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func codeOf(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

var _ fs.FileInfo = fakeInfo{}

// A part folder that is not the one this run made (someone moved their own
// folder to its name) is left alone, with what is in it.
func TestRemovePartLeavesAFolderThatIsNotOurs(t *testing.T) {
	sc := localSFTP(t)
	base := t.TempDir()
	part := path.Join(base, ".x.davish-part")
	if err := os.MkdirAll(path.Join(part, "victimdir"), 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	keep := path.Join(part, "victimdir", "keep")
	if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	uid, ok := ownerOf(mustSFTPInfo(t, sc, part))
	if !ok {
		t.Skip("server reports no owner")
	}
	err := removePart(sc, part, uid+1, []string{"victimdir"})
	if codeOf(err) != apperr.FSChanged {
		t.Fatalf("removePart of a foreign folder = %v, want FS_CHANGED", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("a foreign folder lost a file: %v", err)
	}
}

// Only the names this run made are removed from its own part folder.
func TestRemovePartRemovesOnlyWhatTheRunMade(t *testing.T) {
	sc := localSFTP(t)
	base := t.TempDir()
	part := path.Join(base, ".x.davish-part")
	uid, err := makePart(sc, part, posixHost)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path.Join(part, "a"), 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Join(part, "a", "f"), []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := removePart(sc, part, uid, []string{"a", "a/f"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(part); err == nil {
		t.Error("the part folder is still there")
	}
}

func TestDownloadRefusesAFileSwappedForALinkAfterTheWalk(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	src := filepath.Join(t.TempDir(), "src")
	if err := os.Mkdir(src, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("root only"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "notes.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	entries, _, err := walkRemote(context.Background(), sc, src, safeName)
	if err != nil || len(entries) != 1 {
		t.Fatalf("walk: %v, %v", entries, err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, file); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "got")
	s := &Service{log: slog.New(slog.DiscardHandler)}
	err = s.getFile(context.Background(), sc, file, to, entries[0].info, testMeter())
	if codeOf(err) != apperr.FSChanged {
		t.Fatalf("download of a swapped file = %v, want FS_CHANGED", err)
	}
	if b, err := os.ReadFile(to); err == nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Errorf("the secret was downloaded: %q", b)
	}
}

func mustSFTPInfo(t *testing.T, sc *sftp.Client, p string) os.FileInfo {
	t.Helper()
	fi, err := sc.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}

// Nothing is chmod'ed unless the part folder is still the one this run made.
func TestSetModesDoesNothingToAFolderThatIsNotOurs(t *testing.T) {
	sc := localSFTP(t)
	part := path.Join(t.TempDir(), ".x.davish-part")
	uid, err := makePart(sc, part, posixHost)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path.Join(part, "sub"), 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	warned := false
	err = setModes(sc, part, uid+1, 0o750, []dirMode{{"sub", 0o500}}, func(error) { warned = true })
	if codeOf(err) != apperr.FSChanged {
		t.Fatalf("setModes on a foreign folder = %v, want FS_CHANGED", err)
	}
	for _, p := range []string{part, path.Join(part, "sub")} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() == 0o750 || fi.Mode().Perm() == 0o500 {
			t.Errorf("%s was chmod'ed to %v", p, fi.Mode().Perm())
		}
	}
	if warned {
		t.Error("it went on to chmod and failed")
	}
}

// A link at the part name is not a folder this run made: nothing behind it is
// touched.
func TestSetModesRefusesALinkAtThePartName(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	base := t.TempDir()
	part := path.Join(base, ".x.davish-part")
	uid, err := makePart(sc, part, posixHost)
	if err != nil {
		t.Fatal(err)
	}
	victim := path.Join(base, "victim")
	if err := os.Mkdir(victim, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.Remove(part); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, part); err != nil {
		t.Fatal(err)
	}
	if err := setModes(sc, part, uid, 0o700, nil, func(error) {}); codeOf(err) != apperr.FSChanged {
		t.Fatalf("setModes through a link = %v, want FS_CHANGED", err)
	}
	if fi, err := os.Stat(victim); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("what the link pointed to was chmod'ed: %v %v", fi, err)
	}
}

// A copy ends with the folders' own modes, set before the rename: a read-only
// folder is filled first and closed after.
func TestCopyDirEndsWithTheSourceModesAndLeavesNoPart(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	src := filepath.Join(t.TempDir(), "src")
	dstDir := realTempDir(t)
	if err := os.MkdirAll(filepath.Join(src, "ro"), 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "ro", "f"), []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(src, "ro"), 0o500); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o700); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(filepath.Join(src, "ro"), 0o755)            //nolint:gosec // let the temp folder be removed
		_ = os.Chmod(filepath.Join(dstDir, "copy", "ro"), 0o755) //nolint:gosec // let the temp folder be removed
	})
	s := &Service{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.copyDir(context.Background(), sc, sc, src, dstDir, "copy", testMeter()); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{
		filepath.Join(dstDir, "copy"):       0o700,
		filepath.Join(dstDir, "copy", "ro"): 0o500,
	} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != want {
			t.Errorf("%s mode = %v, want %v", p, fi.Mode().Perm(), want)
		}
	}
	ents, err := os.ReadDir(dstDir)
	if err != nil || len(ents) != 1 {
		t.Errorf("destination holds %v (%v), want only the copy", ents, err)
	}
}

// sharedDest makes a destination folder with the given mode (chmod, so the
// umask does not narrow it) and a small local source folder with one file.
func sharedDest(t *testing.T, mode os.FileMode) (src, dst string) {
	t.Helper()
	base := realTempDir(t)
	src = filepath.Join(base, "src")
	dst = filepath.Join(base, "dst")
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0o755); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "f"), []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.Chmod(dst, mode); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	return src, dst
}

func requireEmpty(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) != 0 {
		t.Errorf("destination holds %v (%v), want nothing", ents, err)
	}
}

func TestUploadDirRefusesASharedFolder(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	src, dst := sharedDest(t, 0o777)
	s := &Service{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	err := s.uploadDir(context.Background(), sc, src, dst, "src", testMeter())
	if got := codeOf(err); got != apperr.FSSharedFolder {
		t.Fatalf("code = %v (%v), want %v", got, err, apperr.FSSharedFolder)
	}
	requireEmpty(t, dst)
}

func TestCopyDirRefusesASharedFolder(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	src, dst := sharedDest(t, 0o777)
	s := &Service{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	err := s.copyDir(context.Background(), sc, sc, src, dst, "src", testMeter())
	if got := codeOf(err); got != apperr.FSSharedFolder {
		t.Fatalf("code = %v (%v), want %v", got, err, apperr.FSSharedFolder)
	}
	requireEmpty(t, dst)
}

func TestUploadDirIntoAStickyFolderWorks(t *testing.T) {
	sc := localSFTP(t)
	src, dst := sharedDest(t, 0o777|os.ModeSticky)
	s := &Service{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := s.uploadDir(context.Background(), sc, src, dst, "src", testMeter()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "src", "f")); err != nil {
		t.Errorf("the uploaded folder is missing its file: %v", err)
	}
}

func TestUploadFileIntoASharedFolderStillWorks(t *testing.T) {
	sc := localSFTP(t)
	_, dst := sharedDest(t, 0o777)
	local := filepath.Join(t.TempDir(), "one")
	if err := os.WriteFile(local, []byte("x"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	fi, err := os.Stat(local)
	if err != nil {
		t.Fatal(err)
	}
	if err := uploadFile(context.Background(), sc, local, fi, dst, "one", nil, testMeter()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "one")); err != nil {
		t.Errorf("the file is missing: %v", err)
	}
}

// A rename by path cannot be pinned to the file renamed: what stands at the
// name afterwards must still be the file that was written.
func placedFixture(t *testing.T) (string, os.FileInfo) {
	t.Helper()
	sc := localSFTP(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "a")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	want, err := sc.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return p, want
}

func TestVerifyPlacedRefusesALink(t *testing.T) {
	p, want := placedFixture(t)
	other := filepath.Join(filepath.Dir(p), "other")
	if err := os.WriteFile(other, []byte("hello"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, p); err != nil {
		t.Fatal(err)
	}
	if err := verifyPlaced(localSFTP(t), p, want); codeOf(err) != apperr.FSReplaced {
		t.Fatalf("verifyPlaced on a link = %v, want FS_REPLACED", err)
	}
}

func TestVerifyPlacedRefusesAnotherSize(t *testing.T) {
	p, want := placedFixture(t)
	if err := os.WriteFile(p, []byte("hello, longer"), 0o644); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	if err := verifyPlaced(localSFTP(t), p, want); codeOf(err) != apperr.FSReplaced {
		t.Fatalf("verifyPlaced on another size = %v, want FS_REPLACED", err)
	}
}

func TestVerifyPlacedAcceptsTheFile(t *testing.T) {
	p, want := placedFixture(t)
	if err := verifyPlaced(localSFTP(t), p, want); err != nil {
		t.Fatal(err)
	}
}

// A folder a program empties as files arrive (a drop or hot folder) takes the
// file the moment it is in place: nothing stands at the name, nothing was
// replaced.
func TestVerifyPlacedAcceptsAFileAlreadyTakenAway(t *testing.T) {
	p, want := placedFixture(t)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := verifyPlaced(localSFTP(t), p, want); err != nil {
		t.Fatalf("verifyPlaced on a file gone already = %v, want nil", err)
	}
}

func TestVerifyPlacedRefusesAFolder(t *testing.T) {
	p, want := placedFixture(t)
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := verifyPlaced(localSFTP(t), p, want); codeOf(err) != apperr.FSReplaced {
		t.Fatalf("verifyPlaced on a folder = %v, want FS_REPLACED", err)
	}
}

// The part folder is closed to everyone else while it is built, whatever the
// server's umask (internal-sftp -u 0000 would leave it 0777).
func TestMakePartClosesTheFolderToOthers(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	part := path.Join(t.TempDir(), ".x.davish-part")
	if _, err := makePart(sc, part, posixHost); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(part)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("part folder mode = %v, want 0700", fi.Mode().Perm())
	}
}
