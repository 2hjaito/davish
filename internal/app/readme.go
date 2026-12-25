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
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{Title: title, DefaultFilename: name})
	if err != nil || path == "" {
		return "", err
	}
	return path, desktop.SaveText(path, text)
}
