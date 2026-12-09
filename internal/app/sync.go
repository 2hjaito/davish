package app

import (
	"os"
	goruntime "runtime"
	"strings"
	"unicode/utf8"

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
