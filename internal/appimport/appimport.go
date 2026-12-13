// Package appimport reads the SSH connections other apps keep, Tabby's
// config.yaml, Voltius's exports and FinalShell's data folder, so they can be added as servers the way
// ~/.ssh/config and PuTTY sessions are (#355). It only reads: it never writes
// to another app's files and never copies a key. It decodes no password,
// even from an export it decrypts, unless the user asks to bring a Voltius
// export's passwords along (#459); those go only to the keychain entry of a
// server the import adds. Each reader fills a Sessions; List and Import
// check them as the store would and save them through sshconfig.Import,
// jump hosts first.
package appimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"davish/internal/apperr"
	"davish/internal/sshconfig"
	"davish/internal/store"
)

// Session is one saved SSH connection of another app.
type Session struct {
	// ID is the app's own id for the connection, which the dialog picks by:
	// names may repeat across folders.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Group is the folder it sits in, "" at the top; nested folders are
	// joined with " / " (FolderPath).
	Group   string `json:"group,omitempty"`
	Address string `json:"address"`
	// User is "" when the connection sets none, until List or Import fill in
	// the local user.
	User string `json:"user"`
	Port int    `json:"port"`
	// KeyFile is a private key file on this computer, as written.
	KeyFile string `json:"keyFile,omitempty"`
	// Password is set when the connection logs in with a password: it is
	// saved with password login, and asked for when it connects unless the
	// import brings its password along (PasswordImported).
	Password bool `json:"password,omitempty"`
	// PasswordImported is set when the user asked for passwords and the
	// export holds this connection's: the import puts it in the keychain.
	PasswordImported bool `json:"passwordImported,omitempty"`
	// ProxyCommand is carried over as written; Davish runs it only once the
	// user confirms it (ADR 0031).
	ProxyCommand string `json:"proxyCommand,omitempty"`
	// Jump holds the ids of the hosts it connects through, first hop first:
	// entries of Sessions or of Hops.
	Jump []string `json:"-"`
	// Via is set by List: the names of the hosts it connects through.
	Via string `json:"via,omitempty"`
	// Notes are codes the import dialog translates: what was left out.
	Notes []string `json:"notes,omitempty"`

	// password is the one PasswordImported announces; never encoded.
	password password
}

// Notes on an imported session, and reasons a session is skipped.
const (
	// NotePassword: it logs in with a password, which is not imported;
	// Davish asks for it when it connects. Left out when it is imported.
	NotePassword = "password"
	// NoteKeyInApp: its key is kept inside the other app, not in a file.
	NoteKeyInApp = "keyInApp"
	// NoteKeyMissing: the key file it names is not there.
	NoteKeyMissing = "keyMissing"
	// NoteMoreKeys: it names several key files; only the first is used.
	NoteMoreKeys = "moreKeys"
	// NoteProxy: it goes through a SOCKS or HTTP proxy, which is not imported,
	// or its proxy command is one Davish had to drop.
	NoteProxy = "proxy"
	// NoteTunnel: it forwards ports, which are not imported.
	NoteTunnel = "tunnel"
	// NoteKnock: Voltius port knocking, not imported.
	NoteKnock = "knock"
	// NoteNetbird: Voltius NetBird login, not imported.
	NoteNetbird = "netbird"
	// NoteJumpMissing: its jump host cannot be found or saved, or the jumps
	// loop or run too long; it is imported without one.
	NoteJumpMissing = "jumpMissing"

	// SkipProtocol: not SSH (serial, Telnet, files…).
	SkipProtocol = "protocol"
	// SkipNoHost: the connection names no host.
	SkipNoHost = "noHost"
	// SkipBadHost: Davish cannot save the host as written (Detail).
	SkipBadHost = "badHost"
	// SkipBadUser: Davish cannot save the user as written (Detail).
	SkipBadUser = "badUser"
)

// Skipped is a connection left out, and why.
type Skipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	// Detail is the host or user Davish refused, for badHost and badUser.
	Detail string `json:"detail,omitempty"`
}

// Sessions is everything a reader found in one file.
type Sessions struct {
	// Path is the file that was read, for the dialog to show.
	Path     string    `json:"path"`
	Sessions []Session `json:"sessions"`
	// Hops are jump hosts that are not connections of their own (a Voltius
	// hop written in place): saved when a session needs them, never listed.
	Hops    []Session `json:"-"`
	Skipped []Skipped `json:"skipped"`
	// Passwords is set when the reader was asked for passwords, whether or
	// not it found any, so a kept copy is not used for an import that
	// asks otherwise (Memo).
	Passwords bool `json:"-"`
}

