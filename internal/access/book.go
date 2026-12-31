package access

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
)

// Book is what the owner's device remembers: the members it has met (their
// pinned identity keys, threat B1), the request ids it has approved (threat
// B3), and the issuance log (spec 6). It is a JSON file in Davish's config
// folder, written through a temporary file and a rename.

const (
	// MaxPerHour is how many requests one member may have approved in an
	// hour (threat B5).
	MaxPerHour = 5
	// maxLog keeps the issuance log bounded.
	maxLog = 2000
)

// Member is a pinned identity.
type Member struct {
	Identity    string    `json:"identity"`
	Fingerprint string    `json:"fingerprint"`
	Name        string    `json:"name"`
	Pinned      time.Time `json:"pinned"`
	// Account and Box are the member's davish.app account and box key, from
	// its latest request that carried them: where a shared list goes.
	Account string `json:"account,omitempty"`
	Box     string `json:"box,omitempty"`
	// Group is the access group the member joined by invitation, and Users
	// the access user made for it on each server, by server id.
	Group string            `json:"group,omitempty"`
	Users map[string]string `json:"users,omitempty"`
}

// SentGroupInvite is a group invitation this device made: once a join
// answers it, it cannot be used again (threat G1).
type SentGroupInvite struct {
	Group   string `json:"group"`
	Person  string `json:"person"`
	Expires int64  `json:"expires"`
	Used    bool   `json:"used,omitempty"`
}

// Issued is one line of the issuance log.
type Issued struct {
	Time       time.Time `json:"time"`
	Member     string    `json:"member"`
	MemberName string    `json:"memberName"`
	Server     string    `json:"server"`
	User       string    `json:"user"`
	Expires    time.Time `json:"expires"`
	Reason     string    `json:"reason"`
	Serial     uint64    `json:"serial,string"`
	Request    string    `json:"request"`
	Revoked    bool      `json:"revoked,omitempty"`
}

type bookData struct {
	Members map[string]Member `json:"members"`
	Seen    map[string]int64  `json:"seen"`
	Log     []Issued          `json:"log"`
	// Invites are the invitations this device accepted as a member, by
	// the local id of the server each created: a reply is checked against
	// the invitation's owner and CAs.
	Invites map[string]Invite `json:"invites"`
	// Shared are the lists owners shared with this device, by the owner's
	// identity fingerprint.
	Shared map[string]SharedList `json:"shared"`
	// Groups are the owner's access group templates (ADR 0054), by name.
	Groups map[string]GroupTemplate `json:"groups,omitempty"`
	// GroupInvites are the group invitations this device made, by id, and
	// Joins the join requests waiting for the owner, by join id.
	GroupInvites map[string]SentGroupInvite `json:"groupInvites,omitempty"`
	Joins        map[string]string          `json:"joins,omitempty"`
	// Joined are the group invitations this device answered as a member, by
	// the owner's fingerprint; Offers the server invitations those owners
	// sent through the mailbox, waiting for the person to add them.
	Joined map[string]GroupInvite `json:"joined,omitempty"`
	Offers []string               `json:"offers,omitempty"`
	// AccountInvites are the account invitations this device made, by id
	// (ADR 0057); AccountJoins the ones it answered, by the local id of the
	// server each saved.
	AccountInvites map[string]SentAccountInvite `json:"accountInvites,omitempty"`
	AccountJoins   map[string]AccountJoin       `json:"accountJoins,omitempty"`
}

// SentAccountInvite is an account invitation as its owner remembers it: one
// request may use it, before it expires.
type SentAccountInvite struct {
	ID      string `json:"id"`
	Server  string `json:"server"`
	User    string `json:"user"`
	Expires int64  `json:"expires"`
	Used    bool   `json:"used"`
}

// AccountJoin is an account invitation this device answered.
type AccountJoin struct {
	Invite   AccountInvite `json:"invite"`
	Approved bool          `json:"approved"`
}

// GroupTemplate is an access group as the owner keeps it on this device:
// whether members read the journal, and the folders the group was given on
// each server it was set up on. The server's grants file stays the truth for
// what Linux enforces; this is what the app offers next time.
type GroupTemplate struct {
	Name    string `json:"name"`
	Journal bool   `json:"journal"`
	// Servers maps a server id to the folders the group has there.
	Servers map[string][]string `json:"servers"`
}

// Book is safe for concurrent use.
type Book struct {
	mu   sync.Mutex
	path string
	d    bookData
}

