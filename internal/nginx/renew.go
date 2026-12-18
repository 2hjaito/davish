package nginx

import (
	"context"
	"slices"
	"strings"

	"davish/internal/shellx"
)

// The systemd timers certbot's packages install: Debian and Ubuntu,
// Fedora and RHEL, and the snap.
var renewTimers = []string{"certbot.timer", "certbot-renew.timer", "snap.certbot.renew.timer"}

// RenewCronFile is the cron file Davish writes when a server has no timer.
const RenewCronFile = "/etc/cron.d/davish-certbot-renew"

// The cron files that already renew: the Debian package's, and Davish's.
var renewCronFiles = []string{"/etc/cron.d/certbot", RenewCronFile}

// How automatic renewal is set up.
const (
	RenewTimer   = "timer"   // a certbot timer is enabled
	RenewCron    = "cron"    // a cron file runs certbot renew
	RenewOff     = "off"     // neither: certificates expire unless renewed by hand
	RenewUnknown = "unknown" // no systemd and no /etc/cron.d to look at
)

// Renew is whether certificates renew on their own on a server. It is read
// without root: a line in root's own crontab cannot be seen, so "off" can
// be wrong there; the dry run tells for sure.
type Renew struct {
	// Certbot is false when certbot is not installed: nothing to renew with.
	Certbot bool   `json:"certbot"`
	State   string `json:"state"`
	// Timer is the timer unit found, enabled or not.
	Timer string `json:"timer,omitempty"`
	// Next is when the timer runs next, as systemd prints it.
	Next string `json:"next,omitempty"`
	// Cron is the cron file that renews.
	Cron string `json:"cron,omitempty"`
	// Enable is the command that turns renewal on, for a terminal; empty
	// when it is on, or when Davish knows no way on this server.
	Enable string `json:"enable,omitempty"`
	// DryRun tests renewal without changing anything, for a terminal.
	DryRun string `json:"dryRun"`
}

// renewProbe reads, without root, which certbot timers exist and their
// state, whether certbot is installed, and whether /etc/cron.d exists. Each
// part prints a marked line, so a missing systemctl changes nothing else.
var renewProbe = "command -v certbot >/dev/null 2>&1 && echo certbot=yes; " +
	"[ -d /etc/cron.d ] && echo crond=yes; " +
	"command -v systemctl >/dev/null 2>&1 && systemctl show --property=Id,LoadState,UnitFileState,ActiveState,NextElapseUSecRealtime -- " +
	strings.Join(renewTimers, " ") + " 2>/dev/null; true"

// RenewStatus tells whether the certificates of serverID renew on their own.
func (s *Service) RenewStatus(ctx context.Context, serverID string) (Renew, error) {
	res, err := s.run.RunLine(ctx, serverID, app, renewProbe)
	if err != nil {
		return Renew{}, err
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Renew{}, err
	}
	cron := ""
	for _, f := range renewCronFiles {
		// Unreadable or missing alike: only a file seen counts.
		if _, err := sc.Stat(f); err == nil {
			cron = f
			break
		}
	}
	return parseRenew(string(res.Stdout), cron), nil
}

// timerState is one unit of systemctl show.
type timerState struct {
	id, load, file, active, next string
}

func parseTimers(out string) []timerState {
	var units []timerState
	var cur timerState
	flush := func() {
		if cur.id != "" {
			units = append(units, cur)
		}
		cur = timerState{}
	}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			flush()
			continue
		}
		switch k {
		case "Id":
			if cur.id != "" {
				flush()
			}
			cur.id = v
		case "LoadState":
			cur.load = v
		case "UnitFileState":
			cur.file = v
		case "ActiveState":
			cur.active = v
		case "NextElapseUSecRealtime":
			cur.next = v
		}
	}
	flush()
	return units
}

// parseRenew reads renewProbe's output, with cron the renewing cron file
// found, if any.
func parseRenew(out, cron string) Renew {
	r := Renew{DryRun: shellx.Cmd("sudo", "certbot", "renew", "--dry-run").String()}
	hasCrond := false
	for _, line := range strings.Split(out, "\n") {
		switch strings.TrimSpace(line) {
		case "certbot=yes":
			r.Certbot = true
		case "crond=yes":
			hasCrond = true
		}
	}
	var present *timerState
	for _, u := range parseTimers(out) {
		if u.load != "loaded" || !isRenewTimer(u.id) {
			continue
		}
		if u.active == "active" {
			r.State, r.Timer, r.Next = RenewTimer, u.id, u.next
			return r
		}
		if present == nil {
			present = &u
		}
	}
	if cron != "" {
		r.State, r.Cron = RenewCron, cron
		return r
	}
	switch {
	case present != nil:
		// The package installed a timer and left it off (Fedora does).
		r.State, r.Timer = RenewOff, present.id
		r.Enable = shellx.Cmd("sudo", "systemctl", "enable", "--now", present.id).String()
	case hasCrond:
		r.State = RenewOff
		r.Enable = renewCronCommand()
	default:
		r.State = RenewUnknown
	}
	return r
}

func isRenewTimer(id string) bool { return slices.Contains(renewTimers, id) }

// renewCronLines is the cron file: twice a day, as certbot suggests, at a
// fixed odd minute. certbot renews only what is due, and its nginx
// installer reloads nginx after a renewal.
var renewCronLines = []string{
	"# Written by Davish: renews Let's Encrypt certificates that are due.",
	"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin",
	"17 3,15 * * * root certbot -q renew",
}

// renewCronCommand writes RenewCronFile and never replaces one.
func renewCronCommand() string {
	return shellx.Cmd("sudo", "sh", "-c", renewCronScript(RenewCronFile)).String()
}

// renewCronScript writes the cron lines to file. With noclobber the shell
// refuses a name that exists, a link included.
func renewCronScript(file string) string {
	return "set -C; umask 022; printf '%s\\n' " + quoteAll(renewCronLines) + " > " + shellx.Quote(file)
}

func quoteAll(lines []string) string {
	q := make([]string, len(lines))
	for i, l := range lines {
		q[i] = shellx.Quote(l)
	}
	return strings.Join(q, " ")
}