// Candidate is a session as the import dialog lists it.
type Candidate struct {
	Session
	// Exists is set when a saved server already has this user@host:port.
	Exists bool `json:"exists"`
}

// Listing is what the import dialog shows.
type Listing struct {
	Path     string      `json:"path"`
	Sessions []Candidate `json:"sessions"`
	Skipped  []Skipped   `json:"skipped"`
}

// Limits of a saved server (internal/store): bytes for the name, characters
// for the group.
const (
	maxName  = 64
	maxGroup = 40
)

// maxHops is sshconfig.Import's limit on a jump chain; a longer one would
// stop the import halfway.
const maxHops = 8

// List checks the sessions as the store would, moving the ones it would
// refuse to Skipped, and marks which are already saved. A session with no
// user logs in as localUser.
func List(found Sessions, saved []store.Server, localUser string) Listing {
	p := prepare(found, localUser)
	passwords := passwordsByLogin(p.Sessions)
	hosts := make([]sshconfig.Host, 0, len(p.Sessions))
	for i, s := range p.Sessions {
		hosts = append(hosts, sshHost(s))
		// Marked only where Import would save it.
		if s.PasswordImported && passwords[loginOf(s)] == nil {
			p.Sessions[i].PasswordImported, p.Sessions[i].password = false, nil
			p.Sessions[i].Notes = addNote(s.Notes, NotePassword)
		}
	}
	cands := sshconfig.Candidates(hosts, saved)
	out := Listing{Path: p.Path, Sessions: make([]Candidate, 0, len(p.Sessions)), Skipped: p.Skipped}
	for i, s := range p.Sessions {
		out.Sessions = append(out.Sessions, Candidate{Session: s, Exists: cands[i].Exists})
	}
	return out
}

// Keychain is where Import puts the passwords it brings along:
// store.Secrets.
type Keychain interface {
	Set(serverID string, kind store.SecretKind, value string) error
}

// Import saves the sessions with the given ids as servers, and the jump hosts
// they need; one already saved with the same user@host:port is reused, not
// saved again. Each server it adds with password login gets the password
// its session brought along, if any, in keys (nil when found holds none). It
// returns the servers it added.
func Import(ctx context.Context, saver sshconfig.Saver, keys Keychain, found Sessions, ids []string, localUser string) ([]store.Server, error) {
	p := prepare(found, localUser)
	passwords := passwordsByLogin(p.Sessions)
	if hasPassword(passwords) && keys == nil {
		return nil, apperr.New(apperr.Internal, "no keychain to save the passwords in")
	}
	hosts := make([]sshconfig.Host, 0, len(p.Sessions)+len(p.Hops))
	listed := make(map[string]bool, len(p.Sessions))
	for _, s := range p.Sessions {
		hosts = append(hosts, sshHost(s))
		listed[s.ID] = true
	}
	for _, h := range p.Hops {
		hosts = append(hosts, sshHost(h))
	}
	aliases := make([]string, 0, len(ids))
	for _, id := range ids {
		if !listed[id] {
			return nil, apperr.New(apperr.NotFound, "connection "+strconv.Quote(id)+" is not in the file, or cannot be imported")
		}
		aliases = append(aliases, alias(id))
	}
	added, err := sshconfig.Import(ctx, saver, hosts, aliases, localUser)
	// Servers added before an error exist now: they get their passwords too.
	if perr := savePasswords(keys, passwords, added); err == nil {
		err = perr
	}
	return added, err
}

// login is a server as sshconfig.Import tells them apart.
type login struct {
	user, host string
	port       int
}

func loginOf(s Session) login { return login{s.User, s.Address, s.Port} }

// passwordsByLogin maps the user@host:port of each prepared session that
// logs in with a password to the password it brought along, nil for none.
// Davish saves one server for a user@host:port and cannot tell whose it
// is, so sessions that share one get nil unless they all bring the same
// password; one that brings none counts as a different one, since it may
// be another machine behind another jump host.
func passwordsByLogin(sessions []Session) map[login]password {
	out := map[login]password{}
	for _, s := range sessions {
		if !s.Password {
			continue
		}
		k := loginOf(s)
		prev, seen := out[k]
		if !seen {
			out[k] = s.password
		} else if prev == nil || s.password == nil || prev.reveal() != s.password.reveal() {
			out[k] = nil
		}
	}
	return out
}

