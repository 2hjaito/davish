package app

import (
	"os"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/hostimport"
)

// FinalShellSessions lists the SSH connections in FinalShell's data folder
// dir, or in its usual place when dir is "", marking those already saved.
// It only reads; passwords and keys are never read.
func (a *App) FinalShellSessions(dir string) (hostimport.Listing, error) {
	if dir == "" {
		dir = hostimport.FinalShellDir(homeDir())
	}
	found, err := hostimport.LoadFinalShell(dir)
	if err != nil {
		return hostimport.Listing{}, err
	}
	saved, err := a.store.Servers(a.ctx)
	if err != nil {
		return hostimport.Listing{}, err
	}
	return hostimport.List(found, saved, localUser()), nil
}

// FinalShellPickFolder asks the user for FinalShell's data folder; "" when
// canceled.
func (a *App) FinalShellPickFolder(title string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
}

// ImportFinalShellSessions saves the chosen connections (by FinalShell's id)
// and returns the servers added.
func (a *App) ImportFinalShellSessions(dir string, ids []string) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	if dir == "" {
		dir = hostimport.FinalShellDir(homeDir())
	}
	found, err := hostimport.LoadFinalShell(dir)
	if err != nil {
		return nil, err
	}
	added, err := hostimport.Import(a.ctx, a.store, found, ids, localUser())
	views := make([]ServerView, 0, len(added))
	for _, s := range added {
		views = append(views, a.view(s))
	}
	return views, err
}

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}
