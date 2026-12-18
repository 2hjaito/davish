package fs

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/platform"
)

// The account files that tell whether a group is the login's alone. Tests
// point them at their own.
var (
	passwdFile = "/etc/passwd"
	groupFile  = "/etc/group"
)

// maxAccountFile bounds how much of an account file is read.
const maxAccountFile = 8 << 20

// TrustedDir checks that no one but root and the login can rename things in
// dir or on the way to it, and returns the real path of dir. The caller then
// does everything under that path: each of its folders is a real folder (no
// link) that no one else can change, so a step taken by path there cannot
// be sent elsewhere, even when a link on the way to dir is re-pointed later.
//
// Checked are every folder of the real path, dir itself included, and every
// folder and link on the way to dir as written: each must belong to root or
// the login, and no folder may be shared (see sharedFor). The login is the
// owner of a file made in the folder for the purpose, read through its
// handle. A refusal is FSSharedFolder, for root as for anyone.
func TrustedDir(sc *sftp.Client, dir string) (string, error) {
	return trustedDir(sc, dir, func(at string) (uint32, error) { return probeLogin(sc, at) })
}

// trustedDir is TrustedDir with the login's uid taken from login, which is
// given the real path.
func trustedDir(sc *sftp.Client, dir string, login func(at string) (uint32, error)) (string, error) {
	at, err := sc.RealPath(dir)
	if err != nil {
		return "", mapErr("check", err)
	}
	// Windows servers are not checked. Windows OpenSSH reports no real
	// owners (uid and gid 0 for everything) and modes made up from the ACLs
	// (every folder 0777), so the check could tell nothing there and would
	// refuse every folder; the swap it guards against is built on POSIX
	// owners, modes and links. The SFTP path form tells such a server, as
	// platform.Detect does: /C:/Users/ann.
	if platform.WindowsPath(at) {
		return at, nil
	}
	if !path.IsAbs(at) {
		return "", apperr.New(apperr.Internal, "the server gave no full path")
	}
	at = path.Clean(at)
	uid, err := login(at)
	if err != nil {
		return "", err
	}
	if err := checkDir(sc, dir, at, uid); err != nil {
		return "", err
	}
	return at, nil
}

// probeLogin is the uid the server runs this session as: the owner of a new
// file it makes in dir, read through the open handle, not by name. The owner
// of the start folder is no guide: under a chroot, or for a service account,
// it is often root. The file has a name no one can guess, is made with
// O_EXCL (never through a link) and is removed at once.
func probeLogin(sc *sftp.Client, dir string) (uint32, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return 0, apperr.Wrap(apperr.Internal, "cannot make a name", err)
	}
	p := path.Join(dir, ".davish-probe-"+hex.EncodeToString(b))
	f, err := sc.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return 0, mapErr("check", err)
	}
	fi, err := f.Stat()
	f.Close()    //nolint:errcheck,gosec // nothing was written
	sc.Remove(p) //nolint:errcheck,gosec // best effort: a program emptying the folder may have taken it
	if err != nil {
		return 0, mapErr("check", err)
	}
	st, ok := fileStat(fi)
	if !ok {
		return 0, apperr.New(apperr.Internal, "server sent no file attributes")
	}
	return st.UID, nil
}

// checkDir checks the way to dir for login: every folder of at, dir's real
// path, and every folder or link on the way to dir as written that is not on
// the real path too.
func checkDir(sc *sftp.Client, dir, at string, login uint32) error {
	c := &dirCheck{sc: sc, login: login}
	onReal := map[string]bool{}
	for d := at; ; d = path.Dir(d) {
		if err := c.folder(d); err != nil {
			return err
		}
		onReal[d] = true
		if d == "/" {
			break
		}
	}
	// "/" is on the real path, so this ends there at the latest.
	for d := path.Clean(dir); path.IsAbs(d) && !onReal[d]; d = path.Dir(d) {
		if err := c.onTheWay(d); err != nil {
			return err
		}
	}
	return nil
}

// dirCheck checks folders for one login, reading the account files once,
// and only when a folder writable by its group needs them.
type dirCheck struct {
	sc       *sftp.Client
	login    uint32
	read     bool
	accounts *accounts
}

func refused(why string) error {
	return apperr.New(apperr.FSSharedFolder, why)
}

// folder checks a folder of the real path. The server resolved every link
// on it, so a link there now was put in since.
func (c *dirCheck) folder(p string) error {
	fi, st, err := c.lstat(p)
	switch {
	case err != nil:
		return err
	case fi.Mode()&os.ModeSymlink != 0:
		return refused("a link was put on the way while it was checked")
	case !fi.IsDir():
		return apperr.New(apperr.NotFound, "not a folder")
	}
	return c.owned(st)
}

// onTheWay checks a name on the way to dir as written. A link must belong
// to root or the login, who chose where it leads; a folder is checked as on
// the real path.
func (c *dirCheck) onTheWay(p string) error {
	fi, st, err := c.lstat(p)
	switch {
	case err != nil:
		return err
	case fi.Mode()&os.ModeSymlink != 0:
		if st.UID != 0 && st.UID != c.login {
			return refused("a link on the way belongs to another user")
		}
		return nil
	case !fi.IsDir():
		return apperr.New(apperr.NotFound, "not a folder")
	}
	return c.owned(st)
}

