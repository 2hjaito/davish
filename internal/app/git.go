package app

import "davish/internal/git"

// GitFind lists the repositories in the usual folders and in extra.
func (a *App) GitFind(serverID string, extra []string) ([]git.Repo, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.git.Find(a.ctx, serverID, extra)
}

// GitStatus reads the branch, last commit and changed files of a repository.
func (a *App) GitStatus(serverID, dir string) (git.Status, error) {
	if err := a.lock.Check(); err != nil {
		return git.Status{}, err
	}
	return a.git.Status(a.ctx, serverID, dir)
}

// GitLog lists a page of commits from HEAD.
func (a *App) GitLog(serverID, dir string, skip int) ([]git.Commit, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.git.Log(a.ctx, serverID, dir, skip)
}

// GitDiff shows the changes of a commit or of one changed file.
func (a *App) GitDiff(serverID string, req git.DiffRequest) (git.Diff, error) {
	if err := a.lock.Check(); err != nil {
		return git.Diff{}, err
	}
	return a.git.Diff(a.ctx, serverID, req)
}

// GitBranches lists the branches a repository can switch to.
func (a *App) GitBranches(serverID, dir string) ([]git.Branch, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.git.Branches(a.ctx, serverID, dir)
}

// GitPlan is the exact command of fetch, pull or switch, to confirm.
func (a *App) GitPlan(serverID, dir, op, branch string) (git.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return git.Plan{}, err
	}
	return a.git.Plan(a.ctx, serverID, dir, op, branch)
}

// GitRun runs a confirmed fetch, pull or switch.
func (a *App) GitRun(serverID, dir, op, branch, command string) (git.Result, error) {
	if err := a.lock.Check(); err != nil {
		return git.Result{}, err
	}
	return a.git.Run(a.change(), serverID, dir, op, branch, command)
}

// GitPlanClone builds the clone line for a terminal; an empty folder only
// reads the URL.
func (a *App) GitPlanClone(spec git.CloneSpec) (git.ClonePlan, error) {
	return git.PlanClone(spec)
}

// GitInitCommand is the line that makes a folder a repository, with a
// remote when url is given.
func (a *App) GitInitCommand(dir, remote, url string) (string, error) {
	return git.InitCommand(dir, remote, url)
}

// GitRemoteCommand sets or adds a remote in a repository.
func (a *App) GitRemoteCommand(dir, remote, url string) (string, error) {
	return git.RemoteCommand(dir, remote, url)
}

// GitDeployInfo looks at a repository and what runs it, for the steps
// a deploy can be made of.
func (a *App) GitDeployInfo(serverID, dir string) (git.DeployInfo, error) {
	if err := a.lock.Check(); err != nil {
		return git.DeployInfo{}, err
	}
	return a.git.DeployInfo(a.ctx, serverID, dir)
}

// GitDeployLine joins a deploy recipe's steps into one line for a
// terminal, stopping at the first that fails, with progress marks.
func (a *App) GitDeployLine(dir string, steps []git.Step) (git.Deploy, error) {
	return git.DeployLine(dir, steps)
}

// GitIdentity reads who the session is on the server and which code hosts
// accept its SSH keys.
func (a *App) GitIdentity(serverID string) (git.Identity, error) {
	if err := a.lock.Check(); err != nil {
		return git.Identity{}, err
	}
	return a.git.Identity(a.ctx, serverID)
}

// GitClone runs a clone the server can do without a prompt.
func (a *App) GitClone(serverID string, spec git.CloneSpec) (git.Result, error) {
	if err := a.lock.Check(); err != nil {
		return git.Result{}, err
	}
	return a.git.Clone(a.change(), serverID, spec)
}

// GitHostLogin asks one code host which account the server's SSH keys
// sign in as.
func (a *App) GitHostLogin(serverID, host string) (git.HostLogin, error) {
	if err := a.lock.Check(); err != nil {
		return git.HostLogin{}, err
	}
	return a.git.HostLogin(a.ctx, serverID, host)
}
