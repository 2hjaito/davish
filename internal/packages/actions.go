package packages

import (
	"context"
	"errors"
	"regexp"

	"davish/internal/apperr"
	"davish/internal/events"
	"davish/internal/shellx"
)

// Operations on packages. All of them need root, so they are typed into a
// terminal for the user to run (.claude/docs/SECURITY.md), never run by Davish.
const (
	OpInstall         = "install"
	OpRemove          = "remove"
	OpUpgrade         = "upgrade"          // the named packages
	OpUpgradeAll      = "upgrade-all"      // everything
	OpUpgradeSecurity = "upgrade-security" // the security fixes only
	OpRefresh         = "refresh"          // fetch the package lists
)

// packageName starts with a letter or digit, so it is never an option.
var packageName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._:@~-]{0,127}$`)

// sudoFor writes a command line through sudo, or bare when the login is already
// root: a minimal image may not even have sudo installed.
func sudoFor(root bool) func(args ...string) string {
	return func(args ...string) string {
		if root {
			return shellx.Cmd(args[0], args[1:]...).String()
		}
		return shellx.Cmd("sudo", args...).String()
	}
}

// PlanAction is the command for op on the named packages with manager, through
// sudo unless root says the login is already root.
// Install, remove and upgrade need names; the others take none, except
// upgrade-security on apt and apk, which have no such switch and upgrade
// the names given.
func PlanAction(manager, op string, names []string, root bool) (string, error) {
	for _, n := range names {
		if !packageName.MatchString(n) {
			return "", apperr.New(apperr.InvalidInput, "not a package name")
		}
	}
	needsNames := op == OpInstall || op == OpRemove || op == OpUpgrade ||
		(op == OpUpgradeSecurity && (manager == Apt || manager == Apk))
	if needsNames != (len(names) > 0) {
		return "", apperr.New(apperr.InvalidInput, "wrong packages for this action")
	}
	sudo := sudoFor(root)
	with := func(args ...string) []string { return append(args, names...) }

	switch manager {
	case Apt:
		switch op {
		case OpInstall:
			return sudo(with("apt-get", "install")...), nil
		case OpRemove:
			return sudo(with("apt-get", "remove")...), nil
		case OpUpgrade, OpUpgradeSecurity:
			return sudo(with("apt-get", "install", "--only-upgrade")...), nil
		case OpUpgradeAll:
			// Without --with-new-pkgs, apt says "kept back" for anything that
			// arrives as a new package — a kernel, most visibly — and "Update
			// all" reports success while leaving it behind. It still will not
			// remove anything: that is dist-upgrade's business, and not a
			// button that promises to be safe.
			return sudo("apt-get", "update") + " && " + sudo("apt-get", "upgrade", "--with-new-pkgs"), nil
		case OpRefresh:
			return sudo("apt-get", "update"), nil
		}
	case Dnf, Yum:
		switch op {
		case OpInstall:
			return sudo(with(manager, "install")...), nil
		case OpRemove:
			return sudo(with(manager, "remove")...), nil
		case OpUpgrade:
			return sudo(with(manager, "upgrade")...), nil
		case OpUpgradeAll:
			return sudo(manager, "upgrade"), nil
		case OpUpgradeSecurity:
			return sudo(manager, "upgrade", "--security"), nil
		case OpRefresh:
			return sudo(manager, "makecache"), nil
		}
	case Apk:
		switch op {
		case OpInstall:
			return sudo(with("apk", "add")...), nil
		case OpRemove:
			return sudo(with("apk", "del")...), nil
		case OpUpgrade, OpUpgradeSecurity:
			return sudo(with("apk", "add", "-u")...), nil
		case OpUpgradeAll:
			return sudo("apk", "update") + " && " + sudo("apk", "upgrade"), nil
		case OpRefresh:
			return sudo("apk", "update"), nil
		}
	case Zypper, ZypperDup:
		switch op {
		case OpInstall:
			return sudo(with("zypper", "install")...), nil
		case OpRemove:
			return sudo(with("zypper", "remove")...), nil
		case OpUpgrade:
			return sudo(with("zypper", "update")...), nil
		case OpUpgradeAll:
			if manager == ZypperDup {
				return sudo("zypper", "refresh") + " && " + sudo("zypper", "dist-upgrade"), nil
			}
			return sudo("zypper", "refresh") + " && " + sudo("zypper", "update"), nil
		case OpUpgradeSecurity:
			// A rolling openSUSE ships no patches: its fixes come with
			// the next snapshot, through dist-upgrade.
			if manager == ZypperDup {
				break
			}
			return sudo("zypper", "patch", "--category", "security"), nil
		case OpRefresh:
			return sudo("zypper", "refresh"), nil
		}
	}
	return "", apperr.New(apperr.InvalidInput, "unknown package manager or action")
}

// Alert is the notify:new payload for pending security fixes; the
// frontend writes the text from kind, as for the other alerts.
type Alert struct {
	ID       string  `json:"id"`
	Level    string  `json:"level"`
	ServerID string  `json:"serverID"`
	Kind     string  `json:"kind"`
	Value    float64 `json:"value"` // number of security fixes
}

// AlertSecurityUpdates is the kind of the alert.
const AlertSecurityUpdates = "security-updates"

// Clear is the notify:clear payload: the id of the notification to dismiss.
type Clear struct {
	ID string `json:"id"`
}

func securityAlertID(serverID string) string {
	return serverID + ":security-updates"
}

// notifySecurity counts the security fixes in inv and tells the frontend
// when that count changed. Inventory calls it, so a refresh in Packages
// and the start-up check share one path.
func (s *Service) notifySecurity(serverID string, inv Inventory) {
	n := 0
	for _, u := range inv.Updates {
		if u.Security {
			n++
		}
	}
	id := securityAlertID(serverID)
	s.mu.Lock()
	prev := s.notified[serverID]
	if n == prev {
		s.mu.Unlock()
		return
	}
	if n == 0 {
		delete(s.notified, serverID)
	} else {
		s.notified[serverID] = n
	}
	s.mu.Unlock()
	if s.emit == nil {
		return
	}
	if n == 0 {
		s.emit.Emit(events.NotifyClear, Clear{ID: id})
		return
	}
	s.emit.Emit(events.NotifyNew, Alert{
		ID: id, Level: "warn", ServerID: serverID,
		Kind: AlertSecurityUpdates, Value: float64(n),
	})
}

// CheckSecurity reads the updates and notifies when security fixes are
// pending. Inventory does the counting, so a later refresh updates or
// clears the same alert. It is quiet on a server without a known package
// manager.
func (s *Service) CheckSecurity(ctx context.Context, serverID string) error {
	_, err := s.Inventory(ctx, serverID)
	var ae *apperr.Error
	if errors.As(err, &ae) && ae.Code == apperr.CmdMissing {
		return nil
	}
	return err
}
