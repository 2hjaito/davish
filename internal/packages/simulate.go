package packages

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Preview is what removing the named packages would take away, as the host says
// it before anything is removed: the packages named, and the ones that go with
// them because they depend on them. A removal Davish runs carries -y, so apt
// takes a dependency away without asking, and a dialog that listed only the
// packages the user picked would promise less than the command does.
type Preview struct {
	// Command is the read-only command that was played on the host.
	Command string `json:"command"`
	// Packages is every package the change would take away, as the host named
	// them (repeated names and architecture suffixes taken off). Empty when
	// Failed: nothing is guessed from the names given.
	Packages []string `json:"packages"`
	// Failed says the host could not say what would go, and Why keeps what it
	// answered instead, so the dialog says that rather than list the named
	// packages as if they were all of them.
	Failed bool   `json:"failed"`
	Why    string `json:"why"`
}

// previewTimeout bounds the simulation: it reads the package lists, and a host
// whose lists are stale asks the network about them first.
const previewTimeout = 2 * time.Minute

// Preview plays a removal on the host with nothing changed, and reads what the
// host said would go. The command is the read-only twin of the one Davish would
// run — same manager, same selector, same names — so it answers about exactly
// what the real command would do (.claude/docs/SECURITY.md: list the affected
// items first, with a command that shares the selector).
//
// Only a removal is played: that is the change that takes away packages nobody
// named. Another op answers an empty Preview, and nothing reaches the host.
//
// A host that cannot say — a manager that needs a transaction and refuses
// without root, a list it cannot read — answers Failed with its own words
// rather than an error, because a dialog can still show what was asked for and
// say plainly that the rest is unknown; the change itself answers its own
// errors when the user goes ahead.
func (s *Service) Preview(ctx context.Context, serverID, manager, op string, names []string) (Preview, error) {
	if op != OpRemove {
		return Preview{}, nil
	}
	line, err := simulationCommand(manager, names)
	if err != nil {
		return Preview{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()
	res, err := s.run.RunLine(ctx, serverID, app, line)
	if err != nil {
		return Preview{Command: line, Failed: true, Why: err.Error()}, nil
	}
	found := parseRemoval(family(manager), string(res.Stdout)+"\n"+string(res.Stderr))
	p := Preview{Command: line, Packages: found}
	if res.Exit != 0 || len(found) == 0 {
		p.Failed = true
		p.Why = refusal(res.Stdout, res.Stderr)
	}
	return p, nil
}

// simulationCommand is the read-only command that plays a removal. Each manager
// has its own way of being asked to act and not to act:
//
//   - apt: -s prints what it would do and does nothing, and needs no root;
//   - dnf and yum: --assumeno answers their own "Is this ok [y/N]: " with no;
//   - zypper: --dry-run resolves and prints, --non-interactive keeps it from
//     stopping at a prompt with nobody to answer;
//   - apk: --simulate prints the lines of the removal it will not make.
func simulationCommand(manager string, names []string) (string, error) {
	for _, n := range names {
		if !packageName.MatchString(n) {
			return "", apperr.New(apperr.InvalidInput, "not a package name")
		}
	}
	if len(names) == 0 {
		return "", apperr.New(apperr.InvalidInput, "nothing named to remove")
	}
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = shellx.Quote(n)
	}
	list := " " + strings.Join(quoted, " ")
	switch family(manager) {
	case Apt:
		return "apt-get -s remove" + list, nil
	case Dnf, Yum:
		return family(manager) + " remove --assumeno" + list, nil
	case Zypper:
		return "zypper --non-interactive --dry-run remove" + list, nil
	case Apk:
		return "apk --simulate del" + list, nil
	}
	return "", apperr.New(apperr.InvalidInput, "unknown package manager or action")
}

// refusal is what the host answered instead of a list, kept to a line or two: a
// dialog says what went wrong, not why apt could not read its lists in full.
func refusal(stdout, stderr []byte) string {
	var kept []string
	for _, block := range []string{string(stderr), string(stdout)} {
		for _, line := range strings.Split(block, "\n") {
			text := strings.TrimSpace(line)
			// apt's own chatter: it says nothing about what would go.
			if text == "" || strings.HasPrefix(text, "Reading ") ||
				strings.HasPrefix(text, "Building ") || strings.HasPrefix(text, "NOTE: ") {
				continue
			}
			kept = append(kept, text)
			if len(kept) == 3 {
				return strings.Join(kept, "\n")
			}
		}
		if len(kept) > 0 {
			return strings.Join(kept, "\n")
		}
	}
	return ""
}

// parseRemoval reads the package names a simulated removal printed, in the
// manager's own words. Manager is the family (zypper-dup reads as zypper).
func parseRemoval(manager, out string) []string {
	switch manager {
	case Apt:
		return uniqueNames(headings(out, "will be REMOVED:", "will be PURGED:"))
	case Dnf, Yum:
		return uniqueNames(dnfRemoval(out))
	case Zypper:
		return uniqueNames(headings(out, "going to be REMOVED:", "going to be PURGED:"))
	case Apk:
		return uniqueNames(apkRemoval(out))
	}
	return nil
}

// headings reads the indented, wrapped list a manager prints under one of its
// headings: the lines below it are names, and a blank line or a line that
// starts the next sentence ends the list. What is matched is the part of the
// heading that says what becomes of the packages, since apt and zypper word the
// rest of the line differently ("2 packages will be REMOVED", "The following
// package is going to be REMOVED").
func headings(out string, parts ...string) []string {
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		matched := false
		for _, p := range parts {
			if strings.Contains(trimmed, p) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		return indentedNames(lines[i+1:])
	}
	return nil
}

// indentedNames reads the names under a heading: every indented line holds some
// of them, wrapped at the terminal's width.
func indentedNames(lines []string) []string {
	var names []string
	for _, line := range lines {
		if strings.TrimSpace(line) == "" || !strings.HasPrefix(line, " ") {
			break
		}
		for _, field := range strings.Fields(line) {
			names = append(names, trimArch(strings.Trim(field, ",")))
		}
	}
	return names
}

// dnfRemoval reads dnf's table: a "Removing:" section lists the packages, then
// the ones that depend on them, one per row, the name in the first column.
func dnfRemoval(out string) []string {
	var names []string
	rows := false
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "Removing:", trimmed == "Removing dependent packages:",
			trimmed == "Removing unused dependencies:":
			rows = true
			continue
		case trimmed == "":
			rows = false
			continue
		}
		if !rows {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			// "Transaction Summary" and the rules end the table.
			rows = false
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		names = append(names, trimArch(fields[0]))
	}
	return names
}

