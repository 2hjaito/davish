package app

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/appimport"
)

// voltiusMemo keeps a Voltius export between listing and importing, so an
// encrypted one asks for its passphrase once.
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
	return runtime.OpenFileDialog(a.ctx, opts)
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
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: "Voltius export (*.json)", Pattern: "*.json"}},
	})
}

// VoltiusConnections lists the connections in the Voltius export at path,
// marking those already saved. An encrypted export needs its passphrase.
func (a *App) VoltiusConnections(path, passphrase string) (appimport.Listing, error) {
	if err := a.lock.Check(); err != nil {
		return appimport.Listing{}, err
	}
	found, err := appimport.LoadVoltius(path, passphrase)
	if err != nil {
		return appimport.Listing{}, err
	}
	voltiusMemo.Put(path, found)
	return a.listImport(found)
}

// ImportVoltiusConnections saves the chosen connections and returns the
// servers added.
func (a *App) ImportVoltiusConnections(path string, ids []string) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	found, ok := voltiusMemo.Get(path)
	if !ok {
		var err error
		if found, err = appimport.LoadVoltius(path, ""); err != nil {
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
	added, err := appimport.Import(a.ctx, a.store, found, ids, localUser())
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
