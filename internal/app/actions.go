package app

import (
	"net"
	"strconv"

	"davish/internal/git"
)

// GitActionsPlan makes a fresh key and the workflow for deploying dir from
// GitHub Actions on a push to branch (ADR 0012). The runner reaches the
// server as Davish does, checked against the host key Davish pinned.
func (a *App) GitActionsPlan(serverID, dir, branch string, steps []git.Step) (git.ActionsPlan, error) {
	if err := a.lock.Check(); err != nil {
		return git.ActionsPlan{}, err
	}
	srv, err := a.store.Server(a.ctx, serverID)
	if err != nil {
		return git.ActionsPlan{}, err
	}
	known, err := a.hostKeys.KnownLines(net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port)))
	if err != nil {
		return git.ActionsPlan{}, err
	}
	return a.git.PlanActions(a.ctx, serverID, dir, branch, steps, srv.Host, srv.Port, srv.User, known)
}

// GitActionsAddKey adds the plan's key line to the deploy user's
// authorized_keys, after the person saw the command.
func (a *App) GitActionsAddKey(serverID, line string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.git.AddActionsKey(a.ctx, serverID, line)
}

// GitActionsKeys lists the authorized_keys lines Davish added for repo.
func (a *App) GitActionsKeys(serverID, repo string) ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.git.ActionsKeys(a.ctx, serverID, repo)
}

// GitActionsRemoveKeys removes those lines if they are still the ones shown.
func (a *App) GitActionsRemoveKeys(serverID, repo string, shown []string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.git.RemoveActionsKeys(a.ctx, serverID, repo, shown)
}

// GitActionsWriteWorkflow writes the workflow into the repository on the
// server; replace is set after the person confirmed replacing one.
func (a *App) GitActionsWriteWorkflow(serverID, dir, content string, replace bool) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.git.WriteWorkflow(a.ctx, serverID, dir, content, replace)
}
