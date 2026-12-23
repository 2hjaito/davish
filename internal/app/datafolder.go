package app

import (
	"os"
	"path/filepath"

	"davish/internal/desktop"
	"davish/internal/store"
)

// DataFolder says where Davish keeps its servers and settings, and whether
// that is a portable folder next to the app (Settings → About).
func (a *App) DataFolder() store.Location {
	return a.location
}

// DataFolderReveal opens the data folder in Finder, Explorer or the Linux
// file manager, with settings.json selected. Reveal selects what it is given
// inside its parent, so a file in the folder is what opens the folder itself.
func (a *App) DataFolderReveal() error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	path := filepath.Join(a.location.Dir, "settings.json")
	if _, err := os.Stat(path); err != nil {
		path = a.location.Dir
	}
	return desktop.Reveal(a.ctx, path)
}
