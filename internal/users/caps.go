package users

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// What the account Davish logs in with may do, read as that account
// (ADR 0057, step 5b): the window dims an app it cannot use, and Services
// offers only the actions sudo allows. Linux still decides; this only keeps
// the window from offering what would fail.

// LineRunner runs a line as the login account, not as root.
type LineRunner interface {
	RunLine(ctx context.Context, serverID, app, line string) (audit.Result, error)
}

// UsePlain gives the service the runner for reads made as the login account.
func (s *Service) UsePlain(r LineRunner) { s.plain = r }

// Sudo is what sudo lets the login account do.
type Sudo string

const (
	// SudoAll is any command as root (a rule for ALL).
	SudoAll Sudo = "all"
	// SudoSome is only the commands listed.
	SudoSome Sudo = "some"
	// SudoUnknown is a sudo that wants a password before it lists the
	// rules: the account has some, Davish cannot tell which, and asks.
	SudoUnknown Sudo = "unknown"
	// SudoNone is no sudo at all.
	SudoNone Sudo = "none"
)

// Caps is what the login account may do.
type Caps struct {
	Root   bool     `json:"root"`
	Groups []string `json:"groups"`
	Sudo   Sudo     `json:"sudo"`
	// Commands are the commands sudo allows when Sudo is some, as sudo -l
	// prints them, such as "/usr/bin/systemctl restart web.service".
	Commands []string `json:"commands"`
	// Podman is set when podman is installed: the Docker window uses it,
	// rootless, without the docker group.
	Podman bool `json:"podman"`
}

// capsLine reads the account's uid, groups and sudo rules. sudo -n never
// waits for a password: when it needs one to list, it says so.
const capsLine = `id -u; id -Gn; command -v podman >/dev/null 2>&1 && echo DAVISH_PODMAN; echo DAVISH_SUDO; LC_ALL=C sudo -n -l 2>&1; echo "DAVISH_RC $?"`

// ReadCaps reads what the login account of serverID may do.
func (s *Service) ReadCaps(ctx context.Context, serverID string) (Caps, error) {
	if s.plain == nil {
		return Caps{}, apperr.New(apperr.Internal, "no runner for the login account")
	}
	res, err := s.plain.RunLine(ctx, serverID, app, capsLine)
	if err != nil {
		return Caps{}, err
	}
	return ParseCaps(string(res.Stdout)), nil
}

var (
	// "    (root) NOPASSWD: /usr/bin/systemctl restart web.service"
	sudoRule = regexp.MustCompile(`^\s+\(([^)]*)\)\s*(?:[A-Z_]+:\s*)*(.+)$`)
)

// ParseCaps reads capsLine's output.
func ParseCaps(out string) Caps {
	c := Caps{Groups: []string{}, Commands: []string{}, Sudo: SudoNone}
	head, sudo, _ := strings.Cut(out, "DAVISH_SUDO\n")
	c.Podman = strings.Contains(head, "DAVISH_PODMAN")
	lines := strings.Split(strings.TrimSpace(head), "\n")
	if len(lines) > 0 {
		uid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
		c.Root = err == nil && uid == 0
	}
	if len(lines) > 1 {
		c.Groups = strings.Fields(lines[1])
	}
	if c.Root {
		c.Sudo = SudoAll
		return c
	}
	rc := ""
	if i := strings.LastIndex(sudo, "DAVISH_RC "); i >= 0 {
		rc = strings.TrimSpace(sudo[i+len("DAVISH_RC "):])
		sudo = sudo[:i]
	}
	low := strings.ToLower(sudo)
	switch {
	case rc != "0" && strings.Contains(low, "password is required"):
		// sudo asks for the password before listing even when there is no
		// rule at all (tried on Ubuntu 24.04). A rule with NOPASSWD would
		// have been listed without one, so only an admin group means a
		// rule that wants the password.
		for _, g := range c.Groups {
			if g == "sudo" || g == "wheel" || g == "admin" {
				c.Sudo = SudoUnknown
			}
		}
		return c
	case rc != "0":
		// "may not run sudo", "not in the sudoers file", no sudo at all.
		return c
	}
	all := false
	for _, l := range strings.Split(sudo, "\n") {
		m := sudoRule.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		cmd := strings.TrimSpace(m[2])
		runAs := strings.ToUpper(m[1])
		for _, part := range strings.Split(cmd, ",") {
			part = strings.TrimSpace(part)
			if part == "ALL" && (strings.Contains(runAs, "ALL") || strings.Contains(runAs, "ROOT")) {
				all = true
			}
			if part != "" && part != "ALL" {
				c.Commands = append(c.Commands, part)
			}
		}
	}
	switch {
	case all:
		c.Sudo, c.Commands = SudoAll, []string{}
	case len(c.Commands) > 0:
		c.Sudo = SudoSome
	}
	return c
}
