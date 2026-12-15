package fs

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path"

	"davish/internal/apperr"
)

// WriteNew writes the new file p on the server from what fill writes, for
// its owner only (0600). It never replaces anything: the data goes to a
// part file made with O_EXCL beside p, renamed to p only once complete by a
// rename that refuses an existing p. On any failure the part file is
// removed and p is untouched.
func (s *Service) WriteNew(ctx context.Context, serverID, p string, fill func(io.Writer) error) (err error) {
	if err := CheckPath(p); err != nil {
		return err
	}
	if p == "/" {
		return apperr.New(apperr.InvalidInput, "cannot write this path")
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return err
	}
	if err := mustNotExist(sc, p); err != nil {
		return err
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return apperr.Wrap(apperr.Internal, "cannot name the part file", err)
	}
	tmp := path.Join(path.Dir(p), "."+path.Base(p)+".davish-part-"+hex.EncodeToString(b[:]))
	// O_EXCL: never write through a link someone planted at this name.
	f, err := sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return mapErr("create", err)
	}
	done := false
	defer func() {
		if !done {
			f.Close()      //nolint:errcheck,gosec // failed anyway
			sc.Remove(tmp) //nolint:errcheck,gosec // best effort cleanup of our own part file
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return mapErr("chmod", err)
	}
	bw := bufio.NewWriterSize(f, 1<<16)
	if err := fill(bw); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return mapErr("write", err)
	}
	if err := f.Close(); err != nil {
		return mapErr("write", err)
	}
	if err := sc.Rename(tmp, p); err != nil { // refuses to overwrite
		sc.Remove(tmp) //nolint:errcheck,gosec // best effort cleanup of our own part file
		done = true
		if _, serr := sc.Lstat(p); serr == nil {
			return apperr.New(apperr.FSExists, "path already exists")
		}
		return mapErr("rename", err)
	}
	done = true
	return nil
}
