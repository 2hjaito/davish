package app

import (
	"davish/internal/disk"
	"davish/internal/fs"
)

// DiskMounts lists the server's filesystems.
func (a *App) DiskMounts(serverID string) ([]disk.Mount, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.disk.Mounts(a.ctx, serverID)
}

// DiskUsage measures the children of one folder; token names it for DiskCancel.
func (a *App) DiskUsage(serverID, dir, token string) (disk.Usage, error) {
	if err := a.lock.Check(); err != nil {
		return disk.Usage{}, err
	}
	return a.disk.Usage(a.ctx, serverID, dir, token)
}

// DiskOverview measures where a filesystem's space goes; token names it
// for DiskCancel.
func (a *App) DiskOverview(serverID, mount, token string) (disk.Overview, error) {
	if err := a.lock.Check(); err != nil {
		return disk.Overview{}, err
	}
	return a.disk.Overview(a.ctx, serverID, mount, token)
}

// DiskCancel stops a running DiskUsage or DiskOverview.
func (a *App) DiskCancel(token string) {
	a.disk.Cancel(token)
}

// DiskCleanups lists what could be cleaned and how much it would free.
func (a *App) DiskCleanups(serverID string) ([]disk.Cleanup, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.disk.Cleanups(a.ctx, serverID)
}

// DiskClean runs a cleanup after the user confirmed its exact command.
func (a *App) DiskClean(serverID, id, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.disk.Clean(a.change(), serverID, id, command)
}

// DiskPlanRemove is the delete command for a file or folder found by the
// Disk app; system folders are refused.
func (a *App) DiskPlanRemove(serverID, path string) (fs.RemovePlan, error) {
	if err := a.lock.Check(); err != nil {
		return fs.RemovePlan{}, err
	}
	return a.disk.PlanRemove(a.ctx, serverID, path)
}

// DiskRemove runs the confirmed command from DiskPlanRemove.
func (a *App) DiskRemove(serverID, path, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.disk.Remove(a.change(), serverID, path, command)
}

// DiskPlanTruncate is the command that empties a file, such as a log.
func (a *App) DiskPlanTruncate(path string) (disk.TruncatePlan, error) {
	return disk.PlanTruncate(path)
}

// DiskTruncate runs the confirmed command from DiskPlanTruncate.
func (a *App) DiskTruncate(serverID, path, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.disk.Truncate(a.change(), serverID, path, command)
}

// DiskPreview lists, without removing anything, what a cleanup would remove.
func (a *App) DiskPreview(serverID, id string) (disk.Preview, error) {
	if err := a.lock.Check(); err != nil {
		return disk.Preview{}, err
	}
	return a.disk.Preview(a.ctx, serverID, id)
}

// DiskSmart reads every physical disk's S.M.A.R.T. report (#704).
func (a *App) DiskSmart(serverID string) (disk.Smart, error) {
	if err := a.lock.Check(); err != nil {
		return disk.Smart{}, err
	}
	return a.disk.Smart(a.ctx, serverID)
}
