package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	goruntime "runtime"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"davish/internal/conn"
	davsync "davish/internal/sync"
	"davish/internal/sync/api"
	"davish/internal/sync/engine"
	"davish/internal/sync/link"
)

// newSyncAuth wires the davish.app sign-in. It does no I/O, and nothing it
// holds runs until the frontend asks, which it does only once the person has
// turned the account on in Settings → Account (off by default). A portable
// Davish has no account: the computers sharing its folder would share one
// sync state while each signs in on its own (ADR 0047).
func (a *App) newSyncAuth() *davsync.Auth {
	beta := !davsync.AccountsRemoved() && !a.location.Portable
	base, err := davsync.URL()
	if err != nil {
		a.log.Warn("sync: DAVISH_SYNC_URL refused, sync stays off", "err", err)
		beta = false
	}
	return davsync.NewAuth(davsync.AuthConfig{
		Beta:    beta,
		BaseURL: base,
		Keyring: a.keyring,
		Device:  api.DeviceInfo{Name: deviceName(a.device), OS: goruntime.GOOS, AppVersion: a.version},
		Emit:    func(s davsync.Status) { emitter{a}.Emit("sync:status", s) },
		Log:     a.log,
		HTTP:    api.Options{UserAgent: "Davish/" + a.version + " (" + goruntime.GOOS + ")"},
	})
}

// deviceName is how this device appears in the account's device list:
// given (a phone's maker and model), or the host name without the ".local"
// macOS adds; at most 64 characters.
func deviceName(given string) string {
	name, err := given, error(nil)
	if strings.TrimSpace(name) == "" {
		name, err = os.Hostname()
	}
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
	return a.unlockedOnly(a.sync.Status())
}

// unlockedOnly keeps who is signed in out of a status read while Davish is
// locked: the state only.
func (a *App) unlockedOnly(s davsync.Status) davsync.Status {
	if a.lock.Check() != nil {
		return davsync.Status{State: s.State}
	}
	return s
}

// SyncRefresh reads the account and its devices again.
func (a *App) SyncRefresh() davsync.Status {
	if a.lock.Check() != nil {
		return a.unlockedOnly(a.sync.Status()) // no request while locked
	}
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
	a.syncer.Stop()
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
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{Error: "locked"}
	}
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
	err := a.syncKeys.Unlock(a.ctx, passphrase, secretKey)
	if err == nil {
		a.syncer.Restart()
	}
	return a.keysResult(davsync.KeysUnlocked, nil, err), nil
}

// SyncUnlockRecovery opens the account's keys with the recovery key.
func (a *App) SyncUnlockRecovery(recoveryKey string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	err := a.syncKeys.UnlockWithRecovery(a.ctx, recoveryKey)
	if err == nil {
		a.syncer.Restart()
	}
	return a.keysResult(davsync.KeysUnlocked, nil, err), nil
}

// SyncDevicesResult is the account's computers, or the code of what went
// wrong.
type SyncDevicesResult struct {
	Devices []davsync.Device `json:"devices"`
	// ShowsSystems is whether this computer shows on davish.app which kinds
	// of system it connected to.
	ShowsSystems bool   `json:"showsSystems"`
	Error        string `json:"error,omitempty"`
}

// SyncDevices lists the computers signed in to the account (spec 6.2).
func (a *App) SyncDevices() SyncDevicesResult {
	if err := a.lock.Check(); err != nil {
		return SyncDevicesResult{Devices: []davsync.Device{}, Error: "locked"}
	}
	list, err := a.syncer.Devices(a.ctx)
	if err != nil {
		return SyncDevicesResult{Devices: []davsync.Device{}, Error: davsync.KeyErrorCode(err)}
	}
	return SyncDevicesResult{Devices: list, ShowsSystems: a.syncer.ShowsSystems()}
}

