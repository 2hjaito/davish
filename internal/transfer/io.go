package transfer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
)

// partName is where an item is written before it gets its final name, so
// that a canceled or failed transfer never leaves a half-written file
// under the real name.
func partName(name string) string {
	return "." + name + ".davish-part"
}

// newPart is partName with a name no one can guess, for a copy or upload to
// a server. Someone who can write the folder could plant something at the
// plain name before the run (a link, a folder) and have the cleanup that
// "replaces a leftover" act on it; with a new name each run there is no
// leftover to clean, and the run only ever touches what it made.
func newPart(name string) (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", apperr.Wrap(apperr.Internal, "cannot make a name", err)
	}
	return "." + name + "." + hex.EncodeToString(b) + ".davish-part", nil
}

// ownerOf is the user id the server reports for fi, and false when it does
// not report one.
func ownerOf(fi os.FileInfo) (uint32, bool) {
	st, ok := fi.Sys().(*sftp.FileStat)
	if !ok {
		return 0, false
	}
	return st.UID, true
}

// makePart makes the folder a run builds in, closed to everyone else, and
// returns who owns it, so that later steps can tell it from a folder someone
// moved to its name. posix is false for a Windows server, which shows every
// folder as 0777 whatever its ACL says.
func makePart(sc *sftp.Client, p string, posix bool) (uint32, error) {
	if err := sc.Mkdir(p); err != nil {
		return 0, err
	}
	uid, err := closePart(sc, p, posix)
	if err != nil {
		sc.RemoveDirectory(p) //nolint:errcheck,gosec // best effort: still empty
		return 0, err
	}
	return uid, nil
}

// closePart makes the part folder 0700 at once: a new folder takes the
// server's umask, and internal-sftp -u 0000 makes it 0777, which would let
// others rename what is in it for the whole build. By path, which is safe
// here: the folder it is in was checked first (fs.TrustedDir), so no one
// else can change the way to it. setModes gives the final modes before the
// rename.
func closePart(sc *sftp.Client, p string, posix bool) (uint32, error) {
	// A file system that refuses chmod (vfat) is judged by the mode it shows
	// below, as one that ignores it is.
	sc.Chmod(p, 0o700) //nolint:errcheck,gosec // the mode is checked below
	fi, err := sc.Lstat(p)
	if err != nil {
		return 0, err
	}
	uid, ok := ownerOf(fi)
	if !ok || !fi.IsDir() {
		return 0, apperr.New(apperr.FSChanged, "cannot tell who owns the folder just made")
	}
	// Only write matters: whoever may write the folder may rename in it. A
	// file system that ignores chmod (vfat) and shows 0755 is fine. Folders
	// on Windows servers are not checked (fs.TrustedDir).
	if posix && fi.Mode().Perm()&0o022 != 0 {
		return 0, apperr.New(apperr.FSSharedFolder, "the folder being built stays open to other users")
	}
	return uid, nil
}

// stillOurs checks that p, looked at without following a link, is a folder
// owned by uid: the one this run made. Someone who can write the destination
// folder sees the part folder appear and can move their own folder, or a
// link, to its name. A path cannot be pinned the way an open file can, so
// this narrows the gap to one round trip and does not close it.
func stillOurs(sc *sftp.Client, p string, uid uint32) error {
	fi, err := sc.Lstat(p)
	if err != nil {
		return err
	}
	if got, ok := ownerOf(fi); !fi.IsDir() || !ok || got != uid {
		return apperr.New(apperr.FSChanged, "the folder being built was replaced")
	}
	return nil
}

// removePart removes what a failed run made at p. A link or a file goes
// alone, never what it points to. A folder is emptied only of the names this
// run made (rels, parents before children), and only while it is still the
// folder this run made: it is never swept with RemoveAll, which would delete
// whatever stands under that name now.
func removePart(sc *sftp.Client, p string, uid uint32, rels []string) error {
	fi, err := sc.Lstat(p)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !fi.IsDir():
		return sc.Remove(p)
	}
	if got, ok := ownerOf(fi); !ok || got != uid {
		return apperr.New(apperr.FSChanged, "left a folder that is no longer the one this run made")
	}
	for i := len(rels) - 1; i >= 0; i-- {
		if err := sc.Remove(path.Join(p, rels[i])); err != nil && !errors.Is(err, os.ErrNotExist) {
			continue // the folder removal below reports what is left
		}
	}
	return sc.Remove(p)
}

// dirMode is a folder inside the part folder and the mode it should end with.
type dirMode struct {
	rel  string
	mode iofs.FileMode
}

// setModes gives the folders their modes while they are still under the part
// name, deepest first (dirs come parents before children), so that a folder
// without search permission is never entered. Nothing is done unless the part
// folder is still the one this run made; a chmod that fails is only reported
// to warn.
func setModes(sc *sftp.Client, tmp string, uid uint32, top iofs.FileMode, dirs []dirMode, warn func(error)) error {
	if err := stillOurs(sc, tmp, uid); err != nil {
		return err
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := sc.Chmod(path.Join(tmp, dirs[i].rel), dirs[i].mode.Perm()); err != nil {
			warn(err)
		}
	}
	if err := sc.Chmod(tmp, top.Perm()); err != nil {
		warn(err)
	}
	return nil
}