// OpenBook reads the book at path; a missing file is an empty book.
func OpenBook(path string) (*Book, error) {
	b := &Book{path: path, d: bookData{Members: map[string]Member{}, Seen: map[string]int64{}, Invites: map[string]Invite{}, Shared: map[string]SharedList{}}}
	b.d.init()
	raw, err := os.ReadFile(path) //nolint:gosec // Davish's own config file
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &b.d); err != nil {
		return nil, apperr.New(apperr.InvalidInput, "the Davish Access book is damaged")
	}
	if b.d.Members == nil {
		b.d.Members = map[string]Member{}
	}
	if b.d.Seen == nil {
		b.d.Seen = map[string]int64{}
	}
	if b.d.Invites == nil {
		b.d.Invites = map[string]Invite{}
	}
	if b.d.Shared == nil {
		b.d.Shared = map[string]SharedList{}
	}
	b.d.init()
	return b, nil
}

func (b *Book) save() error {
	raw, err := json.MarshalIndent(b.d, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(b.path), ".access-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), b.path)
}

// Member returns the pinned member with fingerprint fp.
func (b *Book) Member(fp string) (Member, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.d.Members[fp]
	return m, ok
}

// Members lists the pinned members, by name.
func (b *Book) Members() []Member {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Member, 0, len(b.d.Members))
	for _, m := range b.d.Members {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Pin remembers a member's identity, after the owner compared the safety
// number. Pinning an identity again only renames it.
func (b *Book) Pin(identity, name string, now time.Time) (Member, error) {
	return b.PinWith(identity, name, "", "", now)
}

// PinWith is Pin that also keeps the member's account and box key when the
// request carried them.
func (b *Book) PinWith(identity, name, account, box string, now time.Time) (Member, error) {
	if !mailboxFields(account, box) {
		return Member{}, apperr.New(apperr.InvalidInput, "the account details are not valid")
	}
	if _, err := identityKey(identity); err != nil {
		return Member{}, err
	}
	if !cleanText(name, maxName) {
		return Member{}, apperr.New(apperr.InvalidInput, "the name is too long")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	fp := identityFingerprint(identity)
	m, ok := b.d.Members[fp]
	if !ok {
		m = Member{Identity: identity, Fingerprint: fp, Pinned: now}
	}
	m.Name = name
	if account != "" {
		m.Account, m.Box = account, box
	}
	b.d.Members[fp] = m
	return m, b.save()
}

// Unpin forgets a member: its requests can no longer be approved.
func (b *Book) Unpin(fp string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.d.Members, fp)
	return b.save()
}

// Check tells whether ask may be approved now: its member is pinned with
// the same identity, its id is new, and the member is under MaxPerHour.
func (b *Book) Check(ask Ask, now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.d.Members[ask.Identity]
	if !ok || m.Identity != ask.Member {
		return apperr.New(apperr.InvalidInput, "this request is from a device you have not met: compare the safety number first")
	}
	if _, seen := b.d.Seen[ask.ID]; seen {
		return apperr.New(apperr.InvalidInput, "this request was already approved")
	}
	n := 0
	for _, e := range b.d.Log {
		if e.Member == ask.Identity && now.Sub(e.Time) < time.Hour {
			n++
		}
	}
	if n >= MaxPerHour {
		return apperr.New(apperr.InvalidInput, "this member already had five approvals in the last hour")
	}
	return nil
}

// Record notes an approved request and its certificate in the log, and the
// request id as used.
func (b *Book) Record(e Issued, requestExpires time.Time, now time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, exp := range b.d.Seen {
		// A request id cannot come back after its own expiry, so it need
		// not be remembered past it.
		if now.Unix() > exp {
			delete(b.d.Seen, id)
		}
	}
	b.d.Seen[e.Request] = requestExpires.Unix()
	b.d.Log = append(b.d.Log, e)
	if len(b.d.Log) > maxLog {
		b.d.Log = b.d.Log[len(b.d.Log)-maxLog:]
	}
	return b.save()
}

// Log returns the issuance log, newest first.
func (b *Book) Log() []Issued {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Issued, len(b.d.Log))
	for i, e := range b.d.Log {
		out[len(out)-1-i] = e
	}
	return out
}

// MarkRevoked flags a serial as revoked in the log.
func (b *Book) MarkRevoked(serial uint64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.d.Log {
		if b.d.Log[i].Serial == serial {
			b.d.Log[i].Revoked = true
		}
	}
	return b.save()
}

// SaveInvite keeps the invitation that created the local server id.
func (b *Book) SaveInvite(localID string, inv Invite) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.d.Invites[localID] = inv
	return b.save()
}

// Invite returns the invitation of the local server id.
func (b *Book) Invite(localID string) (Invite, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	inv, ok := b.d.Invites[localID]
	return inv, ok
}

