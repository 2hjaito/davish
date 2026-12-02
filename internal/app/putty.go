package app

import (
	"os"

	"davish/internal/puttyimport"
)

// PuttySessions lists PuTTY's saved SSH sessions (the registry on Windows,
// ~/.putty/sessions elsewhere), marking those already saved (#271).
func (a *App) PuttySessions() (puttyimport.Listing, error) {
	found, err := puttyimport.Load(puttyHome())
	if err != nil {
		return puttyimport.Listing{}, err
	}
	saved, err := a.store.Servers(a.ctx)
	if err != nil {
		return puttyimport.Listing{}, err
	}
	return puttyimport.List(found, saved), nil
}

// ImportPuttySessions saves the chosen sessions and returns the servers added.
func (a *App) ImportPuttySessions(names []string) ([]ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	found, err := puttyimport.Load(puttyHome())
	if err != nil {
		return nil, err
	}
	added, err := puttyimport.Import(a.ctx, a.store, found, names, localUser())
	views := make([]ServerView, 0, len(added))
	for _, s := range added {
		views = append(views, a.view(s))
	}
	return views, err
}

// puttyHome is where ~/.putty is; Windows reads the registry instead.
func puttyHome() string {
	home, _ := os.UserHomeDir()
	return home
}
