package fs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
)

// localSFTP serves this computer's files over an in-process SFTP server, so
// the code that talks to a server can be tried on real files in a temp folder.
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

func TestLinkAllowed(t *testing.T) {
	for _, c := range []struct {
		link, target uint32
		want         bool
	}{
		{0, 0, true},       // root's link to a root file
		{0, 1000, true},    // root linked to a user's file: root decided it
		{1000, 1000, true}, // a user's link to their own file
		{1000, 0, false},   // a user's link to a root file: the planted link
		{1000, 33, false},  // a user's link to another user's file
	} {
		if got := linkAllowed(c.link, c.target); got != c.want {
			t.Errorf("linkAllowed(%d, %d) = %v, want %v", c.link, c.target, got, c.want)
		}
	}
}

func TestWriteTargetFollowsALinkToYourOwnFileAndRefusesOneToNothing(t *testing.T) {
	posixOnly(t)
	if os.Geteuid() == 0 {
		t.Skip("root's links are followed, whatever they point to")
	}
	sc := localSFTP(t)
	dir := t.TempDir()
	actual := filepath.Join(dir, "real.conf")
	if err := os.WriteFile(actual, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.conf")
	dangling := filepath.Join(dir, "dangling.conf")
	if err := os.Symlink(actual, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	// (This server's RealPath does not resolve links; OpenSSH's does. The
	// owner rule is the same either way.)
	if got, _, err := writeTarget(sc, link); err != nil || got == "" {
		t.Errorf("link to own file: %q, %v", got, err)
	}
	if _, _, err := writeTarget(sc, dangling); err == nil {
		t.Error("a link to nothing was written through")
	} else if c := codeOf(err); c != apperr.FSPermissionDenied && c != apperr.NotFound {
		t.Errorf("link to nothing: %v", err)
	}
}

// Owner and mode go on the open file. tmp is swapped for a link to another
// file right after it is made; the file the link points to must keep its mode.
func TestKeepOwnerAndModeActsOnTheOpenFile(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("secret"), 0o640); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	tmp := filepath.Join(dir, ".f.davish-tmp")
	f, err := sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		t.Fatal(err)
	}
	// The swap: the name now leads to the victim.
	if err := os.Remove(tmp); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, tmp); err != nil {
		t.Fatal(err)
	}
	st := &sftp.FileStat{UID: uint32(os.Getuid()), GID: uint32(os.Getgid()), Mode: 0o600} //nolint:gosec // ids fit
	if err := keepOwnerAndMode(f, st); err != nil {
		t.Fatal(err)
	}
	f.Close() //nolint:errcheck,gosec // test
	if fi, err := os.Stat(victim); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("the file the swapped name led to was changed: %v, %v", fi.Mode().Perm(), err)
	}
}

func TestWriteKeepsMode(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "a.conf")
	if err := os.WriteFile(p, []byte("old"), 0o640); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	_, orig, err := writeTarget(sc, p)
	if err != nil {
		t.Fatal(err)
	}
	tmp := tmpName(p)
	if _, err := writeTemp(context.Background(), sc, tmp, []byte("new"), orig); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(tmp); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("temp mode = %v, %v; want 0640", fi.Mode().Perm(), err)
	}
}

