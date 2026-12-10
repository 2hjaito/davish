// Package shellx builds shell command lines that are safe to send to a
// remote POSIX shell. Never build commands with fmt.Sprintf.
package shellx

import (
	"regexp"
	"strings"
)

// safe matches words that need no quoting in a POSIX shell.
var safe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// Quote returns s as a single shell word.
//
// Runs of ordinary characters sit in single quotes. A single quote is
// written outside them as \'. So is a backslash that is followed by a quote,
// by another backslash or by nothing, as \\: POSIX shells and fish read
// those the same, while inside single quotes fish still treats \' and \\
// as escapes, so a name ending in a backslash would run past the closing
// quote there. sshd hands a command to the user's login shell, which can be
// fish. Any other backslash stays in the quotes, where both read it as is,
// so a systemd unit such as a\x2db.service stays readable.
func Quote(s string) string {
	if s == "" {
		return "''"
	}
	if safe.MatchString(s) {
		return s
	}
	runes := []rune(s)
	var b strings.Builder
	open := false
	for i, r := range runes {
		outside := r == '\'' ||
			(r == '\\' && (i+1 == len(runes) || runes[i+1] == '\'' || runes[i+1] == '\\'))
		if outside {
			if open {
				b.WriteByte('\'')
				open = false
			}
			b.WriteByte('\\')
			b.WriteRune(r)
			continue
		}
		if !open {
			b.WriteByte('\'')
			open = true
		}
		b.WriteRune(r)
	}
	if open {
		b.WriteByte('\'')
	}
	return b.String()
}

// Command is a program and its arguments, quoted only when rendered.
type Command struct {
	args []string
}

// Cmd creates a Command. Every argument, including name, is quoted.
func Cmd(name string, args ...string) Command {
	return Command{args: append([]string{name}, args...)}
}

// Args returns a copy of the raw, unquoted arguments.
func (c Command) Args() []string {
	return append([]string(nil), c.args...)
}

// String renders the command line for the remote shell.
func (c Command) String() string {
	quoted := make([]string, len(c.args))
	for i, a := range c.args {
		quoted[i] = Quote(a)
	}
	return strings.Join(quoted, " ")
}

// InDir renders c to run inside dir: "cd -- dir && c". If dir cannot be
// entered, c does not run.
func InDir(dir string, c Command) string {
	return Cmd("cd", "--", dir).String() + " && " + c.String()
}
