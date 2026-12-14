package fs

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// RemovePlan is what the confirmation dialog shows before a delete.
type RemovePlan struct {
	Entry
	// NonEmpty marks a directory with content; the UI then asks a second
	// time and makes the user type the name.
	NonEmpty bool `json:"nonEmpty"`
	// Command is exactly what Remove runs on the server.
	Command string `json:"command"`
	// Sudo is the same command with sudo, for a terminal when the server
	// refuses for lack of rights (.claude/docs/SECURITY.md).
	Sudo string `json:"sudo"`
}

// PlanRemove describes how p would be deleted. Remove only runs the
// command the user saw, so the plan must be shown first.
func (s *Service) PlanRemove(_ context.Context, serverID, p string) (RemovePlan, error) {
	if err := CheckPath(p); err != nil {
		return RemovePlan{}, err
	}
	if p == "/" {
		return RemovePlan{}, apperr.New(apperr.InvalidInput, "cannot remove the root directory")
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return RemovePlan{}, err
	}
	e, err := stat(sc, p)
	if err != nil {
		return RemovePlan{}, err
	}
	plan := RemovePlan{Entry: e}
	if e.Kind == KindDir {
		// A link is removed itself, never what it points to.
		children, err := sc.ReadDir(p)
		switch {
		case errors.Is(err, os.ErrPermission):
			// Unreadable, so maybe full: removed with -r, after the user
			// typed its name, as root if the server refuses.
			plan.NonEmpty = true
		case err != nil:
			return RemovePlan{}, mapErr("remove", err)
		default:
			plan.NonEmpty = len(children) > 0
		}
	}
	if s.sftpOnly(serverID) {
		// There is no shell to run rm. The line is what the dialog shows
		// and what Remove checks; it is carried out with SFTP, not exec.
		plan.Command = sftpRemoveLine(e.Kind, plan.NonEmpty, p)
		return plan, nil
	}
	cmd := removeCommand(e.Kind, plan.NonEmpty, p)
	plan.Command = cmd.String()
	plan.Sudo = shellx.Cmd("sudo", cmd.Args()...).String()
	return plan, nil
}

func removeCommand(kind string, nonEmpty bool, p string) shellx.Command {
	switch {
	case kind != KindDir:
		return shellx.Cmd("rm", "--", p)
	case nonEmpty:
		return shellx.Cmd("rm", "-r", "--", p)
	}
	return shellx.Cmd("rmdir", "--", p)
}

// Remove deletes p by running command, which must be the one PlanRemove
// returned and the user confirmed. If p changed since (a file became a
// directory, an empty directory filled up), it fails with FS_STALE so the
// user is asked again.
func (s *Service) Remove(ctx context.Context, serverID, p, command string) error {
	plan, err := s.PlanRemove(ctx, serverID, p)
	if err != nil {
		return err
	}
	if plan.Command != command {
		return apperr.New(apperr.FSStale, "path changed since the delete was confirmed")
	}
	s.log.Info("remove", "server", serverID, "app", "files", "op", "remove")
	if s.sftpOnly(serverID) {
		return s.removeOverSFTP(serverID, plan)
	}
	err = s.shell(ctx, serverID, command)
	if codeOf(err) == apperr.FSPermissionDenied && s.root != nil {
		// The same confirmed command again, as root (ADR 0018).
		return s.removeAsRoot(ctx, serverID, p, command)
	}
	return err
}

// shell runs command through the audit runner and maps a failure to an
// error code from its stderr.
func (s *Service) shell(ctx context.Context, serverID, command string) error {
	res, err := s.run.RunLine(ctx, serverID, "files", command)
	if err != nil {
		return err
	}
	return exitError(res)
}

// exitError maps a failed file command to an error code from its stderr.
func exitError(res audit.Result) error {
	if res.Exit == 0 {
		return nil
	}
	if res.Exit == 127 { // the shell could not find the program
		return apperr.New(apperr.CmdMissing, "program not installed on the server")
	}
	msg := string(res.Stderr)
	switch {
	case strings.Contains(msg, "Permission denied"), strings.Contains(msg, "Operation not permitted"):
		return apperr.New(apperr.FSPermissionDenied, "permission denied")
	case strings.Contains(msg, "No such file"):
		return apperr.New(apperr.NotFound, "no such file or directory")
	}
	return apperr.New(apperr.Internal, "command failed")
}

// sftpRemoveLine is what the delete dialog shows for an SFTP-only server.
// It is not a shell command: Remove carries it out with the SFTP subsystem.
func sftpRemoveLine(kind string, nonEmpty bool, p string) string {
	q := shellx.Quote(p)
	switch {
	case kind != KindDir:
		return "sftp remove " + q
	case nonEmpty:
		return "sftp remove -r " + q
	}
	return "sftp rmdir " + q
}

// removeOverSFTP deletes plan.Path without a shell. A directory is removed
// only after its contents, and a link is removed as a name: what it points
// at is left in place.
func (s *Service) removeOverSFTP(serverID string, plan RemovePlan) error {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return err
	}
	if plan.Kind != KindDir {
		if err := sc.Remove(plan.Path); err != nil {
			return mapErr("remove", err)
		}
		return nil
	}
	if !plan.NonEmpty {
		if err := sc.RemoveDirectory(plan.Path); err != nil {
			return mapErr("remove", err)
		}
		return nil
	}
	return removeTree(sc, plan.Path)
}

// removeTree deletes dir and everything in it. Links are not followed.
func removeTree(sc *sftp.Client, dir string) error {
	return removeTreeAt(sc, dir, 0)
}

func removeTreeAt(sc *sftp.Client, dir string, depth int) error {
	if depth > 256 {
		return apperr.New(apperr.InvalidInput, "directory is too deep to delete")
	}
	infos, err := sc.ReadDir(dir)
	if err != nil {
		return mapErr("remove", err)
	}
	for _, fi := range infos {
		name := fi.Name()
		if name == "." || name == ".." {
			continue
		}
		child := path.Join(dir, name)
		if fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			if err := removeTreeAt(sc, child, depth+1); err != nil {
				return err
			}
			continue
		}
		if err := sc.Remove(child); err != nil {
			return mapErr("remove", err)
		}
	}
	if err := sc.RemoveDirectory(dir); err != nil {
		return mapErr("remove", err)
	}
	return nil
}
