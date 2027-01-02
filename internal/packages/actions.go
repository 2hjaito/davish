package packages

import (
	"context"
	"errors"
	"regexp"

	"davish/internal/apperr"
	"davish/internal/events"
	"davish/internal/shellx"
)

// Operations on packages. All of them need root: on an SSH host they are
// typed into a terminal for the user to run (.claude/docs/SECURITY.md), and
// on a host with no terminal Run runs them as root through sudo.Keeper.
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
//
// It is the command a person would type, so it asks what a package manager
// asks: that is what a terminal is for. Run has no terminal and uses PlanRun.
func PlanAction(manager, op string, names []string, root bool) (string, error) {
	return plan(manager, op, names, root, false)
}

// PlanRun is PlanAction for the case where Davish runs the command itself and
// nobody is at the keyboard to answer it (Run). Every manager is told, in its
// own flags, not to ask:
//
//   - apt: -y for its own "Do you want to continue?", and the two dpkg options
//     that make a changed configuration file keep the copy already on the
//     disk (--force-confdef takes dpkg's own default, --force-confold makes
//     that default "keep"), which is what a terminal asks about. debconf is
//     given no screen to draw: DEBIAN_FRONTEND=noninteractive, and
//     APT_LISTCHANGES_FRONTEND=none so the list of changed files is printed
//     instead of offered;
//   - dnf and yum: -y;
//   - zypper: --non-interactive;
//   - apk: --no-progress, since it has nothing else to ask.
//
// Anything a manager still reports about a file — dpkg says which
// configuration file it kept — stays in the output: it is not hidden here,
// only answered.
func PlanRun(manager, op string, names []string, root bool) (string, error) {
	return plan(manager, op, names, root, true)
}

// plan builds the command line for op. own says Davish runs it rather than a
// person typing it into a terminal, so nothing may ask anything: see PlanRun
// for what each manager is told. With own false the line is exactly what a
// person would type, byte for byte, as it was before PlanRun existed.
func plan(manager, op string, names []string, root bool, own bool) (string, error) {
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

	// env puts what a manager needs in front of it, for own only: with a
	// person at the keyboard there is a terminal to answer debconf, and the
	// line stays the one they would type. It goes inside sudo, which clears
	// the environment, so a variable set outside it would never arrive.
	env := func(args []string) []string {
		if !own {
			return args
		}
		return append([]string{"env", "DEBIAN_FRONTEND=noninteractive", "APT_LISTCHANGES_FRONTEND=none"}, args...)
	}
	// run is one command as root: the program, its arguments, then the names,
	// with the environment when Davish runs it.
	run := func(program string, args ...string) string {
		all := append([]string{program}, args...)
		all = append(all, names...)
		return sudo(env(all)...)
	}
	// The flags each manager gets when nobody can answer it; none otherwise.
	var aptFlags, rpmFlags, apkFlags, zypperFlags []string
	if own {
		aptFlags = []string{"-y", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}
		rpmFlags = []string{"-y"}
		apkFlags = []string{"--no-progress"}
		zypperFlags = []string{"--non-interactive"}
	}
	// apt-get takes its options after the command; zypper and apk only before
	// theirs, which is where their flags go below.
	apt := func(verb string, extra ...string) string {
		args := append([]string{verb}, extra...)
		return run("apt-get", append(args, aptFlags...)...)
	}
	rpm := func(verb string, extra ...string) string {
		args := append([]string{verb}, extra...)
		return run(manager, append(args, rpmFlags...)...)
	}
	apk := func(verb string, extra ...string) string {
		args := append([]string{}, apkFlags...)
		args = append(args, verb)
		return run("apk", append(args, extra...)...)
	}
	zypper := func(verb string, extra ...string) string {
		args := append([]string{}, zypperFlags...)
		args = append(args, verb)
		return run("zypper", append(args, extra...)...)
	}

	switch manager {
	case Apt:
		switch op {
		case OpInstall:
			return apt("install"), nil
		case OpRemove:
			return apt("remove"), nil
		case OpUpgrade, OpUpgradeSecurity:
			return apt("install", "--only-upgrade"), nil
		case OpUpgradeAll:
			// Without --with-new-pkgs, apt says "kept back" for anything that
			// arrives as a new package — a kernel, most visibly — and "Update
			// all" reports success while leaving it behind. It still will not
			// remove anything: that is dist-upgrade's business, and not a
			// button that promises to be safe.
			return apt("update") + " && " + apt("upgrade", "--with-new-pkgs"), nil
		case OpRefresh:
			return apt("update"), nil
		}
	case Dnf, Yum:
		switch op {
		case OpInstall:
			return rpm("install"), nil
		case OpRemove:
			return rpm("remove"), nil
		case OpUpgrade:
			return rpm("upgrade"), nil
		case OpUpgradeAll:
			return rpm("upgrade"), nil
		case OpUpgradeSecurity:
			return rpm("upgrade", "--security"), nil
		case OpRefresh:
			return rpm("makecache"), nil
		}
	case Apk:
		switch op {
		case OpInstall:
			return apk("add"), nil
		case OpRemove:
			return apk("del"), nil
		case OpUpgrade, OpUpgradeSecurity:
			return apk("add", "-u"), nil
		case OpUpgradeAll:
			return apk("update") + " && " + apk("upgrade"), nil
		case OpRefresh:
			return apk("update"), nil
		}
	case Zypper, ZypperDup:
		switch op {
		case OpInstall:
			return zypper("install"), nil
		case OpRemove:
			return zypper("remove"), nil
		case OpUpgrade:
			return zypper("update"), nil
		case OpUpgradeAll:
			if manager == ZypperDup {
				return zypper("refresh") + " && " + zypper("dist-upgrade"), nil
			}
			return zypper("refresh") + " && " + zypper("update"), nil
		case OpUpgradeSecurity:
			// A rolling openSUSE ships no patches: its fixes come with
			// the next snapshot, through dist-upgrade.
			if manager == ZypperDup {
				break
			}
			return zypper("patch", "--category", "security"), nil
		case OpRefresh:
			return zypper("refresh"), nil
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
