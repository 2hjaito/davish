package app

import "davish/internal/term"

// TermStart opens a shell on the server and returns the session ID; output
// arrives as term:data and the end as term:exit. prompt asks for Davish's
// prompt on bash. A non-empty dir is where the shell starts. A non-empty
// tmux is the tmux session to open or join, when the server has tmux.
func (a *App) TermStart(serverID string, cols, rows int, prompt bool, dir, tmux string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.terms.StartIn(a.ctx, serverID, cols, rows, prompt, dir, tmux)
}

// TermStartLocal opens the user's shell on this computer (ADR 0034) and
// returns the session ID; it then works like a server's terminal. prompt
// asks for Davish's prompt on zsh and bash.
func (a *App) TermStartLocal(cols, rows int, prompt bool) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.terms.StartLocal(cols, rows, prompt)
}

// TermLocalShells lists the shells on this computer a local tab can open,
// the default first.
func (a *App) TermLocalShells() ([]term.LocalShell, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.terms.LocalShells(), nil
}

// TermStartLocalShell opens a local tab with the shell picked from
// TermLocalShells ("" for the default).
func (a *App) TermStartLocalShell(cols, rows int, prompt bool, shell string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.terms.StartLocalShell(cols, rows, prompt, shell)
}

// TermWrite sends input to the shell.
func (a *App) TermWrite(id, data string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.terms.Write(id, data)
}

// TermAtPrompt reports whether the session's shell is the program in front of
// its terminal: true only when the shell's own process group is the terminal's
// foreground group. A command may then be typed into that tab instead of a new
// one (issue #670). Any doubt is false.
func (a *App) TermAtPrompt(id string) (bool, error) {
	if err := a.lock.Check(); err != nil {
		return false, err
	}
	return a.terms.ShellAtPrompt(id)
}

// TermResize updates the PTY size.
func (a *App) TermResize(id string, cols, rows int) error {
	return a.terms.Resize(id, cols, rows)
}

// TermClose ends the session.
func (a *App) TermClose(id string) error {
	return a.terms.Close(id)
}
