package app

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/apperr"
	"davish/internal/portable"
	"davish/internal/vault"
)

// ExportFileName is the name the save dialog starts with.
func (a *App) ExportFileName() string {
	return "davish-" + time.Now().Format("2006-01-02") + ".davish"
}

// ExportEncrypted asks where to save, then writes the servers and the
// settings that travel into one file sealed with passphrase (ADR 0041). It
// returns the path, or "" when the user canceled. No password, passphrase or
// private key goes in the file.
func (a *App) ExportEncrypted(title, passphrase string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	servers, err := a.store.Servers(a.ctx)
	if err != nil {
		return "", err
	}
	settings, err := a.settings.All()
	if err != nil {
		return "", err
	}
	plain, err := portable.Encode(portable.Build(servers, settings, time.Now()))
	if err != nil {
		return "", err
	}
	sealed, err := vault.Seal(plain, []byte(passphrase))
	if err != nil {
		return "", exportErr(err)
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: a.ExportFileName(),
		Filters:         []runtime.FileFilter{{DisplayName: "Davish", Pattern: "*.davish"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, sealed, 0o600); err != nil {
		return "", fmt.Errorf("write export: %w", err)
	}
	return path, nil
}

// ImportPickFile asks for a .davish file; "" when canceled.
func (a *App) ImportPickFile(title string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: "Davish", Pattern: "*.davish"}},
	})
}

// ImportPreview opens the file at path with passphrase and lists what
// importing it in mode ("merge" or "overwrite") would do. It changes nothing.
func (a *App) ImportPreview(path, passphrase, mode string) (portable.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return portable.Plan{}, err
	}
	b, err := readExport(path, passphrase)
	if err != nil {
		return portable.Plan{}, err
	}
	return portable.Preview(a.ctx, a.store, a.settings, b, portable.Mode(mode))
}

// ImportApply imports the file. fingerprint is the one ImportPreview
// returned; if the outcome would differ now, nothing is written.
func (a *App) ImportApply(path, passphrase, mode, fingerprint string) (portable.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return portable.Plan{}, err
	}
	b, err := readExport(path, passphrase)
	if err != nil {
		return portable.Plan{}, err
	}
	return portable.Apply(a.ctx, a.store, a.settings, b, portable.Mode(mode), fingerprint)
}

// readExport reads, opens and decodes a .davish file.
func readExport(path, passphrase string) (portable.Bundle, error) {
	info, err := os.Stat(path)
	if err != nil {
		return portable.Bundle{}, fmt.Errorf("read export: %w", err)
	}
	if info.Size() > vault.MaxSize*2 {
		return portable.Bundle{}, apperr.New(apperr.ImportFormatUnknown, "not a Davish export")
	}
	data, err := os.ReadFile(path) //nolint:gosec // the user picked this file
	if err != nil {
		return portable.Bundle{}, fmt.Errorf("read export: %w", err)
	}
	plain, err := vault.Open(data, []byte(passphrase))
	if err != nil {
		return portable.Bundle{}, importErr(err)
	}
	b, err := portable.Decode(plain)
	if err != nil {
		return portable.Bundle{}, importErr(err)
	}
	return b, nil
}

func exportErr(err error) error {
	if errors.Is(err, vault.ErrWeakPassphrase) {
		return apperr.Wrap(apperr.ExportPassphraseWeak, "passphrase too short", err)
	}
	return err
}

func importErr(err error) error {
	switch {
	case errors.Is(err, vault.ErrDecrypt):
		return apperr.Wrap(apperr.ImportPassphraseWrong, "wrong passphrase or damaged file", err)
	case errors.Is(err, vault.ErrUnsupported), errors.Is(err, portable.ErrNewer):
		return apperr.Wrap(apperr.ImportFileNewer, "file is from a newer version", err)
	case errors.Is(err, vault.ErrNotVault), errors.Is(err, vault.ErrTooLarge),
		errors.Is(err, portable.ErrFormat), errors.Is(err, portable.ErrTooMany):
		return apperr.Wrap(apperr.ImportFormatUnknown, "not a Davish export", err)
	}
	return err
}