func hasPassword(passwords map[login]password) bool {
	for _, pw := range passwords {
		if pw != nil {
			return true
		}
	}
	return false
}

// savePasswords puts in keys the password of each added server that logs
// in with one. A failure does not stop the others; the error counts them
// and never holds a password.
func savePasswords(keys Keychain, passwords map[login]password, added []store.Server) error {
	var failed []error
	for _, srv := range added {
		pw := passwords[login{srv.User, srv.Host, srv.Port}]
		if srv.Auth != store.AuthPassword || pw == nil {
			continue
		}
		if err := keys.Set(srv.ID, store.SecretPassword, pw.reveal()); err != nil {
			failed = append(failed, err)
		}
	}
	if len(failed) == 0 {
		return nil
	}
	return apperr.Wrap(apperr.ImportPasswordsNotSaved,
		strconv.Itoa(len(failed))+" passwords could not be saved in the keychain", errors.Join(failed...))
}

// FolderPath joins nested folder names, outermost first, into a group.
func FolderPath(names []string) string {
	parts := make([]string, 0, len(names))
	for _, n := range names {
		if n = cleanText(n); n != "" {
			parts = append(parts, n)
		}
	}
	return strings.Join(parts, " / ")
}

// prepare turns found into what is listed and imported: each session and
// hop fitted as the store would save it, the ones it would refuse left out
// (sessions to Skipped), and every jump either kept whole or dropped with a
// note. found itself is left as it is.
func prepare(found Sessions, localUser string) Sessions {
	out := Sessions{
		Path:      found.Path,
		Sessions:  make([]Session, 0, len(found.Sessions)),
		Skipped:   append(make([]Skipped, 0, len(found.Skipped)), found.Skipped...),
		Passwords: found.Passwords,
	}
	seen := map[string]bool{}
	for _, s := range found.Sessions {
		s = fit(s, localUser)
		// Renamed before the check: a refused first copy keeps its id, so
		// a later one never inherits the jumps that name it.
		s.ID = uniqueID(s.ID, seen)
		if skip := refused(&s); skip != nil {
			out.Skipped = append(out.Skipped, *skip)
			continue
		}
		out.Sessions = append(out.Sessions, s)
	}
	for _, h := range found.Hops {
		h = fit(h, localUser)
		h.ID = uniqueID(h.ID, seen)
		if refused(&h) == nil {
			out.Hops = append(out.Hops, h)
		}
	}
	wireJumps(out.Sessions, out.Hops)
	return out
}

// fit cleans what the store would clean or refuse: spaces around the host,
// brackets around an IPv6 address, the user, the name and the group.
func fit(s Session, localUser string) Session {
	s.Address = strings.TrimSpace(s.Address)
	if n := len(s.Address); n >= 2 && s.Address[0] == '[' && s.Address[n-1] == ']' {
		s.Address = s.Address[1 : n-1]
	}
	if s.User = strings.TrimSpace(s.User); s.User == "" {
		s.User = localUser
	}
	s.KeyFile = strings.TrimSpace(s.KeyFile)
	s.ProxyCommand = strings.TrimSpace(s.ProxyCommand)
	s.Name = fitName(s.Name, s.Address)
	s.Group = fitGroup(s.Group)
	return s
}

// uniqueID keeps the first use of an id and gives each later one the suffix
// "#2", "#3"… in file order, so a hand-edited file with repeated ids stays
// listable and importable; jumps that name the id keep pointing at the first.
func uniqueID(id string, seen map[string]bool) string {
	out := id
	for n := 2; seen[out]; n++ {
		out = id + "#" + strconv.Itoa(n)
	}
	seen[out] = true
	return out
}

// refused says why the store would not save s, nil when it would. A proxy
// command the store refuses is dropped from s with NoteProxy instead: the
// host itself is fine.
func refused(s *Session) *Skipped {
	switch {
	case !store.ValidHost(s.Address):
		return &Skipped{Name: s.Name, Reason: SkipBadHost, Detail: s.Address}
	case !store.ValidUser(s.User):
		return &Skipped{Name: s.Name, Reason: SkipBadUser, Detail: s.User}
	case s.Port < 1 || s.Port > 65535:
		// Checked here so the detail names the port, not only the host.
		return &Skipped{Name: s.Name, Reason: SkipBadHost, Detail: net.JoinHostPort(s.Address, strconv.Itoa(s.Port))}
	}
	srv := store.Server{Name: s.Name, Host: s.Address, Port: s.Port, User: s.User, Group: s.Group,
		Auth: store.AuthAgent, ProxyCommand: s.ProxyCommand}
	if store.Check(srv) == nil {
		return nil
	}
	if s.ProxyCommand != "" {
		srv.ProxyCommand = ""
		if store.Check(srv) == nil {
			s.ProxyCommand = ""
			s.Notes = addNote(s.Notes, NoteProxy)
			return nil
		}
	}
	return &Skipped{Name: s.Name, Reason: SkipBadHost, Detail: s.Address}
}