func (c *dirCheck) lstat(p string) (os.FileInfo, *sftp.FileStat, error) {
	fi, err := c.sc.Lstat(p)
	if err != nil {
		return nil, nil, mapErr("check", err)
	}
	st, ok := fileStat(fi)
	if !ok {
		return nil, nil, apperr.New(apperr.Internal, "server sent no file attributes")
	}
	return fi, st, nil
}

func (c *dirCheck) owned(st *sftp.FileStat) error {
	if st.UID != 0 && st.UID != c.login {
		return refused("a folder on the way belongs to another user")
	}
	if sharedFor(c.login, st.Mode, st.GID, c.private) {
		return refused("other users can rename things in a folder on the way")
	}
	return nil
}

// private tells whether gid is a group of the login alone. Account files
// that cannot be read or parsed tell nothing: the group counts as shared.
func (c *dirCheck) private(gid uint32) bool {
	if !c.read {
		c.read = true
		c.accounts, _ = readAccounts(c.sc) //nolint:errcheck // nil accounts: every group is shared
	}
	return c.accounts != nil && c.accounts.alone(c.login, gid)
}

// sharedFor tells whether users other than root and login may rename what
// is in a folder of this mode and group:
//   - in a sticky folder only an entry's owner may rename it, and the
//     owners are checked: not shared;
//   - writable by everyone: shared;
//   - writable by its group, for a root login: shared, whatever the group.
//     An ACL that lets another user write shows over SFTP only as the
//     group's write bit (the ACL mask), root's group included;
//   - writable by its group, for anyone else: shared unless the group is the
//     login's alone (private), as with a group of one's own and umask 002.
func sharedFor(login, mode, gid uint32, private func(gid uint32) bool) bool {
	switch {
	case mode&sISVTX != 0:
		return false
	case mode&0o002 != 0:
		return true
	case mode&0o020 == 0:
		return false
	case login == 0:
		return true
	}
	return !private(gid)
}

// account is a line of /etc/passwd, group one of /etc/group.
type account struct {
	name     string
	uid, gid uint32
}

type group struct {
	name    string
	gid     uint32
	members []string
}

type accounts struct {
	users  []account
	groups []group
}

// alone tells whether gid is a group of login alone: the login has an entry
// in /etc/passwd, no other user has gid as their primary group there, and
// every group of that gid in /etc/group names no member but the login. A
// login missing from /etc/passwd has its account elsewhere (LDAP and the
// like), and so may others: not alone.
func (a *accounts) alone(login, gid uint32) bool {
	names := map[string]bool{}
	for _, u := range a.users {
		if u.uid == login {
			names[u.name] = true
		}
	}
	if len(names) == 0 {
		return false
	}
	for _, u := range a.users {
		if u.gid == gid && u.uid != login {
			return false
		}
	}
	found := false
	for _, g := range a.groups {
		if g.gid != gid {
			continue
		}
		found = true
		for _, m := range g.members {
			if !names[m] {
				return false
			}
		}
	}
	return found
}

func readAccounts(sc *sftp.Client) (*accounts, error) {
	passwd, err := readSmall(sc, passwdFile)
	if err != nil {
		return nil, err
	}
	grp, err := readSmall(sc, groupFile)
	if err != nil {
		return nil, err
	}
	return parseAccounts(passwd, grp)
}

func readSmall(sc *sftp.Client, p string) ([]byte, error) {
	f, err := sc.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	b, err := io.ReadAll(io.LimitReader(f, maxAccountFile+1))
	if err == nil && len(b) > maxAccountFile {
		err = apperr.New(apperr.FSTooLarge, p+" is too large")
	}
	return b, err
}

// parseAccounts reads /etc/passwd and /etc/group. A line it cannot read (a
// NIS "+" line among them) fails it all: what such a line adds is unknown.
func parseAccounts(passwd, grp []byte) (*accounts, error) {
	var a accounts
	for _, f := range fields(passwd) {
		if len(f) != 7 {
			return nil, apperr.New(apperr.Internal, "cannot read "+passwdFile)
		}
		uid, uerr := strconv.ParseUint(f[2], 10, 32)
		gid, gerr := strconv.ParseUint(f[3], 10, 32)
		if f[0] == "" || uerr != nil || gerr != nil {
			return nil, apperr.New(apperr.Internal, "cannot read "+passwdFile)
		}
		a.users = append(a.users, account{name: f[0], uid: uint32(uid), gid: uint32(gid)})
	}
	for _, f := range fields(grp) {
		if len(f) != 4 {
			return nil, apperr.New(apperr.Internal, "cannot read "+groupFile)
		}
		gid, err := strconv.ParseUint(f[2], 10, 32)
		if f[0] == "" || err != nil {
			return nil, apperr.New(apperr.Internal, "cannot read "+groupFile)
		}
		g := group{name: f[0], gid: uint32(gid)}
		for _, m := range strings.Split(f[3], ",") {
			if m = strings.TrimSpace(m); m != "" {
				g.members = append(g.members, m)
			}
		}
		a.groups = append(a.groups, g)
	}
	return &a, nil
}

// fields splits each line that is not empty or a comment at ':'.
func fields(b []byte) [][]string {
	var out [][]string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, strings.Split(line, ":"))
	}
	return out
}
