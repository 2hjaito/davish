package fs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"time"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
)

// tmpName is the sibling a write goes to before it replaces the file.
func tmpName(p string) string {
	return path.Join(path.Dir(p), "."+path.Base(p)+".davish-tmp")
}

// Write replaces the file at p with data atomically: the data goes to a
// temporary sibling that is then renamed over p, so readers never see a
// half-written file. An existing file keeps its mode and owner, and a link
// keeps pointing at the file it pointed to. Asking the user before
// overwriting is the caller's job.
func (s *Service) Write(ctx context.Context, serverID, p string, data []byte) (Entry, error) {
	if err := CheckPath(p); err != nil {
		return Entry{}, err
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Entry{}, err
	}
	target, orig, err := writeTarget(sc, p)
	if err != nil {
		return Entry{}, err
	}

	tmp := tmpName(target)
	written, err := writeTemp(ctx, sc, tmp, data, orig)
	if err != nil {
		sc.Remove(tmp) //nolint:errcheck,gosec // best effort cleanup
		return Entry{}, err
	}
	if err := sc.PosixRename(tmp, target); err != nil {
		sc.Remove(tmp) //nolint:errcheck,gosec // best effort cleanup
		return Entry{}, mapErr("write", err)
	}
	if err := verifyWritten(sc, target, written); err != nil {
		return Entry{}, err
	}
	return stat(sc, target)
}

// writeTarget resolves links and returns the path to replace and its
// current attributes, nil when the file does not exist yet.
//
// A link is followed only when it is root's, or belongs to the user who owns
// what it points to. Anyone who can write the folder can plant a link, and a
// save through it would replace a file of the person saving (root, often)
// with the editor's text: a link by another user to a file that is not theirs
// is refused, as the kernel's protected_symlinks does.
func writeTarget(sc *sftp.Client, p string) (string, *sftp.FileStat, error) {
	target := p
	if fi, err := sc.Lstat(p); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if target, err = sc.RealPath(p); err != nil {
			return "", nil, mapErr("write", err)
		}
		if err := checkLinkOwner(sc, fi, target); err != nil {
			return "", nil, err
		}
	}
	fi, err := sc.Stat(target)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return target, nil, nil
	case err != nil:
		return "", nil, mapErr("write", err)
	case fi.IsDir():
		return "", nil, apperr.New(apperr.InvalidInput, "path is a directory")
	}
	st, ok := fileStat(fi)
	if !ok {
		return "", nil, apperr.New(apperr.Internal, "server sent no file attributes")
	}
	return target, st, nil
}

// checkLinkOwner refuses a link that points to a file whose owner is not the
// link's, unless root made the link.
func checkLinkOwner(sc *sftp.Client, link os.FileInfo, target string) error {
	refuse := apperr.New(apperr.FSPermissionDenied, "this is a link made by another user to a file that is not theirs, so it is not written through")
	ls, ok := fileStat(link)
	if !ok {
		return refuse
	}
	if ls.UID == 0 {
		return nil
	}
	ti, err := sc.Stat(target)
	if err != nil {
		// A link to nothing: writing would create the file where the link
		// points, which is the link owner's choice, not the saver's.
		return refuse
	}
	if ts, ok := fileStat(ti); !ok || !linkAllowed(ls.UID, ts.UID) {
		return refuse
	}
	return nil
}

// linkAllowed is the rule: a link is followed when root made it, or when
// its owner owns what it points to.
func linkAllowed(linkUID, targetUID uint32) bool {
	return linkUID == 0 || linkUID == targetUID
}

// writeTemp writes data to tmp and gives it orig's owner and mode.
// It returns what the open file looked like just before it was closed.
func writeTemp(ctx context.Context, sc *sftp.Client, tmp string, data []byte, orig *sftp.FileStat) (os.FileInfo, error) {
	// A leftover from an interrupted write is ours to replace. O_EXCL then
	// makes sure we never write through a link someone planted there.
	if err := sc.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, mapErr("write", err)
	}
	f, err := sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return nil, mapErr("write", err)
	}
	_, err = io.Copy(f, ctxReader{ctx, bytes.NewReader(data)})
	if err == nil && orig != nil {
		// Owner and mode on the open file, not by path: tmp could be swapped
		// for a link between creating it and this, and a chown by path would
		// hand the file it points to over to someone else.
		err = keepOwnerAndMode(f, orig)
	}
	var fi os.FileInfo
	if err == nil {
		fi, err = f.Stat()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, mapErr("write", err)
	}
	return fi, nil
}