// Invites returns a copy of the accepted invitations, by local server id.
func (b *Book) Invites() map[string]Invite {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]Invite, len(b.d.Invites))
	for k, v := range b.d.Invites {
		out[k] = v
	}
	return out
}

// SaveShared keeps l from its owner when it is newer than the one kept; it
// tells whether it was.
func (b *Book) SaveShared(l SharedList) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	fp := identityFingerprint(l.Owner)
	if old, ok := b.d.Shared[fp]; ok && old.Version >= l.Version {
		return false, nil
	}
	b.d.Shared[fp] = l
	return true, b.save()
}

// SharedLists returns the lists kept, by owner fingerprint.
func (b *Book) SharedLists() map[string]SharedList {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]SharedList, len(b.d.Shared))
	for k, v := range b.d.Shared {
		out[k] = v
	}
	return out
}

// Groups lists the group templates by name.
func (b *Book) Groups() []GroupTemplate {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]GroupTemplate, 0, len(b.d.Groups))
	for _, g := range b.d.Groups {
		if g.Servers == nil {
			g.Servers = map[string][]string{}
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SaveGroup makes or updates the template name, keeping its servers.
func (b *Book) SaveGroup(name string, journal bool) (GroupTemplate, error) {
	if !ValidGroup(name) {
		return GroupTemplate{}, ErrGroup
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	g := b.d.Groups[name]
	g.Name, g.Journal = name, journal
	if g.Servers == nil {
		g.Servers = map[string][]string{}
	}
	b.d.Groups[name] = g
	return g, b.save()
}

// SetGroupServer records the folders group has on server; nil forgets the
// server. A missing template is made.
func (b *Book) SetGroupServer(name, server string, folders []string) error {
	if !ValidGroup(name) {
		return ErrGroup
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	g := b.d.Groups[name]
	g.Name = name
	if g.Servers == nil {
		g.Servers = map[string][]string{}
	}
	if folders == nil {
		delete(g.Servers, server)
	} else {
		g.Servers[server] = folders
	}
	b.d.Groups[name] = g
	return b.save()
}

// DeleteGroup forgets the template name on this device. It refuses while a
// server still has the group, so nothing on a server is left unlisted.
func (b *Book) DeleteGroup(name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.d.Groups[name].Servers) > 0 {
		return apperr.New(apperr.InvalidInput, "remove the group from its servers first")
	}
	delete(b.d.Groups, name)
	return b.save()
}

func (d *bookData) init() {
	if d.Groups == nil {
		d.Groups = map[string]GroupTemplate{}
	}
	if d.GroupInvites == nil {
		d.GroupInvites = map[string]SentGroupInvite{}
	}
	if d.Joins == nil {
		d.Joins = map[string]string{}
	}
	if d.Joined == nil {
		d.Joined = map[string]GroupInvite{}
	}
}

// maxWaiting bounds the joins and offers a book keeps.
const maxWaiting = 50

// RecordGroupInvite remembers an invitation this device made.
func (b *Book) RecordGroupInvite(g GroupInvite) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.d.GroupInvites[g.ID] = SentGroupInvite{Group: g.Group, Person: g.Person, Expires: g.Expires}
	return b.save()
}

// GroupInviteFor tells which invitation of this device j answers, and
// whether it may still be accepted: made here, same group, not expired,
// not used.
func (b *Book) GroupInviteFor(j Join, now time.Time) (SentGroupInvite, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	g, ok := b.d.GroupInvites[j.Invite]
	switch {
	case !ok || g.Group != j.Group:
		return g, apperr.New(apperr.InvalidInput, "this request does not answer an invitation from this device")
	case g.Used:
		return g, apperr.New(apperr.InvalidInput, "this invitation was already used; make a new one")
	case now.Unix() > g.Expires:
		return g, apperr.New(apperr.InvalidInput, "this invitation has expired; make a new one")
	}
	return g, nil
}

// SaveJoin keeps a join request that came through the mailbox.
func (b *Book) SaveJoin(j Join, text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.d.Joins) >= maxWaiting {
		return nil
	}
	b.d.Joins[j.ID] = text
	return b.save()
}

// Joins lists the waiting join requests, dropping expired ones.
func (b *Book) Joins(now time.Time) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []string{}
	for id, text := range b.d.Joins {
		if _, err := OpenJoin(text, now); err != nil {
			delete(b.d.Joins, id)
			continue
		}
		out = append(out, text)
	}
	sort.Strings(out)
	return out
}