// apkPurging matches the line apk prints for each package it would remove,
// "(3/7) Purging nginx (1.24.0-r15)", which --simulate prints without removing.
// A host that prints the version with the name rather than in brackets is
// handled by apkVersion below.
var apkPurging = regexp.MustCompile(`^\(\d+/\d+\)\s+Purging\s+(\S+)(?:\s+\([^)]*\))?$`)

// apkVersion matches the name apk prints, which carries the version and the
// build: nginx-1.24.0-r15.
var apkVersion = regexp.MustCompile(`^(.+)-[^-]+-r\d+$`)

func apkRemoval(out string) []string {
	var names []string
	for _, line := range strings.Split(out, "\n") {
		m := apkPurging.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		name := m[1]
		if v := apkVersion.FindStringSubmatch(name); v != nil {
			name = v[1]
		}
		names = append(names, name)
	}
	return names
}

// arches are the architecture suffixes a manager may print with a name; the
// package is what the dialog lists, and the suffix is not part of it.
var arches = []string{
	"amd64", "i386", "arm64", "armhf", "armel", "ppc64el", "ppc64le", "s390x",
	"riscv64", "mips64el", "all", "noarch", "x86_64", "aarch64", "i686",
	"armv7hl", "armv6hl", "src",
}

// trimArch takes a ":amd64" off a name that carries one.
func trimArch(name string) string {
	i := strings.LastIndex(name, ":")
	if i <= 0 || i == len(name)-1 {
		return name
	}
	if slices.Contains(arches, name[i+1:]) {
		return name[:i]
	}
	return name
}

// uniqueNames keeps the order the host printed and drops repeats: a package
// listed twice is still one package going.
func uniqueNames(names []string) []string {
	seen := make(map[string]bool, len(names))
	out := names[:0]
	for _, n := range names {
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}
