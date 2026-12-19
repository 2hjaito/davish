package link

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"davish/internal/store"
	"davish/internal/sync/records"
)

// Which side of a difference holds the later edit.
const (
	SideHere    = "here"
	SideAccount = "account"
)

// Notes on an Entry.
const (
	// NoteDeletedInAccount: the account holds a tombstone for this item,
	// and linking never deletes, so this computer's copy goes up again.
	NoteDeletedInAccount = "deleted-in-account"
	// NoteInvalid: this computer's copy would not pass another device's
	// checks, so it stays here and is not uploaded.
	NoteInvalid = "invalid"
)

// Entry is one line of the preview.
type Entry struct {
	Type    string `json:"type"`
	LocalID string `json:"localId"`
	// Name is what a person recognises: a server's name, a setting's key,
	// a saved command's name.
	Name string `json:"name"`
	Host string `json:"host,omitempty"`
	// Newer is set on a difference: SideHere or SideAccount.
	Newer string `json:"newer,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Pair is a server that is probably the same on both sides under two ids:
// same host, user and port. The person chooses Join or Keep both.
type Pair struct {
	Here    Entry `json:"here"`
	Account Entry `json:"account"`
}

// Preview is what linking would do (spec 3.2 "The merge preview").
type Preview struct {
	Account string `json:"account"`
	Email   string `json:"email,omitempty"`
	// PreviousAccount is set when this computer last linked with another
	// account: the person must say so before anything is merged.
	PreviousAccount string `json:"previousAccount,omitempty"`
	PreviousEmail   string `json:"previousEmail,omitempty"`

	Upload []Entry `json:"upload"` // only here: will be uploaded
	Add    []Entry `json:"add"`    // only in the account: will be added here
	Same   []Entry `json:"same"`   // identical on both sides
	Differ []Entry `json:"differ"` // on both, different: the later edit wins
	Pairs  []Pair  `json:"pairs"`  // probably the same server
	Kept   []Entry `json:"kept"`   // stays here, not uploaded (Note says why)
	// Unreadable counts the account's records that did not open or pass
	// the checks, or are of a kind this version does not know. They are
	// left in the account untouched.
	Unreadable int `json:"unreadable"`

	Fingerprint string `json:"fingerprint"`
}

// Empty reports that linking changes nothing on either side.
func (p Preview) Empty() bool {
	return len(p.Upload)+len(p.Add)+len(p.Differ)+len(p.Pairs) == 0
}

// local is one item of this computer, with its record id.
type local struct {
	id     string
	item   records.Item
	canon  json.RawMessage // the data as a receiving device would read it
	server *store.Server
	entry  Entry
}

// remote is one record of the account.
type remote struct {
	id      string
	version int64
	opened  records.Opened
	deleted bool
	entry   Entry
}

// plan is a preview with what is needed to carry it out.
type plan struct {
	Preview
	local  map[string]*local
	remote map[string]*remote
	// versions is the server version of every record seen, tombstones
	// included.
	versions map[string]int64
	cursor   string
	// upload holds the ids to push, each with the version it edits from.
	upload map[string]int64
	// joins are the joins chosen earlier that can still happen.
	joins map[string]string
}

// inputs are the two sides a plan is made from.
type inputs struct {
	servers  []store.Server
	settings map[string]string // Settings.All
	remote   []remote
	cursor   string
	codec    *records.Codec
	device   string
	// joins are the pairs already chosen to join; they are not shown as
	// pairs again, and their local side is neither uploaded nor kept.
	joins map[string]string
}

// noStamp stands in for a local item without an UpdatedAt when it is
// checked. Such an item is never newer than the account's copy.
const noStamp = "1970-01-01T00:00:00Z"

func newPlan(in inputs) plan {
	p := plan{
		// Empty lists, not nil: the page reads each one's length, and a nil
		// slice reaches it as null.
		Preview: Preview{Upload: []Entry{}, Add: []Entry{}, Same: []Entry{},
			Differ: []Entry{}, Pairs: []Pair{}, Kept: []Entry{}},
		local:    map[string]*local{},
		remote:   map[string]*remote{},
		versions: map[string]int64{},
		upload:   map[string]int64{},
		cursor:   in.cursor,
	}
	add := func(it records.Item, srv *store.Server, name, host string) {
		l := &local{id: in.codec.ID(it.Type, it.LocalID), item: it, server: srv,
			entry: Entry{Type: it.Type, LocalID: it.LocalID, Name: name, Host: host}}
		probe := it
		probe.DeviceID = in.device
		if probe.UpdatedAt == "" {
			probe.UpdatedAt = noStamp
		}
		if o, err := records.Check(probe); err == nil {
			l.canon = o.Data
		}
		p.local[l.id] = l
	}
	for i := range in.servers {
		s := in.servers[i]
		it, err := records.FromServer(s)
		if err != nil {
			continue
		}
		add(it, &s, s.Name, s.Host)
	}
	for _, it := range records.FromSettings(in.settings) {
		add(it, nil, it.LocalID, "")
	}
	snippets, _ := records.FromSnippets(in.settings)
	for _, it := range snippets {
		var s records.Snippet
		_ = json.Unmarshal(it.Data, &s)
		add(it, nil, s.Name, "")
	}
	for i := range in.remote {
		r := in.remote[i]
		p.versions[r.id] = r.version
		if !r.deleted || p.local[r.id] != nil {
			p.remote[r.id] = &r
		}
	}

	in.joins = liveJoins(in.joins, in.servers, in.remote)
	p.joins = in.joins
	joined := map[string]bool{}
	for old := range in.joins {
		joined[old] = true
	}

	var onlyHere, onlyThere []string
	for id, l := range p.local {
		if l.item.Type == records.TypeServer && joined[l.item.LocalID] {
			continue
		}
		r := p.remote[id]
		switch {
		case l.canon == nil:
			l.entry.Note = NoteInvalid
			p.Kept = append(p.Kept, l.entry)
		case r == nil:
			onlyHere = append(onlyHere, id)
		case r.deleted:
			l.entry.Note = NoteDeletedInAccount
			p.Upload = append(p.Upload, l.entry)
			p.upload[id] = r.version
		case bytes.Equal(l.canon, r.opened.Data):
			p.Same = append(p.Same, l.entry)
		default:
			e := l.entry
			if newer(l.item.UpdatedAt, in.device, r.opened.UpdatedAt, r.opened.DeviceID) {
				e.Newer = SideHere
				p.upload[id] = r.version
			} else {
				e.Newer = SideAccount
			}
			p.Differ = append(p.Differ, e)
		}
	}
	for id, r := range p.remote {
		if !r.deleted && p.local[id] == nil {
			onlyThere = append(onlyThere, id)
		}
	}

	paired := p.pair(onlyHere, onlyThere, in.joins)
	for _, id := range onlyHere {
		if !paired[id] {
			p.Upload = append(p.Upload, p.local[id].entry)
			p.upload[id] = 0
		}
	}
	for _, id := range onlyThere {
		if !paired[id] {
			p.Add = append(p.Add, p.remote[id].entry)
		}
	}
	for _, list := range [][]Entry{p.Upload, p.Add, p.Same, p.Differ, p.Kept} {
		sortEntries(list)
	}
	sort.Slice(p.Pairs, func(i, j int) bool { return lessEntry(p.Pairs[i].Here, p.Pairs[j].Here) })
	return p
}

// pair finds servers only here and servers only in the account with the
// same host, user and port, one to one. An account server that a join under
// way brings here is not offered again. It returns the ids taken, so they
// are neither uploaded nor added.
func (p *plan) pair(onlyHere, onlyThere []string, joins map[string]string) map[string]bool {
	taken := map[string]bool{}
	targets := map[string]bool{}
	for _, t := range joins {
		targets[t] = true
	}
	key := func(s store.Server) string {
		port := s.Port
		if port == 0 {
			port = 22
		}
		return strings.ToLower(s.Host) + "\x00" + s.User + "\x00" + strconv.Itoa(port)
	}
	there := map[string][]string{}
	for _, id := range onlyThere {
		r := p.remote[id]
		if r.opened.Type != records.TypeServer {
			continue
		}
		if targets[r.opened.LocalID] {
			taken[id] = true
			continue
		}
		k := key(r.opened.Server)
		there[k] = append(there[k], id)
	}
	for _, ids := range there {
		sort.Slice(ids, func(i, j int) bool { return lessEntry(p.remote[ids[i]].entry, p.remote[ids[j]].entry) })
	}
	here := append([]string(nil), onlyHere...)
	sort.Slice(here, func(i, j int) bool { return lessEntry(p.local[here[i]].entry, p.local[here[j]].entry) })
	for _, id := range here {
		l := p.local[id]
		if l.server == nil {
			continue
		}
		k := key(*l.server)
		if len(there[k]) == 0 {
			continue
		}
		rid := there[k][0]
		there[k] = there[k][1:]
		taken[id], taken[rid] = true, true
		p.Pairs = append(p.Pairs, Pair{Here: l.entry, Account: p.remote[rid].entry})
	}
	return taken
}

// liveJoins keeps the joins that can still happen: the local server is here
// and the account's is here or in the account. A join whose account server
// is gone is dropped, and its local server is uploaded like any other.
func liveJoins(joins map[string]string, servers []store.Server, remote []remote) map[string]string {
	here := map[string]bool{}
	for _, s := range servers {
		here[s.ID] = true
	}
	there := map[string]bool{}
	for _, r := range remote {
		if !r.deleted && r.opened.Type == records.TypeServer {
			there[r.opened.LocalID] = true
		}
	}
	out := map[string]string{}
	for old, target := range joins {
		if here[old] && old != target && (here[target] || there[target]) {
			out[old] = target
		}
	}
	return out
}

// newer reports whether the local copy holds the later edit (spec 8.4): the
// later updatedAt, a tie to the larger device id. A local copy without a
// stamp is never newer.
func newer(hereAt, hereDevice, thereAt, thereDevice string) bool {
	h, err := time.Parse(time.RFC3339, hereAt)
	if err != nil {
		return false
	}
	t, err := time.Parse(time.RFC3339, thereAt)
	if err != nil {
		return true
	}
	if !h.Equal(t) {
		return h.After(t)
	}
	return hereDevice > thereDevice
}

func lessEntry(a, b Entry) bool {
	if a.Type != b.Type {
		return a.Type < b.Type
	}
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.LocalID < b.LocalID
}

func sortEntries(list []Entry) {
	sort.Slice(list, func(i, j int) bool { return lessEntry(list[i], list[j]) })
}

// fingerprint identifies the outcome a person confirms: which items go
// where, which side of a difference wins, which pairs are offered.
func (p plan) fingerprint() string {
	var lines []string
	add := func(tag string, list []Entry) {
		for _, e := range list {
			lines = append(lines, tag+"\x00"+e.Type+"\x00"+e.LocalID+"\x00"+e.Newer+"\x00"+e.Note)
		}
	}
	add("u", p.Upload)
	add("a", p.Add)
	add("d", p.Differ)
	add("k", p.Kept)
	for _, pr := range p.Pairs {
		lines = append(lines, "p\x00"+pr.Here.LocalID+"\x00"+pr.Account.LocalID)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(p.Account + "\n" + strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}