// SyncNewDevices returns the computers that signed in to the account since
// this one last looked, so the frontend can say so (spec 6.2). Offline or
// signed out, it returns none.
func (a *App) SyncNewDevices() []davsync.Device {
	if a.lock.Check() != nil {
		return []davsync.Device{}
	}
	list, err := a.syncer.NewDevices(a.ctx)
	if err != nil || list == nil {
		return []davsync.Device{}
	}
	return list
}

// SyncRevokeDevice signs another computer out of the account. It answers
// the code of what went wrong, or "".
func (a *App) SyncRevokeDevice(id string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return davsync.KeyErrorCode(a.sync.Revoke(a.ctx, id)), nil
}

// SyncShowSystems sets whether this computer shows on davish.app which kinds
// of system it connected to (Ubuntu, Windows…). It answers the code of what
// went wrong, or ""; the choice is kept and sent later then.
func (a *App) SyncShowSystems(show bool) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	err := a.syncer.ShowSystems(a.ctx, show)
	if show {
		a.noteConnected()
	}
	return davsync.KeyErrorCode(err), nil
}

// noteConnected counts the servers connected right now: without sync none
// was noted before the switch was on, and the list would stay empty until
// the next connection.
func (a *App) noteConnected() {
	servers, err := a.store.Servers(a.ctx)
	if err != nil {
		return
	}
	for _, srv := range servers {
		if a.conns.State(srv.ID) == conn.StateConnected {
			a.syncer.Used(srv.ID, srv.Distro)
		}
	}
}

// SyncRekey moves the account to new keys (spec 6.4) and returns the new
// Emergency Kit. Background sync stops while it runs, so nothing is sealed
// with the old keys meanwhile. secretKey is "" on a computer that keeps one.
func (a *App) SyncRekey(passphrase, secretKey string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	a.syncer.Stop()
	defer a.syncer.Restart()
	kit, err := a.syncKeys.Rekey(a.ctx, passphrase, secretKey)
	if err != nil {
		return a.keysResult("", nil, err), nil
	}
	return a.keysResult(davsync.KeysUnlocked, &kit, nil), nil
}

// SyncChangePassphrase replaces the passphrase (spec 6.3); the keys and
// every record stay. secretKey is "" on a computer that keeps one.
func (a *App) SyncChangePassphrase(current, next, secretKey string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	if err := a.syncKeys.ChangePassphrase(a.ctx, current, next, secretKey); err != nil {
		return a.keysResult("", nil, err), nil
	}
	return a.keysResult(davsync.KeysUnlocked, nil, nil), nil
}

