package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
)

// posixOnly skips a test that needs POSIX owners and modes: the test server
// serves this computer's files, and on Windows it shows them the way Windows
// OpenSSH does, which TrustedDir does not check.
func posixOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs POSIX owners and modes")
	}
}

// realTempDir is t.TempDir() with its links resolved. The test server's
// RealPath does not resolve links (OpenSSH's does), and on macOS the temp
// folder is under /var, a link to /private/var.
func realTempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// owners is who the test server says owns p.
func owners(t *testing.T, sc *sftp.Client, p string) (uid, gid uint32) {
	t.Helper()
	fi, err := sc.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := fileStat(fi)
	if !ok {
		t.Skip("the server reports no owners")
	}
	return st.UID, st.GID
}

// useAccounts points the account files at test copies.
func useAccounts(t *testing.T, passwd, group string) {
	t.Helper()
	dir := t.TempDir()
	p, g := filepath.Join(dir, "passwd"), filepath.Join(dir, "group")
	if err := os.WriteFile(p, []byte(passwd), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g, []byte(group), 0o600); err != nil {
		t.Fatal(err)
	}
	oldP, oldG := passwdFile, groupFile
	passwdFile, groupFile = filepath.ToSlash(p), filepath.ToSlash(g)
	t.Cleanup(func() { passwdFile, groupFile = oldP, oldG })
}

func id(n uint32) string { return strconv.FormatUint(uint64(n), 10) }

func TestTrustedDirReturnsTheRealPath(t *testing.T) {
	posixOnly(t)
	dir := filepath.Join(realTempDir(t), "a")
	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // a normal folder
		t.Fatal(err)
	}
	got, err := TrustedDir(localSFTP(t), dir+"/../a")
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Errorf("TrustedDir = %q, want the real path %q", got, dir)
	}
}

