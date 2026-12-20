package fs

import (
	"context"
	"path"
	"strings"

	"davish/internal/apperr"
)

// MovePlan is what the move dialog shows before anything moves.
type MovePlan struct {
	// Dest is the folder's real path, where the items will be.
	Dest string `json:"dest"`
	// Conflicts are the names already in Dest; while any is left, Move
	// refuses and nothing moves.
	Conflicts []string `json:"conflicts"`
}

// PlanMove checks that paths, all in one folder, can move into dest: dest
// is a folder no one but root and the login can rename things in, it is not
// where they are, and no folder goes into itself. Names already in dest are
// listed, not replaced.
func (s *Service) PlanMove(_ context.Context, serverID string, paths []string, dest string) (MovePlan, error) {
	from, names, err := sameFolder(paths)
	if err != nil {
		return MovePlan{}, err
	}
	if err := CheckPath(dest); err != nil {
		return MovePlan{}, err
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return MovePlan{}, err
	}
	// Into a folder another user could change, a name could be swapped
	// for a link and the files sent somewhere else.
	at, err := TrustedDir(sc, dest)
	if err != nil {
		return MovePlan{}, err
	}
	realFrom, err := sc.RealPath(from)
	if err != nil {
		return MovePlan{}, mapErr("move", err)
	}
	if path.Clean(realFrom) == at {
		return MovePlan{}, apperr.New(apperr.InvalidInput, "the items are already in that folder")
	}
	plan := MovePlan{Dest: at, Conflicts: []string{}}
	for _, name := range names {
		src := path.Join(realFrom, name)
		if _, err := sc.Lstat(path.Join(from, name)); err != nil {
			return MovePlan{}, mapErr("move", err)
		}
		if at == src || strings.HasPrefix(at, src+"/") {
			return MovePlan{}, apperr.New(apperr.InvalidInput, "a folder cannot go into itself")
		}
		switch err := mustNotExist(sc, path.Join(at, name)); {
		case codeOf(err) == apperr.FSExists:
			plan.Conflicts = append(plan.Conflicts, name)
		case err != nil:
			return MovePlan{}, err
		}
	}
	return plan, nil
}

// Move puts paths into dest, one at a time, in the order given, never over
// an existing name. It checks again first and moves nothing while a name
// is taken in dest. A failure stops the rest; what moved before stays moved.
func (s *Service) Move(ctx context.Context, serverID string, paths []string, dest string) error {
	plan, err := s.PlanMove(ctx, serverID, paths, dest)
	if err != nil {
		return err
	}
	if len(plan.Conflicts) > 0 {
		return apperr.New(apperr.FSExists, "a name is already in that folder: "+plan.Conflicts[0])
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return err
	}
	s.log.Info("move", "server", serverID, "app", "files", "op", "move", "items", len(paths))
	for _, p := range paths {
		to := path.Join(plan.Dest, path.Base(p))
		if err := mustNotExist(sc, to); err != nil {
			return err
		}
		// Plain SFTP rename refuses to overwrite, unlike posix-rename.
		if err := sc.Rename(p, to); err != nil {
			return mapErr("move", err)
		}
	}
	return nil
}
