package app

import (
	goruntime "runtime"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/update"
)

// UpdateCheck asks GitHub for the latest release (.claude/docs/adr/0009-self-update.md).
func (a *App) UpdateCheck() (update.Status, error) {
	return a.updates.Check(a.ctx)
}

// UpdateInstall downloads, verifies and swaps in version; progress arrives
// as update:progress. UpdateRestart then switches to it.
func (a *App) UpdateInstall(version string) error {
	return a.updates.Install(a.ctx, version)
}

// UpdateRestart starts the installed version and quits this one. On
// Android it opens the system installer on the downloaded APK instead, and
// Davish keeps running until Android replaces it.
func (a *App) UpdateRestart() error {
	ctx, err := a.desktop()
	if err != nil && goruntime.GOOS != "android" {
		return err
	}
	if err := a.updates.Restart(); err != nil {
		return err
	}
	if ctx != nil {
		runtime.Quit(ctx)
	}
	return nil
}

// Relaunch quits and starts Davish again (.claude/docs/adr/0010-english-ui.md).
func (a *App) Relaunch() error {
	ctx, err := a.desktop()
	if err != nil {
		return err
	}
	if err := a.updates.Relaunch(); err != nil {
		return err
	}
	runtime.Quit(ctx)
	return nil
}

// UpdateVersion is the running version.
func (a *App) UpdateVersion() string {
	return a.updates.Current()
}