// verifyWritten checks that target, looked at without following a link, is
// still the file that was written: a regular file of the size, owner and
// group of the handle that wrote it. A rename by path cannot be pinned to
// the file renamed, so something else may have been put at the name since.
func verifyWritten(sc *sftp.Client, target string, want os.FileInfo) error {
	got, err := sc.Lstat(target)
	if err != nil {
		return mapErr("write", err)
	}
	changed := apperr.New(apperr.FSReplaced, "the file was replaced while it was being saved")
	if !got.Mode().IsRegular() || got.Size() != want.Size() {
		return changed
	}
	w, wok := fileStat(want)
	g, gok := fileStat(got)
	if wok && gok && (w.UID != g.UID || w.GID != g.GID) {
		return changed
	}
	return nil
}

// keepOwnerAndMode gives the open file orig's owner and mode.
func keepOwnerAndMode(f *sftp.File, orig *sftp.FileStat) error {
	// Owner first: chown clears setuid and setgid.
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if st, ok := fileStat(fi); !ok || st.UID != orig.UID || st.GID != orig.GID {
		if err := f.Chown(int(orig.UID), int(orig.GID)); err != nil {
			// Writing anyway would hand the file to us; refuse instead.
			return apperr.Wrap(apperr.FSPermissionDenied, "cannot keep the file's owner", err)
		}
	}
	return f.Chmod(fileMode(orig.Mode))
}

// fileMode converts POSIX permission bits to what sftp.Chmod expects.
func fileMode(mode uint32) os.FileMode {
	m := os.FileMode(mode & 0o777)
	if mode&sISUID != 0 {
		m |= os.ModeSetuid
	}
	if mode&sISGID != 0 {
		m |= os.ModeSetgid
	}
	if mode&sISVTX != 0 {
		m |= os.ModeSticky
	}
	return m
}

// SaveOptions tunes Save.
type SaveOptions struct {
	// Backup keeps a copy of the current file as <name>.bak-<UTC time>
	// next to it before replacing it.
	Backup bool `json:"backup"`
	// Expect, when set, is the file as the editor read it. If the server
	// copy no longer matches (someone else saved it, or it was deleted),
	// Save fails with FS_CHANGED and writes nothing. (FS_REPLACED is
	// different: the file was written, and the name was found replaced
	// afterwards.)
	Expect *Expect `json:"expect,omitempty"`
}

// Expect identifies a version of a file. SFTP times have one-second
// precision, so the size is compared too.
type Expect struct {
	ModTime int64 `json:"modTime"`
	Size    int64 `json:"size"`
}

// SaveResult is the saved file, and the backup made, if any.
type SaveResult struct {
	Entry  Entry  `json:"entry"`
	Backup string `json:"backup,omitempty"`
}

// Save writes data to p like Write, first keeping a backup when asked and
// the file exists. The backup never replaces an earlier one.
func (s *Service) Save(ctx context.Context, serverID, p string, data []byte, opts SaveOptions) (SaveResult, error) {
	if err := CheckPath(p); err != nil {
		return SaveResult{}, err
	}
	var res SaveResult
	if opts.Backup || opts.Expect != nil {
		sc, err := s.conns.SFTP(serverID)
		if err != nil {
			return SaveResult{}, err
		}
		target, orig, err := writeTarget(sc, p)
		if err != nil {
			return SaveResult{}, err
		}
		if e := opts.Expect; e != nil && (orig == nil || int64(orig.Mtime) != e.ModTime || int64(orig.Size) != e.Size) { //nolint:gosec // sizes and times fit int64
			return SaveResult{}, apperr.New(apperr.FSChanged, "the file changed on the server since it was opened")
		}
		if opts.Backup && orig != nil {
			if res.Backup, err = backup(ctx, sc, target, time.Now()); err != nil {
				return SaveResult{}, err
			}
		}
	}
	e, err := s.Write(ctx, serverID, p, data)
	if err != nil {
		return SaveResult{}, err
	}
	res.Entry = e
	return res, nil
}