// addNote appends code to notes unless it is already there. It clips first, so
// it never writes into the reader's backing array.
func addNote(notes []string, code string) []string {
	if slices.Contains(notes, code) {
		return notes
	}
	return append(slices.Clip(notes), code)
}

// route is one session or hop as jumps see it.
type route struct {
	name string
	jump []string
}

// wireJumps keeps each jump that sshconfig.Import can save and sets Via;
// any other is dropped with NoteJumpMissing. A proxy command wins over a
// jump, as in Tabby. Every jump is judged on the jumps as found, so both
// ends of a loop lose theirs.
func wireJumps(lists ...[]Session) {
	routes := map[string]route{}
	for _, list := range lists {
		for i := range list {
			s := &list[i]
			if s.ProxyCommand != "" {
				s.Jump = nil
			}
			routes[s.ID] = route{name: s.Name, jump: s.Jump}
		}
	}
	for _, list := range lists {
		for i := range list {
			s := &list[i]
			s.Via = ""
			if len(s.Jump) == 0 {
				s.Jump = nil
				continue
			}
			if !reachable(s.ID, s.Jump, routes) {
				s.Jump = nil
				s.Notes = addNote(s.Notes, NoteJumpMissing)
				continue
			}
			names := make([]string, len(s.Jump))
			for j, id := range s.Jump {
				names[j] = routes[id].name
			}
			s.Via = strings.Join(names, ", ")
		}
	}
}

// reachable reports whether id can keep its jump through hops: every hop is
// known, and the chain sshconfig.Import follows (each first hop's own jump in
// turn) stays within maxHops and never comes back to a host on it, which
// would loop or save that host twice. A hop whose own jump names an unknown
// host loses that jump (wireJumps), so the chain ends there.
func reachable(id string, hops []string, routes map[string]route) bool {
	if !known(hops, routes) {
		return false
	}
	onChain := map[string]bool{id: true}
	for depth := 1; len(hops) > 0; depth++ {
		if depth > maxHops {
			return false
		}
		for _, h := range hops {
			if onChain[h] {
				return false
			}
		}
		onChain[hops[0]] = true
		if hops = routes[hops[0]].jump; !known(hops, routes) {
			break
		}
	}
	return true
}

func known(ids []string, routes map[string]route) bool {
	for _, id := range ids {
		if _, ok := routes[id]; !ok {
			return false
		}
	}
	return true
}

// sshHost turns a prepared session into the ~/.ssh/config host
// sshconfig.Import saves, with its jumps as ProxyJump aliases.
func sshHost(s Session) sshconfig.Host {
	hops := make([]string, len(s.Jump))
	for i, id := range s.Jump {
		hops[i] = alias(id)
	}
	return sshconfig.Host{
		Alias:        alias(s.ID),
		Name:         s.Name,
		Group:        s.Group,
		HostName:     s.Address,
		User:         s.User,
		Port:         s.Port,
		IdentityFile: s.KeyFile,
		AskPassword:  s.Password,
		ProxyCommand: s.ProxyCommand,
		ProxyJump:    strings.Join(hops, ","),
	}
}

// alias is a stable ProxyJump-safe stand-in for an app's id, which may hold
// ":" "," or "@" (Tabby's "ssh:custom:web-1:<uuid>").
func alias(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "h" + hex.EncodeToString(sum[:8])
}

// fitName makes name a valid server name: one line, at most maxName bytes,
// cut on a character boundary; the address when there is no name.
func fitName(name, address string) string {
	if name = cleanText(name); name == "" {
		name = cleanText(address)
	}
	return cut(name, maxName)
}

// fitGroup makes a folder path a valid group: when it is longer than
// maxGroup characters the innermost folders are kept, since they say most
// about the server.
func fitGroup(group string) string {
	group = cleanText(group)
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

// cleanText drops control characters (the ones the store refuses in a
// group) and folds runs of spaces, for text read from another app's files.
// Bytes that are not UTF-8 become U+FFFD.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
