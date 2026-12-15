package fs

import (
	"context"
	"path"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// writableCommand asks the server whether Save can replace p: the file and
// its folder must be writable (the new version is written next to it and
// renamed over it), and the file must be ours, or we must be root, or the
// file's owner would change. test(1) asks the kernel, so ACLs and root
// count as they should.
func writableCommand(p string) string {
	return shellx.Cmd("test", "-w", p).String() +
		" && " + shellx.Cmd("test", "-w", path.Dir(p)).String() +
		" && { " + shellx.Cmd("test", "-O", p).String() + ` || test "$(id -u)" = 0; }`
}

// Access tells the Editor whether it may save a file, and what to type
// in a terminal to edit it as root otherwise.
type Access struct {
	Writable bool `json:"writable"`
	// SudoEdit is the command to prefill in a terminal; the user presses
	// Enter and types the sudo password there (.claude/docs/SECURITY.md).
	SudoEdit string `json:"sudoEdit"`
}

// Access reports whether Save could replace the file at p.
func (s *Service) Access(ctx context.Context, serverID, p string) (Access, error) {
	if err := CheckPath(p); err != nil {
		return Access{}, err
	}
	if s.sftpOnly(serverID) {
		return s.accessOverSFTP(serverID, p)
	}
	ok, err := s.writable(ctx, serverID, p)
	if err != nil {
		return Access{}, err
	}
	return Access{Writable: ok, SudoEdit: shellx.Cmd("sudoedit", "--", p).String()}, nil
}

// accessOverSFTP decides from the mode bits, without a shell. SFTP does not
// say whether this login is the owner, so a write bit means the editor may
// try; a save that the server refuses still fails then. There is no sudo.
func (s *Service) accessOverSFTP(serverID, p string) (Access, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Access{}, err
	}
	// Stat, not Lstat: a symlink's own mode is usually 0777, so Lstat would
	// call every link writable. The editor cares about the file it would save.
	fi, err := sc.Stat(p)
	if err != nil {
		return Access{}, mapErr("access", err)
	}
	if fi.IsDir() {
		return Access{}, apperr.New(apperr.InvalidInput, "path is a directory")
	}
	return Access{Writable: fi.Mode().Perm()&0o222 != 0}, nil
}

func (s *Service) writable(ctx context.Context, serverID, p string) (bool, error) {
	res, err := s.run.RunLine(ctx, serverID, "editor", writableCommand(p))
	if err != nil {
		return false, err
	}
	// Any failure of test(1) means no; there is nothing else in the line.
	return res.Exit == 0, nil
}