// backupName is "<name>.bak-20261027T081000Z" next to p.
func backupName(p string, at time.Time) string {
	return p + ".bak-" + at.UTC().Format("20060102T150405Z")
}

// backup copies p to its backup name, keeping its mode, and its times only
// in a folder where no one but root and the login can rename things on the
// way (times can be set only by path). It returns the backup's path. Two
// saves in the same second get "-2", "-3"…
func backup(ctx context.Context, sc *sftp.Client, p string, at time.Time) (string, error) {
	src, err := sc.Open(p)
	if err != nil {
		return "", mapErr("backup", err)
	}
	defer src.Close() //nolint:errcheck // read only
	fi, err := src.Stat()
	if err != nil {
		return "", mapErr("backup", err)
	}

	base := backupName(p, at)
	var dst *sftp.File
	name := base
	for n := 2; ; n++ {
		dst, err = sc.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if err == nil {
			break
		}
		if _, serr := sc.Lstat(name); serr != nil || n > 100 {
			return "", mapErr("backup", err) // not a name clash: permission and the like
		}
		name = base + "-" + strconv.Itoa(n)
	}
	// Closed to everyone else before any content goes in: a new file gets the
	// server's default mode, and this one may hold what only its owner reads.
	err = dst.Chmod(0o600)
	if err == nil {
		_, err = io.Copy(dst, ctxReader{ctx, src})
	}
	if err == nil {
		// On the open file, not by name: the name is easy to guess, and a link
		// put there after the file was made would take the mode instead.
		err = dst.Chmod(fi.Mode().Perm())
	}
	var made os.FileInfo
	if err == nil {
		made, err = dst.Stat()
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	// Times can only be set by path, so only where no one else can rename
	// things on the way, and by the real path that was checked.
	if err == nil {
		err = keepBackupTimes(sc, name, made, fi.ModTime())
	}
	if err != nil {
		sc.Remove(name) //nolint:errcheck,gosec // best effort cleanup
		return "", mapErr("backup", err)
	}
	return name, nil
}

// keepBackupTimes gives the backup at name the times at, when no one but root
// and the login can rename things in its folder or on the way to it, and
// does nothing otherwise. The login is the owner of the backup just made
// through this session (made, read through its handle).
func keepBackupTimes(sc *sftp.Client, name string, made os.FileInfo, at time.Time) error {
	st, ok := fileStat(made)
	if !ok {
		return nil
	}
	dir, err := trustedDir(sc, path.Dir(name), func(string) (uint32, error) { return st.UID, nil })
	if err != nil {
		// A folder others can change, or one that cannot be checked: the
		// backup keeps its own times.
		return nil
	}
	return setBackupTimes(sc, path.Join(dir, path.Base(name)), made, at)
}

// setBackupTimes gives the backup the times of the original. SFTP can set
// times only by path, so the name is first looked at without following a link,
// and left alone unless it is still the file just made. Times are the only
// thing that path could still change, and never a mode or an owner.
func setBackupTimes(sc *sftp.Client, name string, made os.FileInfo, at time.Time) error {
	now, err := sc.Lstat(name)
	if err != nil {
		return err
	}
	if !now.Mode().IsRegular() || now.Size() != made.Size() {
		return apperr.New(apperr.FSChanged, "the backup was replaced while it was being made")
	}
	if a, aok := made.Sys().(*sftp.FileStat); aok {
		if b, bok := now.Sys().(*sftp.FileStat); bok && (a.UID != b.UID || a.GID != b.GID) {
			return apperr.New(apperr.FSChanged, "the backup was replaced while it was being made")
		}
	}
	return sc.Chtimes(name, at, at)
}