func TestBackupKeepsModeAndTimes(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	p := filepath.Join(realTempDir(t), "app.conf")
	if err := os.WriteFile(p, []byte("secret"), 0o640); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	name, err := backup(context.Background(), sc, p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 || !fi.ModTime().Equal(when) {
		t.Errorf("backup mode %v, time %v; want 0640 and %v", fi.Mode().Perm(), fi.ModTime(), when)
	}
	if b, _ := os.ReadFile(name); string(b) != "secret" { //nolint:gosec // test path
		t.Errorf("backup content %q", b)
	}
}

// The backup's times are set by name; if the name is a link by then, the file
// behind it is left alone.
func TestSetBackupTimesLeavesALinkTargetAlone(t *testing.T) {
	sc := localSFTP(t)
	dir := t.TempDir()
	name := filepath.Join(dir, "a.bak")
	if err := os.WriteFile(name, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	made, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other")
	if err := os.WriteFile(other, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(other, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, name); err != nil {
		t.Fatal(err)
	}
	err = setBackupTimes(sc, name, made, time.Now())
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.FSChanged {
		t.Fatalf("setBackupTimes through a link = %v, want FS_CHANGED", err)
	}
	if fi, _ := os.Stat(other); !fi.ModTime().Equal(old) {
		t.Errorf("the file behind the link got new times: %v", fi.ModTime())
	}
}

func TestTrustedDirAcceptsYourOwnFolder(t *testing.T) {
	dir := realTempDir(t)
	if _, err := TrustedDir(localSFTP(t), dir); err != nil {
		t.Fatalf("TrustedDir(own folder) = %v, want nil", err)
	}
}

func TestTrustedDirRefusesAFolderOthersMayWrite(t *testing.T) {
	posixOnly(t)
	dir := realTempDir(t)
	if err := os.Chmod(dir, 0o777); err != nil { //nolint:gosec // the point of the test
		t.Fatal(err)
	}
	if got := codeOf(second(TrustedDir(localSFTP(t), dir))); got != apperr.FSSharedFolder {
		t.Fatalf("code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

func TestTrustedDirRefusesAParentOthersMayWrite(t *testing.T) {
	posixOnly(t)
	parent := realTempDir(t)
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0o755); err != nil { //nolint:gosec // a normal folder
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o777); err != nil { //nolint:gosec // the point of the test
		t.Fatal(err)
	}
	if got := codeOf(second(TrustedDir(localSFTP(t), child))); got != apperr.FSSharedFolder {
		t.Fatalf("code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

func TestTrustedDirAcceptsAStickyFolder(t *testing.T) {
	dir := realTempDir(t)
	if err := os.Chmod(dir, 0o777|os.ModeSticky); err != nil { //nolint:gosec // the point of the test
		t.Fatal(err)
	}
	if _, err := TrustedDir(localSFTP(t), dir); err != nil {
		t.Fatalf("TrustedDir(sticky folder) = %v, want nil", err)
	}
}

// A link you own leads to your own folder: allowed, and the folder is
// returned, so the build happens there and not through the link.
func TestTrustedDirFollowsYourOwnLink(t *testing.T) {
	posixOnly(t)
	root := realTempDir(t)
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil { //nolint:gosec // a normal folder
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	sc := localSFTP(t)
	// This server's RealPath does not resolve links (OpenSSH's does); a link
	// left on the real path is refused (TestTrustedDirRefusesALinkOnTheRealPath).
	if resolved, err := sc.RealPath(link); err != nil || resolved == link {
		t.Skip("the test server's RealPath does not resolve links")
	}
	got, err := TrustedDir(sc, link)
	if err != nil || got != target {
		t.Fatalf("TrustedDir(link to own folder) = %q, %v; want %q, nil", got, err, target)
	}
}

func TestTrustedDirRefusesALinkToASharedFolder(t *testing.T) {
	posixOnly(t)
	root := realTempDir(t)
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil { //nolint:gosec // made shared below
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o777); err != nil { //nolint:gosec // the point of the test
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	sc := localSFTP(t)
	// This server's RealPath does not resolve links (OpenSSH's does), so the
	// shared folder the link leads to cannot be seen here.
	if resolved, err := sc.RealPath(link); err != nil || resolved == link {
		t.Skip("the test server's RealPath does not resolve links")
	}
	if got := codeOf(second(TrustedDir(sc, link))); got != apperr.FSSharedFolder {
		t.Fatalf("code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

// In a folder others can rename in, the backup's times would be set by a name
// that could be a link by then: the backup is made, with its mode, and keeps
// its own times.
func TestBackupSkipsTimesInASharedFolder(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir := realTempDir(t)
	if err := os.Chmod(dir, 0o777); err != nil { //nolint:gosec // a shared folder is what this test is about
		t.Fatal(err)
	}
	p := filepath.Join(dir, "app.conf")
	if err := os.WriteFile(p, []byte("secret"), 0o640); err != nil { //nolint:gosec // a mode or a temp path is what this test is about
		t.Fatal(err)
	}
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	name, err := backup(context.Background(), sc, p, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 || fi.ModTime().Equal(when) {
		t.Errorf("backup mode %v, time %v; want 0640 and a time other than %v", fi.Mode().Perm(), fi.ModTime(), when)
	}
}
