package security

import (
	"context"
	"strings"

	"davish/internal/apperr"
)

// Turning ufw on and off (#325). Turning it on can cut the SSH login, so
// Davish checks a rule surely lets that login in first, and the command
// then goes to Terminal, where ufw asks its own question. Turning it off
// locks no one out and runs as the other actions do.

// UFWEnableCommand is what Terminal gets to turn ufw on: ufw asks there
// whether to go on, since it may disrupt SSH connections.
const UFWEnableCommand = "sudo ufw enable"

// ufwDisableLine turns ufw off, without sudo. The rules stay.
const ufwDisableLine = "ufw disable"

// EnableCheck is what Davish knows before ufw is turned on.
type EnableCheck struct {
	// SSHAllowed is set when a rule surely lets the SSH login in, or when
	// incoming connections are allowed by default.
	SSHAllowed bool `json:"sshAllowed"`
	// SSHPort is the port the login came in on, 0 when unknown.
	SSHPort int `json:"sshPort"`
	// DefaultIncoming is ufw's default for incoming connections: deny,
	// reject, allow, or "" when unknown.
	DefaultIncoming string `json:"defaultIncoming"`
	// Command is what Terminal gets once the user confirms.
	Command string `json:"command"`
}

// defaultPolicyLine prints ufw's default incoming policy; the file is
// readable without root.
const defaultPolicyLine = `sed -n 's/^DEFAULT_INPUT_POLICY="\{0,1\}\([A-Z]*\)"\{0,1\}.*/\1/p' /etc/default/ufw 2>/dev/null | head -n 1`

// incomingPolicy turns DROP, REJECT or ACCEPT into ufw's words.
func incomingPolicy(s string) string {
	switch strings.TrimSpace(s) {
	case "DROP":
		return "deny"
	case "REJECT":
		return "reject"
	case "ACCEPT":
		return "allow"
	}
	return ""
}

// sshAllowedBy tells whether a rule in added surely lets the login in.
func sshAllowedBy(added []string, l sshLink) bool {
	for _, line := range added {
		if r, err := parseRule(line); err == nil && r.grantsSSH(l) == grantsSurely {
			return true
		}
	}
	return false
}

// CheckEnable reads what turning ufw on would do to the SSH login. viaSudo
// is whether reading the rules goes through sudo (the login is not root).
func (s *Service) CheckEnable(ctx context.Context, serverID string, viaSudo bool) (EnableCheck, error) {
	added, err := s.addedRules(ctx, serverID, viaSudo)
	if err != nil {
		return EnableCheck{}, err
	}
	var link sshLink
	if res, err := s.run.RunLine(ctx, serverID, app, sshConnectionLine); err == nil && res.Exit == 0 {
		link = parseSSHConnection(string(res.Stdout))
	}
	c := EnableCheck{SSHPort: link.port, Command: UFWEnableCommand}
	if res, err := s.run.RunLine(ctx, serverID, app, defaultPolicyLine); err == nil && res.Exit == 0 {
		c.DefaultIncoming = incomingPolicy(string(res.Stdout))
	}
	c.SSHAllowed = c.DefaultIncoming == "allow" || sshAllowedBy(added, link)
	return c, nil
}

// PlanDisableUFW gives the command that turns ufw off.
func PlanDisableUFW(root bool) Plan {
	p := Plan{Command: "sudo -n " + ufwDisableLine, Terminal: "sudo " + ufwDisableLine}
	if root {
		p.Command = ufwDisableLine
	}
	return p
}

// DisableUFW runs command, which must be what PlanDisableUFW gave.
func (s *Service) DisableUFW(ctx context.Context, serverID, command string) error {
	asRoot, withSudo := PlanDisableUFW(true), PlanDisableUFW(false)
	if command != asRoot.Command && command != withSudo.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	return s.runPlanned(ctx, serverID, asRoot, withSudo, command)
}
