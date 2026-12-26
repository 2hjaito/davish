package app

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/appimport"
)

// voltiusMemo keeps a Voltius export between listing and importing, so an
// encrypted one asks for its passphrase once. It holds the export's
// passwords only when the user asked to import them (#459).
var voltiusMemo appimport.Memo

// TabbyConfigPath is Tabby's config.yaml on this machine, "" when there is none.
func (a *App) TabbyConfigPath() string {
	return appimport.TabbyConfigPath(importHome())
}

// TabbyPickConfig asks the user for a Tabby config file; "" when canceled.
func (a *App) TabbyPickConfig(title string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	opts := runtime.OpenDialogOptions{Title: title}
	if p := appimport.TabbyConfigPath(importHome()); p != "" {
		opts.DefaultDirectory = filepath.Dir(p)
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.OpenFileDialog(ctx, opts)
}

// TabbyProfiles lists the SSH profiles in the Tabby config at path (the
// default config when path is empty), marking those already saved.
func (a *App) TabbyProfiles(path string) (appimport.Listing, error) {
	if err := a.lock.Check(); err != nil {
		return appimport.Listing{}, err
	}
	found, err := appimport.LoadTabby(a.tabbyPath(path))
	if err != nil {
		return appimport.Listing{}, err
	}
	return a.listImport(found)
}

// ImportTabbyProfiles saves the chosen profiles and returns the servers added.
func (a *App) ImportTabbyProfiles(path string, ids []string) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	found, err := appimport.LoadTabby(a.tabbyPath(path))
	if err != nil {
		return nil, err
	}
	return a.importFound(found, ids)
}

// VoltiusPickExport asks the user for a Voltius export; "" when canceled.
func (a *App) VoltiusPickExport(title string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: "Voltius export (*.json)", Pattern: "*.json"}},
	})
}

// VoltiusConnections lists the connections in the Voltius export at path,
// marking those already saved. An encrypted export needs its passphrase.
// withPasswords also reads the passwords, to import with the servers.
func (a *App) VoltiusConnections(path, passphrase string, withPasswords bool) (appimport.Listing, error) {
	if err := a.lock.Check(); err != nil {
		return appimport.Listing{}, err
	}
	found, err := appimport.LoadVoltius(path, passphrase, withPasswords)
	if err != nil {
		return appimport.Listing{}, err
	}
	voltiusMemo.Put(path, found)
	return a.listImport(found)
}

// ImportVoltiusConnections saves the chosen connections and returns the
// servers added; withPasswords puts their passwords in the keychain.
func (a *App) ImportVoltiusConnections(path string, ids []string, withPasswords bool) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	found, ok := voltiusMemo.Get(path, withPasswords)
	if !ok {
		var err error
		if found, err = appimport.LoadVoltius(path, "", withPasswords); err != nil {
			return nil, err
		}
	}
	views, err := a.importFound(found, ids)
	voltiusMemo.Clear()
	return views, err
}

// VoltiusForget drops the export kept between listing and importing.
func (a *App) VoltiusForget() {
	voltiusMemo.Clear()
}

// FinalShellDir is FinalShell's data folder on this machine, "" when there
// is none.
func (a *App) FinalShellDir() string {
	return appimport.FinalShellDir(importHome())
}

// FinalShellPickFolder asks the user for FinalShell's data folder; "" when
// canceled.
func (a *App) FinalShellPickFolder(title string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
}

// FinalShellSessions lists the SSH connections in FinalShell's data folder
// dir (its usual place when dir is empty), marking those already saved.
// Passwords and the keys FinalShell keeps are never read.
func (a *App) FinalShellSessions(dir string) (appimport.Listing, error) {
	if err := a.lock.Check(); err != nil {
		return appimport.Listing{}, err
	}
	found, err := appimport.LoadFinalShell(a.finalShellDir(dir))
	if err != nil {
		return appimport.Listing{}, err
	}
	return a.listImport(found)
}

// ImportFinalShellSessions saves the chosen connections (by FinalShell's id)
// and returns the servers added.
func (a *App) ImportFinalShellSessions(dir string, ids []string) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	found, err := appimport.LoadFinalShell(a.finalShellDir(dir))
	if err != nil {
		return nil, err
	}
	return a.importFound(found, ids)
}

func (a *App) finalShellDir(dir string) string {
	if dir == "" {
		return appimport.FinalShellDir(importHome())
	}
	return dir
}

func (a *App) tabbyPath(path string) string {
	if path == "" {
		return appimport.TabbyConfigPath(importHome())
	}
	return path
}

func (a *App) listImport(found appimport.Sessions) (appimport.Listing, error) {
	saved, err := a.store.Servers(a.ctx)
	if err != nil {
		return appimport.Listing{}, err
	}
	return appimport.List(found, saved, localUser()), nil
}

func (a *App) importFound(found appimport.Sessions, ids []string) ([]ServerView, error) {
	added, err := appimport.Import(a.ctx, a.store, a.secrets, found, ids, localUser())
	views := make([]ServerView, 0, len(added))
	for _, s := range added {
		views = append(views, a.view(s))
	}
	return views, err
}

// importHome is the user's home directory, "" when unknown.
func importHome() string {
	home, _ := os.UserHomeDir()
	return home
}
