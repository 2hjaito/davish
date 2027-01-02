package app

import (
	"context"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/desktop"
)

// Dialogs stands in for the native file dialogs when Davish runs without a
// window: the browser page shows its own and the files travel over HTTP
// (internal/webui). Every path is on the computer Davish runs on.
type Dialogs interface {
	// PickFiles returns copies of what the person chose, empty when they
	// canceled. accept is a list of extensions such as ".json".
	PickFiles(accept []string, many bool) ([]string, error)
	// PickFolder returns a copy of the chosen folder, "" when canceled.
	PickFolder() (string, error)
	// Save returns the path to write a file called name to.
	Save(name string) (string, error)
	// Deliver hands over a file or folder that is written in full.
	Deliver(path string) error
}

// askFile is the native open dialog, or its stand-in; "" when canceled.
func (a *App) askFile(o runtime.OpenDialogOptions) (string, error) {
	if a.dialogs != nil {
		got, err := a.dialogs.PickFiles(extensions(o.Filters), false)
		if err != nil || len(got) == 0 {
			return "", err
		}
		return got[0], nil
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.OpenFileDialog(ctx, o)
}

func (a *App) askFiles(title string) ([]string, error) {
	if a.dialogs != nil {
		return a.dialogs.PickFiles(nil, true)
	}
	ctx, err := a.desktop()
	if err != nil {
		return nil, err
	}
	return runtime.OpenMultipleFilesDialog(ctx, runtime.OpenDialogOptions{Title: title})
}

func (a *App) askFolder(title string) (string, error) {
	if a.dialogs != nil {
		return a.dialogs.PickFolder()
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{Title: title})
}

// askSave is the native save dialog, or its stand-in; "" when canceled. The
// caller writes the file, then calls saved.
func (a *App) askSave(o runtime.SaveDialogOptions) (string, error) {
	if a.dialogs != nil {
		return a.dialogs.Save(o.DefaultFilename)
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.SaveFileDialog(ctx, o)
}

// saved hands over the file askSave named. On the desktop it is already
// where the person wants it.
func (a *App) saved(path string) error {
	if a.dialogs == nil {
		return nil
	}
	return a.dialogs.Deliver(path)
}

// reveal shows a file Davish saved in the file manager. Without one, the
// browser gets the file again.
func (a *App) reveal(ctx context.Context, path string) error {
	if a.dialogs != nil {
		return a.dialogs.Deliver(path)
	}
	return desktop.Reveal(ctx, path)
}

// extensions are those of the filters' "*.ext" patterns.
func extensions(filters []runtime.FileFilter) []string {
	var out []string
	for _, f := range filters {
		for p := range strings.SplitSeq(f.Pattern, ";") {
			if ext, ok := strings.CutPrefix(strings.TrimSpace(p), "*."); ok && ext != "*" {
				out = append(out, "."+ext)
			}
		}
	}
	return out
}