// AcceptJoin puts the member of j into its group and uses up the
// invitation. The member must be pinned already: the owner compared the
// safety number first (threat G1).
func (b *Book) AcceptJoin(j Join, now time.Time) (Member, error) {
	if _, err := b.GroupInviteFor(j, now); err != nil {
		return Member{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.d.Members[j.Identity]
	if !ok {
		return Member{}, apperr.New(apperr.InvalidInput, "compare the safety number with the person first")
	}
	m.Group = j.Group
	if j.Account != "" {
		m.Account, m.Box = j.Account, j.Box
	}
	b.d.Members[j.Identity] = m
	g := b.d.GroupInvites[j.Invite]
	g.Used = true
	b.d.GroupInvites[j.Invite] = g
	delete(b.d.Joins, j.ID)
	return m, b.save()
}

// SetMemberUser records the access user made for member fp on server.
func (b *Book) SetMemberUser(fp, server, user string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.d.Members[fp]
	if !ok {
		return apperr.New(apperr.InvalidInput, "no such member")
	}
	if m.Users == nil {
		m.Users = map[string]string{}
	}
	m.Users[server] = user
	b.d.Members[fp] = m
	return b.save()
}

// SaveJoined remembers, on the person's device, the invitation it
// answered: server invitations from that owner are kept as offers.
func (b *Book) SaveJoined(g GroupInvite) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.d.Joined[identityFingerprint(g.Owner)] = g
	return b.save()
}

// JoinedOwner tells whether this device answered an invitation from the
// owner with fingerprint fp.
func (b *Book) JoinedOwner(fp string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.d.Joined[fp]
	return ok
}

// SaveOffer keeps a server invitation that came through the mailbox.
func (b *Book) SaveOffer(text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.d.Offers) >= maxWaiting || slices.Contains(b.d.Offers, text) {
		return nil
	}
	b.d.Offers = append(b.d.Offers, text)
	return b.save()
}

// Offers lists the server invitations waiting, dropping expired ones.
func (b *Book) Offers(now time.Time) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []string{}
	for _, text := range b.d.Offers {
		if _, err := OpenInvite(text, now); err == nil {
			out = append(out, text)
		}
	}
	b.d.Offers = out
	return slices.Clone(out)
}

// DropOffer forgets a server invitation, added or declined.
func (b *Book) DropOffer(text string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.d.Offers = slices.DeleteFunc(b.d.Offers, func(t string) bool { return t == strings.TrimSpace(text) })
	return b.save()
}

// SaveAccountInvite remembers an account invitation this device made, and
// forgets the ones long expired.
func (b *Book) SaveAccountInvite(inv SentAccountInvite) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.d.AccountInvites == nil {
		b.d.AccountInvites = map[string]SentAccountInvite{}
	}
	cut := time.Now().Add(-30 * 24 * time.Hour).Unix()
	for id, x := range b.d.AccountInvites {
		if x.Expires < cut {
			delete(b.d.AccountInvites, id)
		}
	}
	b.d.AccountInvites[inv.ID] = inv
	return b.save()
}

// AccountInvite reads an account invitation this device made.
func (b *Book) AccountInvite(id string) (SentAccountInvite, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	x, ok := b.d.AccountInvites[id]
	return x, ok
}

// UseAccountInvite marks an account invitation used: no second request.
func (b *Book) UseAccountInvite(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	x, ok := b.d.AccountInvites[id]
	if !ok {
		return apperr.New(apperr.InvalidInput, "no such invitation")
	}
	x.Used = true
	b.d.AccountInvites[id] = x
	return b.save()
}

// SaveAccountJoin remembers the invitation localID came from.
func (b *Book) SaveAccountJoin(localID string, inv AccountInvite) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.d.AccountJoins == nil {
		b.d.AccountJoins = map[string]AccountJoin{}
	}
	b.d.AccountJoins[localID] = AccountJoin{Invite: inv}
	return b.save()
}

// AccountJoin reads the invitation localID came from.
func (b *Book) AccountJoin(localID string) (AccountInvite, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	j, ok := b.d.AccountJoins[localID]
	return j.Invite, ok
}

// ApproveAccountJoin marks localID approved by its owner.
func (b *Book) ApproveAccountJoin(localID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	j, ok := b.d.AccountJoins[localID]
	if !ok {
		return apperr.New(apperr.InvalidInput, "this server did not come from an account invitation")
	}
	j.Approved = true
	b.d.AccountJoins[localID] = j
	return b.save()
}

// AccountJoins tells, for each server joined by invitation, whether its
// owner approved.
func (b *Book) AccountJoins() map[string]bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]bool{}
	for id, j := range b.d.AccountJoins {
		out[id] = j.Approved
	}
	return out
}
