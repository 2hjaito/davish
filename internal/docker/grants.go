package docker

import (
	"strconv"
	"strings"
)

// What the Users app may let an account run by sudo on one container
// (ADR 0060). The Docker window runs these very arguments, so a sudoers
// rule written from them matches the command it runs: one place for both,
// never two copies that drift apart.
const (
	GrantLogs    = "logs"
	GrantStart   = ActionStart
	GrantStop    = ActionStop
	GrantRestart = ActionRestart
)

// GrantActions lists the grantable actions, in the order they are written.
// Never inspect (it prints the environment, often passwords), exec, run,
// cp, pull or rm: each of those is root.
var GrantActions = []string{GrantLogs, GrantStart, GrantStop, GrantRestart}

// ListArgs lists every container; granted with any container.
func ListArgs() []string {
	return []string{"ps", "-a", "--no-trunc", "--format", "{{json .}}"}
}

// LogsArgs reads the last LogLines lines of name.
func LogsArgs(name string) []string {
	return []string{"logs", "--tail", strconv.Itoa(LogLines), "--timestamps", name}
}

// GrantArgs is what action runs on name, after the docker binary.
func GrantArgs(action, name string) []string {
	if action == GrantLogs {
		return LogsArgs(name)
	}
	return []string{action, name}
}

// ParseGrant reads a sudoers rule's arguments back into the action and the
// container, comparing with GrantArgs so the two never disagree.
func ParseGrant(args string) (action, name string, ok bool) {
	f := strings.Fields(args)
	if len(f) < 2 {
		return "", "", false
	}
	name = f[len(f)-1]
	if CheckName(name) != nil {
		return "", "", false
	}
	for _, a := range GrantActions {
		if strings.Join(GrantArgs(a, name), " ") == args {
			return a, name, true
		}
	}
	return "", "", false
}
