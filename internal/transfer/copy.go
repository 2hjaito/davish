package transfer

import (
	"context"
	"io"
	iofs "io/fs"
	"os"
	"path"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/fs"
	"davish/internal/platform"
)

// copyBuffer is how much a server-to-server copy holds in memory at once.
const copyBuffer = 256 << 10

// Copy starts one job per path, copying it from fromServer into dir on
// toServer. A name already taken in dir gets the next free "name (n)":
// nothing is ever replaced, so nothing needs confirming.
func (s *Service) Copy(_ context.Context, fromServer string, paths []string, toServer, dir string) ([]Job, error) {
	if err := fs.CheckPath(dir); err != nil {
		return nil, err
	}
	src, err := s.conns.SFTP(fromServer)
	if err != nil {
		return nil, err
	}
	dst, err := s.conns.SFTP(toServer)
	if err != nil {
		return nil, err
	}
	if fi, err := dst.Stat(dir); err != nil || !fi.IsDir() {
		return nil, apperr.New(apperr.NotFound, "the destination folder does not exist")
	}
	jobs := make([]Job, 0, len(paths))
	for _, p := range paths {
		job, run, err := s.copyJob(src, dst, fromServer, toServer, p, dir)
		if err != nil {
			return jobs, err
		}
		s.start(job, run) //nolint:contextcheck // a job outlives the call that starts it
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func (s *Service) copyJob(src, dst *sftp.Client, fromServer, toServer, p, dir string) (Job, func(context.Context, *meter) error, error) {
	if err := fs.CheckPath(p); err != nil || p == "/" {
		return Job{}, nil, apperr.New(apperr.InvalidInput, "cannot copy this path")
	}
	// Copying a folder into itself on the same server would never end.
	if fromServer == toServer && (dir == p || len(dir) > len(p) && dir[:len(p)+1] == p+"/") {
		return Job{}, nil, apperr.New(apperr.InvalidInput, "cannot copy a folder into itself")
	}
	fi, err := src.Lstat(p)
	if err != nil {
		return Job{}, nil, mapErr("copy", err)
	}
	if !fi.IsDir() && !fi.Mode().IsRegular() {
		return Job{}, nil, apperr.New(apperr.InvalidInput, "only files and folders can be copied")
	}
	// No name is shown or written on this computer: a bidi control in one
	// is the servers' business; leaving the folder is not.
	name := path.Base(p)
	if err := safePathName(name); err != nil {
		return Job{}, nil, err
	}
	name, err = freeName(name, remoteExists(dst, dir))
	if err != nil {
		return Job{}, nil, err
	}
	id, err := newID()
	if err != nil {
		return Job{}, nil, err
	}
	job := Job{
		ID: id, Kind: KindCopy, ServerID: toServer, FromServerID: fromServer,
		Name: name, Src: p, Dst: path.Join(dir, name), Dir: fi.IsDir(),
	}
	run := func(ctx context.Context, m *meter) error {
		if fi.IsDir() {
			return mapErr("copy", s.copyDir(ctx, src, dst, p, dir, name, m))
		}
		m.setTotal(fi.Size())
		return mapErr("copy", copyFileInto(ctx, src, dst, p, fi, dir, name, m))
	}
	return job, run, nil
}

// copyFileInto writes the file next to its target and renames it into
// place, refusing to overwrite.
func copyFileInto(ctx context.Context, src, dst *sftp.Client, from string, fi os.FileInfo, dir, name string, m *meter) error {
	part, err := newPart(name)
	if err != nil {
		return err
	}
	tmp := path.Join(dir, part)
	final := path.Join(dir, name)
	put, err := copyFile(ctx, src, dst, from, tmp, fi, m, true)
	if err == nil {
		err = dst.Rename(tmp, final) // refuses to overwrite
	}
	if err == nil {
		err = verifyPlaced(dst, final, put)
	}
	if err != nil {
		dst.Remove(tmp) //nolint:errcheck,gosec // best effort cleanup
	}
	return err
}

// copyFile streams one file between servers to a path that must not exist.
// want is what was seen of the file before: the file opened must still match.
// With stat it returns what the written file looked like just before it was
// closed (one more round trip), for a caller that checks the file after
// renaming it.
func copyFile(ctx context.Context, src, dst *sftp.Client, from, to string, want os.FileInfo, m *meter, stat bool) (os.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	in, err := src.Open(from)
	if err != nil {
		return nil, err
	}
	defer in.Close() //nolint:errcheck // read only
	// What is open now, not what the path names now: a link swapped in after
	// the walk would be followed by Open.
	got, err := in.Stat()
	if err != nil {
		return nil, err
	}
	if err := sameFile(want, got); err != nil {
		return nil, err
	}
	// O_EXCL: never write through a link someone planted at this name.
	out, err := dst.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return nil, err
	}
	_, err = io.CopyBuffer(out, &countingReader{r: in, size: want.Size(), m: m}, make([]byte, copyBuffer))
	if err == nil {
		// On the open file, not by path: the name could be a link by now.
		err = out.Chmod(want.Mode().Perm())
	}
	var fi os.FileInfo
	if err == nil && stat {
		fi, err = out.Stat()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return fi, err
}

// copyDir builds the folder under a hidden name on the destination and
// renames it into place at the end, so a canceled copy leaves nothing.
func (s *Service) copyDir(ctx context.Context, src, dst *sftp.Client, from, dir, name string, m *meter) error {
	// Build folders only where no other user can rename things on the way,
	// and only under the real path that was checked: every folder of it is
	// a real folder no one else can change, so no step below, all by path,
	// can be sent elsewhere.
	at, err := fs.TrustedDir(dst, dir)
	if err != nil {
		return err
	}
	entries, total, err := walkRemote(ctx, src, from, safePathName)
	if err != nil {
		return err
	}
	m.setTotal(total)

	part, err := newPart(name)
	if err != nil {
		return err
	}
	tmp := path.Join(at, part)
	uid, err := makePart(dst, tmp, !platform.WindowsPath(at))
	if err != nil {
		return err
	}
	rels := make([]string, len(entries))
	var dirs []dirMode
	for i, e := range entries {
		rels[i] = e.rel
		if e.mode.IsDir() {
			dirs = append(dirs, dirMode{e.rel, e.mode})
		}
	}
	err = s.fillCopy(ctx, src, dst, from, tmp, entries, m)
	if err == nil {
		// Modes last: a read-only folder could not have been filled. They are
		// set under the part name, before the rename, never by the final path.
		top := iofs.FileMode(0o755)
		if fi, serr := src.Stat(from); serr == nil {
			top = fi.Mode()
		}
		err = setModes(dst, tmp, uid, top, dirs, func(e error) {
			s.log.Warn("copy chmod failed", "app", "transfer", "op", "copy", "err", e)
		})
	}
	if err == nil {
		err = dst.Rename(tmp, path.Join(at, name)) // refuses to overwrite
	}
	if err != nil {
		if rerr := removePart(dst, tmp, uid, rels); rerr != nil {
			s.log.Warn("copy cleanup failed", "app", "transfer", "op", "copy", "err", rerr)
		}
	}
	return err
}

func (s *Service) fillCopy(ctx context.Context, src, dst *sftp.Client, from, tmp string, entries []remoteEntry, m *meter) error {
	var links []remoteEntry
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		to := path.Join(tmp, e.rel)
		switch {
		case e.mode.IsDir():
			if err := dst.Mkdir(to); err != nil {
				return err
			}
		case e.mode.IsRegular():
			if _, err := copyFile(ctx, src, dst, path.Join(from, e.rel), to, e.info, m, false); err != nil {
				return err
			}
		case e.mode&iofs.ModeSymlink != 0:
			links = append(links, e)
		default:
			s.log.Info("copy skips special file", "app", "transfer", "op", "copy")
		}
	}
	// Links last, so nothing is ever written through one.
	for _, e := range links {
		target, err := src.ReadLink(path.Join(from, e.rel))
		if err != nil {
			return err
		}
		if err := dst.Symlink(target, path.Join(tmp, e.rel)); err != nil {
			return err
		}
	}
	return nil
}