// SyncResetPassphrase opens the keys with the recovery key and sets a new
// passphrase with a new Secret Key, returned in a new Emergency Kit.
func (a *App) SyncResetPassphrase(recoveryKey, next string) (SyncKeysResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncKeysResult{}, err
	}
	kit, err := a.syncKeys.ResetPassphrase(a.ctx, recoveryKey, next)
	if err != nil {
		return a.keysResult("", nil, err), nil
	}
	a.syncer.Restart()
	return a.keysResult(davsync.KeysUnlocked, &kit, nil), nil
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
	ctx, err := a.desktop()
	if err != nil {
		return "", err
	}
	path, err := runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: "davish-emergency-kit.txt",
		Filters:         []runtime.FileFilter{{DisplayName: "Text", Pattern: "*.txt"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	// WriteFile keeps the mode of a file that was there: the kit opens the
	// account, so a file it replaces is made this user's only first.
	if err := os.Chmod(path, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("protect emergency kit: %w", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", fmt.Errorf("write emergency kit: %w", err)
	}
	return path, nil
}

// SyncLinkAnswer is what the link flows answer: one of the values, or the
// code of what went wrong (internal/sync.LinkErrorCode), never the error's
// text.
type SyncLinkAnswer struct {
	State   *davsync.LinkState `json:"state,omitempty"`
	Preview *link.Preview      `json:"preview,omitempty"`
	Result  *link.Result       `json:"result,omitempty"`
	Restore *link.RestorePlan  `json:"restore,omitempty"`
	Error   string             `json:"error,omitempty"`
}

func (a *App) linkAnswer(ans SyncLinkAnswer, err error) SyncLinkAnswer {
	if err != nil {
		a.log.Warn("sync link", "err", err)
		return SyncLinkAnswer{Error: davsync.LinkErrorCode(err)}
	}
	return ans
}

// SyncLinkState tells whether this computer is linked, has a link to resume,
// and which backups it holds. It reads local files only.
func (a *App) SyncLinkState() (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	s, err := a.syncLink.State()
	return a.linkAnswer(SyncLinkAnswer{State: &s}, err), nil
}

// SyncLinkPreview shows what linking this computer would do. Nothing is
// written.
func (a *App) SyncLinkPreview() (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	p, err := a.syncLink.Preview(a.ctx)
	return a.linkAnswer(SyncLinkAnswer{Preview: &p}, err), nil
}

// SyncLinkMerge links this computer as the preview with fingerprint showed.
// joins answers each pair by this computer's server id: true joins it.
func (a *App) SyncLinkMerge(fingerprint string, joins map[string]bool, otherAccount bool) (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	r, err := a.syncLink.Merge(a.ctx, fingerprint, joins, otherAccount)
	if err == nil {
		a.syncer.Restart()
	}
	return a.linkAnswer(SyncLinkAnswer{Result: &r}, err), nil
}

// SyncLinkResume goes on with a link that did not finish.
func (a *App) SyncLinkResume() (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	r, err := a.syncLink.Resume(a.ctx)
	if err == nil {
		a.syncer.Restart()
	}
	return a.linkAnswer(SyncLinkAnswer{Result: &r}, err), nil
}

// SyncLinkCancel drops a link that did not finish. What it wrote stays; its
// backup is kept.
func (a *App) SyncLinkCancel() (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	return a.linkAnswer(SyncLinkAnswer{}, a.syncLink.Cancel()), nil
}

// SyncRestorePlan lists what restoring backup stamp would change on this
// computer. It only reads.
func (a *App) SyncRestorePlan(stamp string) (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	p, err := a.syncLink.PlanRestore(a.ctx, stamp)
	return a.linkAnswer(SyncLinkAnswer{Restore: &p}, err), nil
}

// SyncRestore puts backup stamp back on this computer only, if the plan with
// fingerprint still holds.
func (a *App) SyncRestore(stamp, fingerprint string) (SyncLinkAnswer, error) {
	if err := a.lock.Check(); err != nil {
		return SyncLinkAnswer{}, err
	}
	p, err := a.syncLink.Restore(a.ctx, stamp, fingerprint)
	return a.linkAnswer(SyncLinkAnswer{Restore: &p}, err), nil
}

// SyncStart starts the background engine if this computer can sync. The
// frontend calls it once the app is unlocked and the window drawn, so sync
// is never on the start-up path (spec 8.6).
func (a *App) SyncStart() error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	// settings.json in a portable folder may come from a computer that had
	// the account on; this one has none (ADR 0047).
	if a.location.Portable {
		return nil
	}
	a.syncer.Start(a.ctx)
	return nil
}

// SyncWake asks the engine for a pull now, as when the window gets focus.
// It does nothing while Davish is locked or sync is not running.
func (a *App) SyncWake() {
	if a.lock.Check() != nil {
		return
	}
	a.syncer.Wake()
}

// SyncEngineStatus is the engine's state for the menu bar. It reads memory
// only.
func (a *App) SyncEngineStatus() engine.Status {
	return a.syncer.Status()
}

// SyncAvailable tells whether this build and run offer davish.app account
// features at all: they were not taken out (DAVISH_NO_ACCOUNT, a NoAccount
// build) and Davish is not portable. It reads the environment only, no
// keychain, so Settings can ask before showing the switch.
func (a *App) SyncAvailable() bool {
	return !davsync.AccountsRemoved() && !a.location.Portable
}

// SyncStop stops the background engine, as when the person turns the
// account features off in Settings. The sign-in stays; nothing more runs
// until they are turned on again.
func (a *App) SyncStop() error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	a.syncer.Stop()
	return nil
}

