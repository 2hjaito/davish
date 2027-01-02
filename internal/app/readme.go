package app

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/desktop"
)

// SaveTextFile asks where to save text on this machine, proposing name,
// and writes it there. It returns the path, or "" when the user cancelled.
func (a *App) SaveTextFile(name, title, text string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	path, err := a.askSave(runtime.SaveDialogOptions{Title: title, DefaultFilename: name})
	if err != nil || path == "" {
		return "", err
	}
	if err := desktop.SaveText(path, text); err != nil {
		return "", err
	}
	return path, a.saved(path)
}