// sameFile checks a file just opened against what the walk saw of it. The
// path is opened after the walk, and anyone who can write the folder can swap
// a link in between, so that the copy reads another file (a root-only
// secret) to a place they can read. The opened file must still be a regular
// file with the same owner and permission bits; its size and times may
// differ, since a log keeps growing.
func sameFile(want os.FileInfo, got os.FileInfo) error {
	if !got.Mode().IsRegular() || got.Mode().Perm() != want.Mode().Perm() {
		return apperr.New(apperr.FSChanged, "the file changed while it was being copied")
	}
	w, wok := want.Sys().(*sftp.FileStat)
	g, gok := got.Sys().(*sftp.FileStat)
	if wok && gok && (w.UID != g.UID || w.GID != g.GID) {
		return apperr.New(apperr.FSChanged, "the file changed while it was being copied")
	}
	return nil
}

// verifyPlaced checks that p, looked at without following a link, is still
// the file that was written: a regular file of the size, owner and group of
// the handle that wrote it. A rename by path cannot be pinned to the file
// renamed, so someone who can rename in the folder may have put something
// else at the name by now. Nothing at the name is fine: a folder a program
// empties as files arrive (a drop or hot folder) takes the file at once, and
// then nothing else stands there either.
func verifyPlaced(sc *sftp.Client, p string, want os.FileInfo) error {
	got, err := sc.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	changed := apperr.New(apperr.FSReplaced, "the file was replaced while it was being put in place")
	if !got.Mode().IsRegular() || got.Size() != want.Size() {
		return changed
	}
	w, wok := want.Sys().(*sftp.FileStat)
	g, gok := got.Sys().(*sftp.FileStat)
	if wok && gok && (w.UID != g.UID || w.GID != g.GID) {
		return changed
	}
	return nil
}

// countingReader feeds an upload. Size lets sftp.File.ReadFrom send
// packets concurrently, which is several times faster on high latency.
type countingReader struct {
	r    io.Reader
	size int64
	m    *meter
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if merr := c.m.add(n); merr != nil {
		return n, merr
	}
	return n, err
}

func (c *countingReader) Size() int64 { return c.size }

// countingWriter receives a download.
type countingWriter struct {
	w io.Writer
	m *meter
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if merr := c.m.add(n); merr != nil {
		return n, merr
	}
	return n, err
}

// numbered returns name with " (n)" before its extension, keeping double
// extensions like .tar.gz together: "a.txt" → "a (1).txt".
func numbered(name string, n int) string {
	ext := extension(name)
	return fmt.Sprintf("%s (%d)%s", name[:len(name)-len(ext)], n, ext)
}

func extension(name string) string {
	lower := strings.ToLower(name)
	for _, double := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst"} {
		if strings.HasSuffix(lower, double) && len(name) > len(double) {
			return name[len(name)-len(double):]
		}
	}
	ext := path.Ext(name)
	if ext == name { // ".bashrc" is a name, not an extension
		return ""
	}
	return ext
}

// freeName returns name, or the first numbered variant for which exists
// reports false.
func freeName(name string, exists func(string) (bool, error)) (string, error) {
	for n := 0; n < 1000; n++ {
		candidate := name
		if n > 0 {
			candidate = numbered(name, n)
		}
		taken, err := exists(candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", apperr.New(apperr.FSExists, "no free name left")
}

// safePathName rejects names that could step outside the folder they are
// written to. Server names are untrusted.
func safePathName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return unsafeName(name)
	}
	return nil
}

// safeName is safePathName for a name a download writes and shows on this
// computer: it also rejects a bidi control, which can make a name read as
// another ("exe.txt" for one ending in .exe).
func safeName(name string) error {
	if err := safePathName(name); err != nil {
		return err
	}
	if strings.IndexFunc(name, isBidiControl) >= 0 {
		return unsafeName(name)
	}
	return nil
}

// unsafeName says which name was refused, quoted so a control in it shows.
func unsafeName(name string) error {
	return apperr.New(apperr.InvalidInput, fmt.Sprintf("unsafe file name %q", name))
}

// isBidiControl is an embedding, override or isolate: U+202A–U+202E and
// U+2066–U+2069.
func isBidiControl(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

// mapErr turns local and SFTP errors into codes the frontend understands.
func mapErr(op string, err error) error {
	var ae *apperr.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ae):
		return ae
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, os.ErrNotExist):
		return apperr.Wrap(apperr.NotFound, op+": no such file or directory", err)
	case errors.Is(err, os.ErrPermission):
		return apperr.Wrap(apperr.FSPermissionDenied, op+": permission denied", err)
	case errors.Is(err, os.ErrExist):
		return apperr.Wrap(apperr.FSExists, op+": already exists", err)
	case errors.Is(err, sftp.ErrSSHFxConnectionLost), errors.Is(err, sftp.ErrSSHFxNoConnection):
		return apperr.Wrap(apperr.ConnNotConnected, op+": connection lost", err)
	}
	return apperr.Wrap(apperr.Internal, op+" failed", err)
}