// SyncHistory lists the copies that lost a sync conflict on this computer,
// newest first: names and times, nothing more of their content.
func (a *App) SyncHistory() ([]engine.HistoryItem, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.syncer.History()
}

// SyncHistoryRestore puts the copy of record id kept at lostAt back on this
// computer; sync then sends it as a new edit.
func (a *App) SyncHistoryRestore(id, lostAt string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.syncer.Restore(a.ctx, id, lostAt)
}

// SyncHeld lists the deletions waiting for the person: too many at once,
// from the account or from this computer (spec 8.7).
func (a *App) SyncHeld() (engine.Held, error) {
	if err := a.lock.Check(); err != nil {
		return engine.Held{}, err
	}
	return a.syncer.Held()
}

// SyncDecide settles the held deletions: deleteThem removes what the account
// deleted here and sends this computer's deletions up; otherwise both are
// kept, and what is kept goes back to the other side.
// fingerprint is the one SyncHeld returned with the lists the person saw;
// "held_changed" means the lists changed since, and nothing was done.
func (a *App) SyncDecide(deleteThem bool, fingerprint string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	err := a.syncer.Decide(a.change(), deleteThem, fingerprint)
	if errors.Is(err, engine.ErrHeldChanged) {
		return "held_changed", nil
	}
	return "", err
}

// SyncUndoDeletes puts back what a deletion from the account removed here,
// with a server's saved passwords; sync then sends it up again.
func (a *App) SyncUndoDeletes(ids []string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.syncer.Undo(a.ctx, ids)
}

// SyncOutbox shows what sync sends: the next batch as the server would get
// it, beside this computer's plain items (never sent), and the last batch
// the server accepted. It sends nothing and writes nothing.
func (a *App) SyncOutbox() (engine.Outbox, error) {
	if err := a.lock.Check(); err != nil {
		return engine.Outbox{}, err
	}
	return a.syncer.Outbox(a.ctx)
}

// SyncProfileResult is the account as read again after a change of its name
// or picture, and the stable code of what went wrong (internal/sync.ProfileErrorCode).
type SyncProfileResult struct {
	Status davsync.Status `json:"status"`
	Error  string         `json:"error,omitempty"`
}

// SyncSetName changes the davish.app account's display name.
func (a *App) SyncSetName(name string) (SyncProfileResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncProfileResult{}, err
	}
	s, err := a.sync.SetName(a.ctx, name)
	return SyncProfileResult{Status: s, Error: davsync.ProfileErrorCode(err)}, nil
}

// SyncSetAvatar makes a picture (a data URL) the davish.app account's.
func (a *App) SyncSetAvatar(dataURL string) (SyncProfileResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncProfileResult{}, err
	}
	pic, err := davsync.PictureFromDataURL(dataURL)
	if err != nil {
		return SyncProfileResult{Status: a.sync.Status(), Error: davsync.ProfileErrorCode(err)}, nil
	}
	s, err := a.sync.SetAvatar(a.ctx, pic)
	return SyncProfileResult{Status: s, Error: davsync.ProfileErrorCode(err)}, nil
}

// SyncRemoveAvatar takes the davish.app account's picture away.
func (a *App) SyncRemoveAvatar() (SyncProfileResult, error) {
	if err := a.lock.Check(); err != nil {
		return SyncProfileResult{}, err
	}
	s, err := a.sync.RemoveAvatar(a.ctx)
	return SyncProfileResult{Status: s, Error: davsync.ProfileErrorCode(err)}, nil
}

// SyncAvatarImage downloads the davish.app account's picture as a data URL,
// "" when it has none.
func (a *App) SyncAvatarImage() (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.sync.AvatarImage(a.ctx)
}
