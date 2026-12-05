package app

import (
	"davish/internal/desktop"
	"davish/internal/keybindings"
)

// KeybindingsLoad returns keybindings.json and, when its text is not a valid
// list, where it goes wrong.
func (a *App) KeybindingsLoad() (keybindings.File, error) {
	return a.keybindings.Load()
}

// KeybindingsSave keeps text as keybindings.json after checking it is a JSON list.
func (a *App) KeybindingsSave(text string) error {
	return a.keybindings.Save(text)
}

// KeybindingsReveal shows keybindings.json in the file manager, creating an
// empty list first when there is no file yet.
func (a *App) KeybindingsReveal() error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	path, err := a.keybindings.Ensure()
	if err != nil {
		return err
	}
	return desktop.Reveal(a.ctx, path)
}
