// Package puttyimport reads PuTTY's saved sessions so they can be added as
// servers, the way ~/.ssh/config and Ansible inventories are (#271). It only
// reads: on Windows the registry under HKCU\Software\SimonTatham\PuTTY\Sessions,
// elsewhere the files in ~/.putty/sessions. It never writes to PuTTY's
// settings, never copies a key, and never reads a password PuTTY may keep for
// a proxy.
package puttyimport

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/keyfile"
	"davish/internal/sshconfig"
	"davish/internal/store"
)

// Session is one PuTTY SSH session Davish can import.
type Session struct {
	// Name is the session's name as PuTTY shows it, used as the server's.
	Name    string `json:"name"`
	Address string `json:"address"`
	// User is "" when the session sets none; the caller picks the default.
	User string `json:"user"`
	Port int    `json:"port"`
	// KeyFile is the session's private key (.ppk or OpenSSH), as written.
	KeyFile string `json:"keyFile,omitempty"`
	// Notes are codes the import dialog translates: what was left out.
	Notes []string `json:"notes,omitempty"`
}

// Notes on an imported session, and reasons a session is skipped.
const (
	// NoteProxy: the session goes through a proxy, which is not imported.
	NoteProxy = "proxy"
	// NoteTunnel: the session forwards ports, which are not imported.
	NoteTunnel = "tunnel"
	// NoteKeyMissing: the key file the session names is not there.
	NoteKeyMissing = "keyMissing"

	// SkipProtocol: Telnet, serial, raw or rlogin; Davish speaks SSH only.
	SkipProtocol = "protocol"
	// SkipNoHost: the session names no host.
	SkipNoHost = "noHost"
)

// Skipped is a session left out, and why.
type Skipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Sessions is everything found.
type Sessions struct {
	Sessions []Session `json:"sessions"`
	Skipped  []Skipped `json:"skipped"`
}

// maxSessions bounds what one machine's settings may yield.
const maxSessions = 10000

// defaults is PuTTY's own session of default settings, not a server.
const defaults = "Default Settings"

// parse turns one session's settings into a Session, or says why it is
// skipped. get returns a setting as text, "" when it is not set.
func parse(name string, get func(key string) string) (Session, *Skipped) {
	if p := strings.ToLower(strings.TrimSpace(get("Protocol"))); p != "" && p != "ssh" {
		return Session{}, &Skipped{Name: name, Reason: SkipProtocol}
	}
	host := strings.TrimSpace(get("HostName"))
	user := strings.TrimSpace(get("UserName"))
	// PuTTY takes "user@host" in the host field too.
	if at := strings.LastIndex(host, "@"); at >= 0 {
		if user == "" {
			user = host[:at]
		}
		host = host[at+1:]
	}
	if host == "" {
		return Session{}, &Skipped{Name: name, Reason: SkipNoHost}
	}
	port, err := strconv.Atoi(strings.TrimSpace(get("PortNumber")))
	if err != nil || port < 1 || port > 65535 {
		port = 22
	}
	s := Session{Name: name, Address: host, User: user, Port: port}
	if key := strings.TrimSpace(get("PublicKeyFile")); key != "" {
		s.KeyFile = key
		// A path on another machine is not looked at, and reads as missing:
		// on Windows the look alone would send the login hash there.
		if !keyfile.IsLocalPath(key) {
			s.Notes = append(s.Notes, NoteKeyMissing)
		} else if _, err := os.Stat(key); err != nil {
			s.Notes = append(s.Notes, NoteKeyMissing)
		}
	}
	if m := strings.TrimSpace(get("ProxyMethod")); m != "" && m != "0" {
		s.Notes = append(s.Notes, NoteProxy)
	}
	if strings.TrimSpace(get("PortForwardings")) != "" {
		s.Notes = append(s.Notes, NoteTunnel)
	}
	return s, nil
}

// add parses one session into out, leaving out PuTTY's defaults.
func (out *Sessions) add(name string, get func(string) string) {
	if name == defaults || len(out.Sessions)+len(out.Skipped) >= maxSessions {
		return
	}
	s, skip := parse(name, get)
	if skip != nil {
		out.Skipped = append(out.Skipped, *skip)
		return
	}
	out.Sessions = append(out.Sessions, s)
}

// decodeName undoes PuTTY's escaping of session names: a byte outside the
// safe set is written as %XX, a space as %20.
func decodeName(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// Candidate is a session as the import dialog lists it.
type Candidate struct {
	Session
	// Exists is set when a saved server already has this user@host:port.
	Exists bool `json:"exists"`
}

// Listing is what the import dialog shows.
type Listing struct {
	Sessions []Candidate `json:"sessions"`
	Skipped  []Skipped   `json:"skipped"`
}

// List marks which sessions are already saved.
func List(found Sessions, saved []store.Server) Listing {
	cands := sshconfig.Candidates(SSHHosts(found), saved)
	out := Listing{Sessions: make([]Candidate, 0, len(found.Sessions)), Skipped: found.Skipped}
	if out.Skipped == nil {
		out.Skipped = []Skipped{}
	}
	for i, s := range found.Sessions {
		out.Sessions = append(out.Sessions, Candidate{Session: s, Exists: cands[i].Exists})
	}
	return out
}

// SSHHosts turns the sessions into ~/.ssh/config hosts, so they import the
// same way and the same checks apply.
func SSHHosts(found Sessions) []sshconfig.Host {
	out := make([]sshconfig.Host, 0, len(found.Sessions))
	for _, s := range found.Sessions {
		out = append(out, sshconfig.Host{
			Alias:        s.Name,
			HostName:     s.Address,
			User:         s.User,
			Port:         s.Port,
			IdentityFile: s.KeyFile,
		})
	}
	return out
}

// Import saves the named sessions as servers; one already saved with the
// same user@host:port is not saved again.
func Import(ctx context.Context, saver sshconfig.Saver, found Sessions, names []string, localUser string) ([]store.Server, error) {
	for _, n := range names {
		if !slices.ContainsFunc(found.Sessions, func(s Session) bool { return s.Name == n }) {
			return nil, apperr.New(apperr.NotFound, "session "+strconv.Quote(n)+" is not in PuTTY's settings, or cannot be imported")
		}
	}
	return sshconfig.Import(ctx, saver, SSHHosts(found), names, localUser)
}
