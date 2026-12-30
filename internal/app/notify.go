package app

import "davish/internal/notify"

// NotifyStatus reads davish-notify on the server: the script's version and
// the channels, their secrets masked.
func (a *App) NotifyStatus(serverID string) (notify.Status, error) {
	if err := a.lock.Check(); err != nil {
		return notify.Status{}, err
	}
	return a.notify.Status(a.ctx, serverID)
}

// NotifySaveChannel writes a channel (and the script when needed); replace
// says the user agreed to replace a channel of that name.
func (a *App) NotifySaveChannel(serverID string, ch notify.Channel, replace bool) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.notify.SaveChannel(a.ctx, serverID, ch, replace)
}

// NotifyRemoveChannel deletes one channel's file.
func (a *App) NotifyRemoveChannel(serverID, name string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.notify.RemoveChannel(a.ctx, serverID, name)
}

// NotifyTest sends message through a channel, or "all", with the script.
func (a *App) NotifyTest(serverID, name, message string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.notify.Test(a.ctx, serverID, name, message)
}

// NotifyUninstallPlan lists what removing davish-notify deletes.
func (a *App) NotifyUninstallPlan(serverID string) (notify.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return notify.Plan{}, err
	}
	return a.notify.UninstallPlan(a.ctx, serverID)
}

// NotifyUninstall removes what NotifyUninstallPlan lists.
func (a *App) NotifyUninstall(serverID string) (notify.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return notify.Plan{}, err
	}
	return a.notify.Uninstall(a.ctx, serverID)
}

// NotifyCopy sets up the named channels of server from on the servers in
// to; a channel of the same name there is replaced only with replace.
func (a *App) NotifyCopy(from string, names, to []string, replace bool) ([]notify.CopyResult, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.notify.CopyChannels(a.ctx, from, names, to, replace)
}