// RealPath resolves every link (OpenSSH's does), so a link on the path it
// returns was put there since: refused. The test server does not resolve
// links, which is how one gets there here.
func TestTrustedDirRefusesALinkOnTheRealPath(t *testing.T) {
	posixOnly(t)
	base := realTempDir(t)
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0o755); err != nil { //nolint:gosec // a normal folder
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	sc := localSFTP(t)
	if resolved, err := sc.RealPath(link); err != nil || resolved != link {
		t.Skip("this server's RealPath resolves links")
	}
	if got := codeOf(second(TrustedDir(sc, link))); got != apperr.FSSharedFolder {
		t.Fatalf("code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

// The login is learned from a file TrustedDir makes in the folder, which it
// removes again.
func TestTrustedDirLeavesNoFileBehind(t *testing.T) {
	posixOnly(t)
	dir := realTempDir(t)
	if _, err := TrustedDir(localSFTP(t), dir); err != nil {
		t.Fatal(err)
	}
	if ents, err := os.ReadDir(dir); err != nil || len(ents) != 0 {
		t.Errorf("the folder holds %v (%v), want nothing", ents, err)
	}
}

func TestTrustedDirFailsWhereItCannotMakeAFile(t *testing.T) {
	posixOnly(t)
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	dir := realTempDir(t)
	if err := os.Chmod(dir, 0o555); err != nil { //nolint:gosec // a folder no one may write is the point
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) //nolint:gosec // let the temp folder be removed
	if got := codeOf(second(TrustedDir(localSFTP(t), dir))); got != apperr.FSPermissionDenied {
		t.Fatalf("code = %q, want %q", got, apperr.FSPermissionDenied)
	}
}

func TestProbeLoginIsTheOwnerOfANewFile(t *testing.T) {
	posixOnly(t)
	dir := realTempDir(t)
	sc := localSFTP(t)
	uid, err := probeLogin(sc, dir)
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := owners(t, sc, dir); uid != want {
		t.Errorf("probeLogin = %d, want %d", uid, want)
	}
}

// groupFolder is a folder 0775 of the group a new folder gets, inside a
// folder only its owner may write, and the uid and gid the server reports.
func groupFolder(t *testing.T, sc *sftp.Client) (dir string, uid, gid uint32) {
	t.Helper()
	dir = filepath.Join(realTempDir(t), "team")
	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // made group-writable below
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o775); err != nil { //nolint:gosec // a group-writable folder is the point
		t.Fatal(err)
	}
	uid, gid = owners(t, sc, dir)
	return dir, uid, gid
}

// Ubuntu and RHEL give each user a group of their own and umask 002, so
// their folders are 0775 of that group: nobody else is in it.
func TestTrustedDirAcceptsAFolderOfYourOwnGroup(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir, uid, gid := groupFolder(t, sc)
	useAccounts(t,
		"root:x:0:0:root:/root:/bin/sh\nme:x:"+id(uid)+":"+id(gid)+"::/home/me:/bin/sh\n",
		"root:x:0:\nme:x:"+id(gid)+":\n")
	if _, err := TrustedDir(sc, dir); err != nil {
		t.Fatalf("TrustedDir(folder of your own group) = %v, want nil", err)
	}
}

func TestTrustedDirRefusesAGroupWithOtherMembers(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir, uid, gid := groupFolder(t, sc)
	useAccounts(t,
		"me:x:"+id(uid)+":"+id(gid)+"::/home/me:/bin/sh\nbob:x:"+id(uid+1)+":"+id(gid+1)+"::/home/bob:/bin/sh\n",
		"team:x:"+id(gid)+":me,bob\n")
	if got := codeOf(second(TrustedDir(sc, dir))); got != apperr.FSSharedFolder {
		t.Fatalf("code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

func TestTrustedDirRefusesAGroupThatIsAnotherUsersPrimary(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir, uid, gid := groupFolder(t, sc)
	useAccounts(t,
		"me:x:"+id(uid)+":"+id(gid)+"::/home/me:/bin/sh\nbob:x:"+id(uid+1)+":"+id(gid)+"::/home/bob:/bin/sh\n",
		"team:x:"+id(gid)+":\n")
	if got := codeOf(second(TrustedDir(sc, dir))); got != apperr.FSSharedFolder {
		t.Fatalf("code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

func TestTrustedDirRefusesAGroupItCannotLookUp(t *testing.T) {
	posixOnly(t)
	sc := localSFTP(t)
	dir, uid, gid := groupFolder(t, sc)
	useAccounts(t, "me:x:"+id(uid)+":"+id(gid)+"::/home/me:/bin/sh\n", "me:x:"+id(gid)+":\n")
	groupFile = filepath.ToSlash(filepath.Join(t.TempDir(), "no-group-file"))
	if got := codeOf(second(TrustedDir(sc, dir))); got != apperr.FSSharedFolder {
		t.Fatalf("unreadable group file: code = %q, want %q", got, apperr.FSSharedFolder)
	}
}

// A root login trusts no group-writable folder, root's group included: an
// ACL letting another user write shows over SFTP only as the group's write
// bit. (The test server runs as this user, not root, so the root rule is
// tried here directly; sharedFor holds it.)
func TestTrustedDirRefusesAFolderNotRootsForARootLogin(t *testing.T) {
	posixOnly(t)
	if os.Geteuid() == 0 {
		t.Skip("the folder would be root's")
	}
	dir := realTempDir(t)
	sc := localSFTP(t)
	if got := codeOf(checkDir(sc, dir, dir, 0)); got != apperr.FSSharedFolder {
		t.Fatalf("root login, folder of another user: code = %q, want %q (not FS_PROTECTED)", got, apperr.FSSharedFolder)
	}
}

func TestSharedFor(t *testing.T) {
	private := func(gid uint32) bool { return gid == 1000 }
	for _, c := range []struct {
		name            string
		login, mode, gd uint32
		shared          bool
	}{
		{"root, 0755", 0, 0o755, 0, false},
		{"root, group-writable root group (an ACL mask)", 0, 0o775, 0, true},
		{"root, root:www-data 2775", 0, 0o2775, 33, true},
		{"root, everyone", 0, 0o777, 0, true},
		{"root, sticky /tmp", 0, 0o1777, 0, false},
		{"user, own private group 0775", 1000, 0o775, 1000, false},
		{"user, shared group 0775", 1000, 0o775, 33, true},
		{"user, root group 0775", 1000, 0o775, 0, true},
		{"user, everyone", 1000, 0o777, 1000, true},
		{"user, sticky", 1000, 0o1777, 0, false},
		{"user, 0755", 1000, 0o755, 33, false},
	} {
		if got := sharedFor(c.login, c.mode, c.gd, private); got != c.shared {
			t.Errorf("%s: shared = %v, want %v", c.name, got, c.shared)
		}
	}
}

func TestAccountsAlone(t *testing.T) {
	const passwd = "root:x:0:0:root:/root:/bin/bash\n" +
		"# a comment\n" +
		"ubuntu:x:1000:1000:Ubuntu:/home/ubuntu:/bin/bash\n" +
		"deploy:x:1001:1001::/home/deploy:/bin/sh\n" +
		"www-data:x:33:33:www-data:/var/www:/usr/sbin/nologin\n" +
		"svc:x:1002:2000::/srv:/bin/sh\n"
	const group = "root:x:0:\n" +
		"www-data:x:33:ubuntu\n" +
		"ubuntu:x:1000:\n" +
		"deploy:x:1001:ubuntu\n" +
		"team:x:2000:\n" +
		"solo:x:3000:ubuntu\n"
	a, err := parseAccounts([]byte(passwd), []byte(group))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name       string
		login, gid uint32
		alone      bool
	}{
		{"user-private group", 1000, 1000, true},
		{"a group listing only the login", 1000, 3000, true},
		{"a group with another member", 1001, 1001, false},
		{"another user's private group", 1000, 1001, false},
		{"a group another user has as primary", 1000, 2000, false},
		{"root's group", 1000, 0, false},
		{"a group not in the file", 1000, 4000, false},
		{"a login not in the file", 5000, 1000, false},
	} {
		if got := a.alone(c.login, c.gid); got != c.alone {
			t.Errorf("%s: alone = %v, want %v", c.name, got, c.alone)
		}
	}
}

func TestParseAccountsRefusesWhatItCannotRead(t *testing.T) {
	good := []byte("root:x:0:0:root:/root:/bin/sh\n")
	goodGroup := []byte("root:x:0:\n")
	for name, c := range map[string][2]string{
		"NIS line in passwd": {"root:x:0:0:root:/root:/bin/sh\n+::::::\n", string(goodGroup)},
		"NIS line in group":  {string(good), "root:x:0:\n+:::\n"},
		"short passwd line":  {"root:x:0\n", string(goodGroup)},
		"uid not a number":   {"root:x:zero:0:root:/root:/bin/sh\n", string(goodGroup)},
		"short group line":   {string(good), "root:x\n"},
	} {
		if _, err := parseAccounts([]byte(c[0]), []byte(c[1])); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

// second is the error of a two-value call.
func second[T any](_ T, err error) error { return err }
