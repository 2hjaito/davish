package app

import (
	"fmt"
	"os"
	goruntime "runtime"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/store"
	davsync "davish/internal/sync"
	"davish/internal/sync/api"
)

// newSyncAuth wires the davish.app sign-in. It does no I/O: with sync off
// (no DAVISH_SYNC_BETA=1 until the beta) nothing it holds ever runs.
func (a *App) newSyncAuth() *davsync.Auth {
	beta := davsync.BetaEnabled()
	base, err := davsync.URL()
	if err != nil {
		a.log.Warn("sync: DAVISH_SYNC_URL refused, sync stays off", "err", err)
		beta = false
	}
	return davsync.NewAuth(davsync.AuthConfig{
		Beta:    beta,
		BaseURL: base,
		Keyring: store.OSKeyring{},
		Device:  api.DeviceInfo{Name: deviceName(), OS: goruntime.GOOS, AppVersion: a.version},
		Emit:    func(s davsync.Status) { emitter{a}.Emit("sync:status", s) },
		Log:     a.log,
		HTTP:    api.Options{UserAgent: "Davish/" + a.version + " (" + goruntime.GOOS + ")"},
	})
}

// deviceName is how this computer appears in the account's device list: its
// host name without the ".local" macOS adds, at most 64 characters.
func deviceName() string {
	name, err := os.Hostname()
	name = strings.TrimSuffix(strings.TrimSpace(name), ".local")
	if err != nil || name == "" || strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "Davish"
	}
	for utf8.RuneCountInString(name) > 64 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

// SyncStatus is what Settings → Account shows about davish.app. It never
// waits for the network.
func (a *App) SyncStatus() davsync.Status {
	return a.sync.Status()
}

// SyncRefresh reads the account and its devices again.
func (a *App) SyncRefresh() davsync.Status {
	return a.sync.Refresh(a.ctx)
}

// SyncSignIn starts signing this computer in. The answer carries the code to
// compare and the page to confirm it on; the frontend opens that page.
func (a *App) SyncSignIn() (davsync.Status, error) {
	if err := a.lock.Check(); err != nil {
		return davsync.Status{}, err
	}
	return a.sync.SignIn(a.ctx)
}

// SyncCancelSignIn stops waiting for the browser.
func (a *App) SyncCancelSignIn() {
	a.sync.CancelSignIn()
}

// SyncSignOut signs this computer out of davish.app. Servers, settings and
// saved commands on this computer stay as they are.
func (a *App) SyncSignOut() error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.sync.SignOut(a.ctx)
}

// SyncKeysResult is what the key flows answer: the state of this device's
// keys, the Emergency Kit right after turning sync on, or the code of what
// went wrong (internal/sync.KeyErrorCode), never the error's text.
type SyncKeysResult struct {
	State string                `json:"state,omitempty"`
	Kit   *davsync.EmergencyKit `json:"kit,omitempty"`
	Error string                `json:"error,omitempty"`
}

func (a *App) keysResult(state string, kit *davsync.EmergencyKit, err error) SyncKeysResult {
	if err != nil {
		return SyncKeysResult{Error: davsync.KeyErrorCode(err)}
	}
	return SyncKeysResult{State: state, Kit: kit}
}

// SyncKeysStatus tells whether the account has keys and this computer holds
// them. It asks the server only when the keychain has none here.
func (a *App) SyncKeysStatus() SyncKeysResult {
	s, err := a.syncKeys.Status(a.ctx)
	return a.keysResult(s, nil, err)
}

// SyncSetUp turns sync on for the account and returns the Emergency Kit,
// shown once (spec 6.1).
func (a *App) SyncSetUp(passphrase string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	kit, err := a.syncKeys.SetUp(a.ctx, passphrase)
	if err != nil {
		return a.keysResult("", nil, err), nil
	}
	return a.keysResult(davsync.KeysUnlocked, &kit, nil), nil
}

// SyncUnlock opens the account's keys on this computer with the passphrase
// and the Secret Key (spec 6.2).
func (a *App) SyncUnlock(passphrase, secretKey string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	return a.keysResult(davsync.KeysUnlocked, nil, a.syncKeys.Unlock(a.ctx, passphrase, secretKey)), nil
}

// SyncUnlockRecovery opens the account's keys with the recovery key.
func (a *App) SyncUnlockRecovery(recoveryKey string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	return a.keysResult(davsync.KeysUnlocked, nil, a.syncKeys.UnlockWithRecovery(a.ctx, recoveryKey)), nil
}

// SyncSaveKit asks where to save the Emergency Kit and writes text there,
// readable by this user only. It returns the path, or "" when canceled. The
// frontend writes the text in the person's language; Davish keeps no copy.
func (a *App) SyncSaveKit(title, text string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	if len(text) > 64<<10 {
		return "", fmt.Errorf("emergency kit too large")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: "davish-emergency-kit.txt",
		Filters:         []runtime.FileFilter{{DisplayName: "Text", Pattern: "*.txt"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", fmt.Errorf("write emergency kit: %w", err)
	}
	return path, nil
}
