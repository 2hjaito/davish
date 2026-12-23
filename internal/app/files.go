package app

import "davish/internal/fs"

// FilesHome returns the directory the Files app opens first.
func (a *App) FilesHome(serverID string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.files.Home(a.ctx, serverID)
}

// FilesList returns the entries of dir sorted by name.
func (a *App) FilesList(serverID, dir string) ([]fs.Entry, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.files.List(a.ctx, serverID, dir)
}

// FilesStat describes path without following a final link.
func (a *App) FilesStat(serverID, path string) (fs.Entry, error) {
	if err := a.lock.Check(); err != nil {
		return fs.Entry{}, err
	}
	return a.files.Stat(a.ctx, serverID, path)
}

// FilesRead returns a file's content (base64 in JSON), up to fs.MaxRead.
func (a *App) FilesRead(serverID, path string) (fs.File, error) {
	if err := a.lock.Check(); err != nil {
		return fs.File{}, err
	}
	return a.files.Read(a.ctx, serverID, path)
}

// FilesWrite replaces a file atomically, keeping its mode and owner. The
// UI must have confirmed before overwriting an existing file.
func (a *App) FilesWrite(serverID, path string, data []byte) (fs.Entry, error) {
	if err := a.lock.Check(); err != nil {
		return fs.Entry{}, err
	}
	return a.files.Write(a.change(), serverID, path, data)
}

// FilesMkdir creates a directory.
func (a *App) FilesMkdir(serverID, path string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.files.Mkdir(a.change(), serverID, path)
}

// FilesCreate makes an empty file, never replacing one.
func (a *App) FilesCreate(serverID, path string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.files.Create(a.change(), serverID, path)
}

// FilesRename moves from to to without replacing anything.
func (a *App) FilesRename(serverID, from, to string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.files.Rename(a.change(), serverID, from, to)
}

// FilesPlanRemove returns the exact command a delete would run, for the
// confirmation dialog.
func (a *App) FilesPlanRemove(serverID, path string) (fs.RemovePlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.RemovePlan{}, err
	}
	return a.files.PlanRemove(a.ctx, serverID, path)
}

// FilesRemove runs the confirmed command from FilesPlanRemove.
func (a *App) FilesRemove(serverID, path, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.files.Remove(a.change(), serverID, path, command)
}

// FilesPlanCompressMany returns the archive name and the exact command
// that putting paths, all in one folder, into one archive would run.
func (a *App) FilesPlanCompressMany(serverID string, paths []string, format string) (fs.CompressPlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.CompressPlan{}, err
	}
	return a.files.PlanCompressMany(a.ctx, serverID, paths, format)
}

// FilesCompressMany runs the command from FilesPlanCompressMany.
func (a *App) FilesCompressMany(serverID string, paths []string, format, command string) (fs.CompressPlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.CompressPlan{}, err
	}
	return a.files.CompressMany(a.change(), serverID, paths, format, command)
}

// FilesPlanPerm returns the items and the exact command that changing
// their mode, owner or group as req asks would run.
func (a *App) FilesPlanPerm(serverID string, req fs.PermRequest) (fs.PermPlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.PermPlan{}, err
	}
	return a.files.PlanPerm(a.ctx, serverID, req)
}

// FilesPerm runs the command from FilesPlanPerm.
func (a *App) FilesPerm(serverID string, req fs.PermRequest, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.files.Perm(a.change(), serverID, req, command)
}

// FilesAccounts lists the server's users and groups, for a chown.
func (a *App) FilesAccounts(serverID string) (fs.Accounts, error) {
	if err := a.lock.Check(); err != nil {
		return fs.Accounts{}, err
	}
	return a.files.Accounts(a.ctx, serverID)
}

// FilesPlanMove checks that paths can move into dest and lists the names
// already there.
func (a *App) FilesPlanMove(serverID string, paths []string, dest string) (fs.MovePlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.MovePlan{}, err
	}
	return a.files.PlanMove(a.ctx, serverID, paths, dest)
}

// FilesMove puts paths into dest, never over an existing name.
func (a *App) FilesMove(serverID string, paths []string, dest string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.files.Move(a.change(), serverID, paths, dest)
}

// FilesSave writes a file from the Editor atomically, keeping a backup of
// the previous version when opts.Backup is set.
func (a *App) FilesSave(serverID, path string, data []byte, opts fs.SaveOptions) (fs.SaveResult, error) {
	if err := a.lock.Check(); err != nil {
		return fs.SaveResult{}, err
	}
	return a.files.Save(a.change(), serverID, path, data, opts)
}

// FilesPlanSaveAsRoot works out the command that saves path as root
// through sudo, for the confirmation; it saves nothing (ADR 0018).
func (a *App) FilesPlanSaveAsRoot(serverID, path string, opts fs.SaveOptions) (fs.RootSavePlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.RootSavePlan{}, err
	}
	return a.files.PlanSaveAsRoot(a.ctx, serverID, path, opts)
}

// FilesSaveAsRoot saves path as root exactly as plan was confirmed.
func (a *App) FilesSaveAsRoot(serverID, path string, data []byte, opts fs.SaveOptions, plan fs.RootSavePlan) (fs.SaveResult, error) {
	if err := a.lock.Check(); err != nil {
		return fs.SaveResult{}, err
	}
	return a.files.SaveAsRoot(a.change(), serverID, path, data, opts, plan)
}

// FilesAccess reports whether the Editor can save over path; when not, it
// opens the file read-only and offers the sudoedit command.
func (a *App) FilesAccess(serverID, path string) (fs.Access, error) {
	if err := a.lock.Check(); err != nil {
		return fs.Access{}, err
	}
	return a.files.Access(a.ctx, serverID, path)
}

// FilesSearch looks under q.Dir by name or content on the server; token
// names it for FilesCancelSearch.
func (a *App) FilesSearch(serverID string, q fs.SearchQuery, token string) (fs.SearchResult, error) {
	if err := a.lock.Check(); err != nil {
		return fs.SearchResult{}, err
	}
	return a.files.Search(a.ctx, serverID, q, token)
}

// FilesFolderSizes measures the subfolders of dir; token names it for
// FilesCancelSearch.
func (a *App) FilesFolderSizes(serverID, dir, token string) (fs.FolderSizes, error) {
	if err := a.lock.Check(); err != nil {
		return fs.FolderSizes{}, err
	}
	return a.files.FolderSizes(a.ctx, serverID, dir, token)
}

// FilesCancelSearch stops a running FilesSearch or FilesFolderSizes.
func (a *App) FilesCancelSearch(token string) {
	a.files.CancelSearch(token)
}

// FilesPlanListAsRoot gives the sudo command FilesListAsRoot runs, for the
// confirmation (issue #177).
func (a *App) FilesPlanListAsRoot(dir string) (fs.RootReadPlan, error) {
	return a.files.PlanListAsRoot(dir)
}

// FilesListAsRoot lists dir through sudo, for a folder the user cannot read.
func (a *App) FilesListAsRoot(serverID, dir string) ([]fs.Entry, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.files.ListAsRoot(a.ctx, serverID, dir)
}

// FilesPlanReadAsRoot gives the sudo command FilesReadAsRoot runs.
func (a *App) FilesPlanReadAsRoot(path string) (fs.RootReadPlan, error) {
	return a.files.PlanReadAsRoot(path)
}

// FilesReadAsRoot reads a file through sudo, for one the user cannot read.
func (a *App) FilesReadAsRoot(serverID, path string) (fs.File, error) {
	if err := a.lock.Check(); err != nil {
		return fs.File{}, err
	}
	return a.files.ReadAsRoot(a.ctx, serverID, path)
}
