// Package hostimport reads the servers other SSH apps keep, so they can be
// added to Davish without typing them again. It only reads: it never writes
// to another app's settings, never copies a key, and never reads a password,
// even an encrypted one. PuTTY has its own package, internal/puttyimport.
package hostimport

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"davish/internal/apperr"
	"davish/internal/sshconfig"
	"davish/internal/store"
)

// Session is one saved SSH connection Davish can import.
type Session struct {
	// ID is the other app's own id for the connection: names may repeat
	// across folders.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Group is the folder it sits in, "" at the top; nested folders are
	// joined with " / ".
	Group   string `json:"group,omitempty"`
	Address string `json:"address"`
	// User is "" when the connection sets none; the caller picks the default.
	User string `json:"user"`
	Port int    `json:"port"`
	// KeyFile is a private key file on this computer, as written.
	KeyFile string `json:"keyFile,omitempty"`
	// Password is set when the connection logs in with a password: it is
	// saved with password login and asked for when it connects.
	Password bool `json:"password,omitempty"`
	// Notes are codes the import dialog translates: what was left out.
	Notes []string `json:"notes,omitempty"`
}

// Notes on an imported session, and reasons a session is skipped.
const (
	// NotePassword: the other app's saved password is not imported.
	NotePassword = "password"
	// NoteKeyInApp: the key is kept inside the other app, not in a file;
	// it is not imported.
	NoteKeyInApp = "keyInApp"

	// SkipProtocol: not SSH (remote desktop, Telnet, serial…).
	SkipProtocol = "protocol"
	// SkipNoHost: the connection names no host.
	SkipNoHost = "noHost"
)

// Skipped is a connection left out, and why.
type Skipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Sessions is everything found in one place.
type Sessions struct {
	// Dir is the folder that was read, for the dialog to show.
	Dir      string    `json:"dir"`
	Sessions []Session `json:"sessions"`
	Skipped  []Skipped `json:"skipped"`
}

// maxSessions bounds what one folder may yield.
const maxSessions = 10000

// Limits of a saved server (internal/store): bytes for the name, characters
// for the group.
const (
	maxName  = 64
	maxGroup = 40
)

// Candidate is a session as the import dialog lists it.
type Candidate struct {
	Session
	// Exists is set when a saved server already has this user@host:port.
	Exists bool `json:"exists"`
}

// Listing is what the import dialog shows.
type Listing struct {
	Dir      string      `json:"dir"`
	Sessions []Candidate `json:"sessions"`
	Skipped  []Skipped   `json:"skipped"`
}

// List marks which sessions are already saved; a session with no user
// logs in as localUser.
func List(found Sessions, saved []store.Server, localUser string) Listing {
	cands := sshconfig.Candidates(SSHHosts(found, localUser), saved)
	out := Listing{Dir: found.Dir, Sessions: make([]Candidate, 0, len(found.Sessions)), Skipped: found.Skipped}
	if out.Skipped == nil {
		out.Skipped = []Skipped{}
	}
	for i, s := range found.Sessions {
		out.Sessions = append(out.Sessions, Candidate{Session: s, Exists: cands[i].Exists})
	}
	return out
}

// SSHHosts turns the sessions into ~/.ssh/config hosts, so they import the
// same way and the same checks apply. The alias is the session's id, which
// is unique; the name goes along as the server's. A session with no user
// logs in as localUser, as ssh would.
func SSHHosts(found Sessions, localUser string) []sshconfig.Host {
	out := make([]sshconfig.Host, 0, len(found.Sessions))
	for _, s := range found.Sessions {
		user := s.User
		if user == "" {
			user = localUser
		}
		out = append(out, sshconfig.Host{
			Alias:        s.ID,
			Name:         fitName(s.Name, s.Address),
			Group:        fitGroup(s.Group),
			HostName:     s.Address,
			User:         user,
			Port:         s.Port,
			IdentityFile: s.KeyFile,
			AskPassword:  s.Password,
		})
	}
	return out
}

// Import saves the sessions with the given ids as servers; one already saved
// with the same user@host:port is not saved again.
func Import(ctx context.Context, saver sshconfig.Saver, found Sessions, ids []string, localUser string) ([]store.Server, error) {
	for _, id := range ids {
		if !slices.ContainsFunc(found.Sessions, func(s Session) bool { return s.ID == id }) {
			return nil, apperr.New(apperr.NotFound, "connection "+strconv.Quote(id)+" is not in the folder, or cannot be imported")
		}
	}
	return sshconfig.Import(ctx, saver, SSHHosts(found, localUser), ids, localUser)
}

// fitName makes name a valid server name: one line, at most maxName bytes,
// cut on a character boundary; the address when there is no name.
func fitName(name, address string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = address
	}
	return cut(name, maxName)
}

// fitGroup makes a folder path a valid group: when it is longer than
// maxGroup characters the innermost folders are kept, since they say most
// about the server.
func fitGroup(group string) string {
	group = strings.Join(strings.Fields(group), " ")
	if utf8.RuneCountInString(group) <= maxGroup {
		return group
	}
	parts := strings.Split(group, " / ")
	for len(parts) > 1 {
		parts = parts[1:]
		if g := strings.Join(parts, " / "); utf8.RuneCountInString(g) <= maxGroup {
			return g
		}
	}
	return string([]rune(parts[0])[:maxGroup])
}

// cut shortens s to at most n bytes without splitting a character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// cleanText drops control characters and folds runs of spaces, for text
// read from another app's files.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
