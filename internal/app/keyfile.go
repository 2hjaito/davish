package app

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/apperr"
	"davish/internal/keyfile"
	"davish/internal/sshkeys"
)

// Sealed key files (ADR 0058): a key in ~/.ssh sealed into a .davishkey
// file under a six-word code shown on screen, to carry by cable; and the
// other end, which opens one. The logic is in internal/keyfile and
// internal/sshkeys; these bindings only call it.

// KeyfileSaved says where a sealed file went and the code that opens it.
// An empty Path means the save dialog was cancelled.
type KeyfileSaved struct {
	Path        string   `json:"path"`
	Code        []string `json:"code"`
	Fingerprint string   `json:"fingerprint"`
}

// KeyfileSave seals the key name of ~/.ssh. The desktop asks where to save
// it; the phone writes it to Davish's Downloads folder, for the share sheet.
func (a *App) KeyfileSave(name, title string) (KeyfileSaved, error) {
	if err := a.lock.Check(); err != nil {
		return KeyfileSaved{}, err
	}
	dir, err := sshkeys.LocalDir()
	if err != nil {
		return KeyfileSaved{}, err
	}
	s, err := sshkeys.SealLocal(dir, name)
	if err != nil {
		return KeyfileSaved{}, err
	}
	var path string
	if _, derr := a.desktop(); derr == nil || a.dialogs != nil {
		path, err = a.askSave(runtime.SaveDialogOptions{
			Title:           title,
			DefaultFilename: name + keyfile.SealedExt,
			Filters:         []runtime.FileFilter{{DisplayName: "Davish key", Pattern: "*" + keyfile.SealedExt}},
		})
		if err != nil || path == "" {
			return KeyfileSaved{}, err
		}
		if err := os.WriteFile(path, s.File, 0o600); err != nil {
			return KeyfileSaved{}, apperr.Wrap(apperr.FSPermissionDenied, "cannot write the file", err)
		}
		if err := a.saved(path); err != nil {
			return KeyfileSaved{}, err
		}
	} else {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return KeyfileSaved{}, apperr.Wrap(apperr.FSPermissionDenied, "no home folder", herr)
		}
		path, err = keyfile.WriteFree(filepath.Join(home, "Downloads"), name, s.File)
		if err != nil {
			return KeyfileSaved{}, apperr.Wrap(apperr.FSPermissionDenied, "cannot write the file", err)
		}
	}
	return KeyfileSaved{Path: path, Code: s.Code, Fingerprint: s.Fingerprint}, nil
}

// KeyfileInfo is a picked file and what its header says. Problem is
// "not-sealed" or "weak" when it cannot be opened at all.
type KeyfileInfo struct {
	Data        string `json:"data"`
	File        string `json:"file"`
	Fingerprint string `json:"fingerprint"`
	Problem     string `json:"problem"`
}

// KeyfilePick asks for a .davishkey file on the desktop and reads its
// header; an empty File means the dialog was cancelled.
func (a *App) KeyfilePick(title string) (KeyfileInfo, error) {
	if err := a.lock.Check(); err != nil {
		return KeyfileInfo{}, err
	}
	path, err := a.askFile(runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: "Davish key", Pattern: "*" + keyfile.SealedExt}},
	})
	if err != nil || path == "" {
		return KeyfileInfo{}, err
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() > keyfile.MaxSealed {
		return KeyfileInfo{File: filepath.Base(path), Problem: "not-sealed"}, nil //nolint:nilerr // shown as the file's problem
	}
	data, err := os.ReadFile(path) //nolint:gosec // the file the person picked
	if err != nil {
		return KeyfileInfo{}, apperr.Wrap(apperr.FSPermissionDenied, "cannot read the file", err)
	}
	info := a.KeyfileCheck(string(data))
	info.File = filepath.Base(path)
	return info, nil
}

// KeyfileCheck reads the header of a file's contents (the phone picks the
// file in the page).
func (a *App) KeyfileCheck(data string) KeyfileInfo {
	info, err := keyfile.Peek([]byte(data))
	if err != nil {
		p, _, _ := keyfile.Problem(err)
		return KeyfileInfo{Problem: p}
	}
	return KeyfileInfo{Data: data, Fingerprint: info.Fingerprint}
}

// KeyfileOpened is the key a code opened, or why it did not.
type KeyfileOpened struct {
	Key     *sshkeys.LocalKey `json:"key"`
	Problem string            `json:"problem"`
	Left    int               `json:"left"`
	Word    string            `json:"word"`
}

// KeyfileOpen opens a sealed file's contents with the typed code and adds
// the key to ~/.ssh under a free name.
func (a *App) KeyfileOpen(data, code string) (KeyfileOpened, error) {
	if err := a.lock.Check(); err != nil {
		return KeyfileOpened{}, err
	}
	opened, err := a.keyfiles.Open([]byte(data), code)
	if err != nil {
		if p, left, word := keyfile.Problem(err); p != "" {
			return KeyfileOpened{Problem: p, Left: left, Word: word}, nil
		}
		return KeyfileOpened{}, apperr.Wrap(apperr.Internal, "cannot open the file", err)
	}
	defer clear(opened.Key)
	dir, err := sshkeys.LocalDir()
	if err != nil {
		return KeyfileOpened{}, err
	}
	k, err := sshkeys.ImportOpened(dir, opened)
	if err != nil {
		return KeyfileOpened{}, err
	}
	return KeyfileOpened{Key: &k}, nil
}

// KeyfileForget removes the phone's own copy of a sealed file it shared,
// once the person is done with it; the desktop keeps what it saved where
// the person chose.
func (a *App) KeyfileForget(path string) error {
	if _, err := a.desktop(); err == nil || a.dialogs != nil {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return apperr.Wrap(apperr.FSPermissionDenied, "no home folder", err)
	}
	if err := keyfile.Forget(filepath.Join(home, "Downloads"), path); err != nil {
		return apperr.Wrap(apperr.InvalidInput, "not a file Davish saved", err)
	}
	return nil
}
