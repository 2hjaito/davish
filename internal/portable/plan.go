package portable

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/store"
)

// Mode is how an import treats what is already here.
type Mode string

const (
	// Merge adds what is missing and updates a server only when the file's
	// copy is provably newer. Nothing is removed.
	Merge Mode = "merge"
	// Overwrite makes the servers here match the file: servers the file does
	// not list are removed, with their saved passwords.
	Overwrite Mode = "overwrite"
)

// Why an item is where it is, for the interface to word.
const (
	ReasonLocalNewer = "local-newer"   // Merge kept this machine's copy: it is newer
	ReasonNoStamp    = "no-stamp"      // Merge kept it: nothing says which is newer
	ReasonInvalid    = "invalid"       // the file's record is not acceptable
	ReasonDuplicate  = "duplicate"     // the same id twice in the file
	ReasonDeleted    = "deleted"       // a tombstone; not applied by import
	ReasonJumpLoop   = "jump-loop"     // jump chain loops: the jump was dropped
	ReasonJumpGone   = "jump-missing"  // the jump server is not among the servers
	ReasonProxy      = "proxy-confirm" // a proxy command that must be confirmed
)

// Item is one line of a preview.
type Item struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Host   string `json:"host"`
	Reason string `json:"reason,omitempty"`
}

// Plan is what an import would do, listed before it does anything. The lists
// are computed with the same function Apply uses, so the preview cannot
// promise something the import then does differently.
type Plan struct {
	Mode   Mode   `json:"mode"`
	Add    []Item `json:"add"`
	Update []Item `json:"update"`
	// Remove lists the servers an Overwrite deletes, passwords included.
	Remove []Item `json:"remove"`
	// Same is identical here already; Keep is where Merge leaves this
	// machine's copy; Skip is what the file holds but cannot be imported.
	Same []Item `json:"same"`
	Keep []Item `json:"keep"`
	Skip []Item `json:"skip"`
	// Notes are things to look at after: a proxy command to confirm, a jump
	// that was dropped.
	Notes []Item `json:"notes"`
	// Settings are the keys that would be written.
	Settings []string `json:"settings"`
	// Fingerprint identifies this exact outcome; Apply refuses if the state
	// changed since the preview and it would come out differently.
	Fingerprint string `json:"fingerprint"`

	put      []store.Server
	remove   []string
	settings map[string]string
	// settingsObj is the SettingsKey object as it was when the plan was
	// made; Apply writes the picked fields into it.
	settingsObj string
}

func item(id, name, host, reason string) Item {
	return Item{ID: id, Name: name, Host: host, Reason: reason}
}

// NewPlan works out what importing b would do to local, which is what the
// store holds now, and to localSettings, which is settings.json as
// Settings.All returns it.
func NewPlan(b Bundle, local []store.Server, localSettings map[string]string, mode Mode) Plan {
	// Empty lists, not nil: encoding/json writes a nil slice as null, and the
	// import dialog reads .length on every list. Merge never fills Remove.
	p := Plan{
		Mode:     mode,
		Add:      []Item{},
		Update:   []Item{},
		Remove:   []Item{},
		Same:     []Item{},
		Keep:     []Item{},
		Skip:     []Item{},
		Notes:    []Item{},
		Settings: []string{},
	}
	byID := make(map[string]store.Server, len(local))
	for _, s := range local {
		byID[s.ID] = s
	}

	seen := map[string]bool{}
	var accepted []store.Server
	for _, r := range b.Servers {
		switch {
		case r.Deleted:
			p.Skip = append(p.Skip, item(r.ID, r.Name, r.Host, ReasonDeleted))
			continue
		case seen[r.ID]:
			p.Skip = append(p.Skip, item(r.ID, r.Name, r.Host, ReasonDuplicate))
			continue
		}
		seen[r.ID] = true
		old, exists := byID[r.ID]
		srv := overlay(old, r)
		if err := store.CheckImport(srv); err != nil {
			p.Skip = append(p.Skip, item(r.ID, r.Name, r.Host, ReasonInvalid))
			continue
		}
		it := item(srv.ID, srv.Name, srv.Host, "")
		switch {
		case !exists:
			p.Add = append(p.Add, it)
		case same(old, srv):
			p.Same = append(p.Same, it)
			continue
		case mode == Overwrite:
			p.Update = append(p.Update, it)
		default:
			newer, known := fileIsNewer(old, r)
			if !known {
				it.Reason = ReasonNoStamp
				p.Keep = append(p.Keep, it)
				continue
			}
			if !newer {
				it.Reason = ReasonLocalNewer
				p.Keep = append(p.Keep, it)
				continue
			}
			p.Update = append(p.Update, it)
		}
		if srv.ProxyCommand != "" && (!exists || old.ProxyCommand != srv.ProxyCommand) {
			p.Notes = append(p.Notes, item(srv.ID, srv.Name, srv.Host, ReasonProxy))
		}
		accepted = append(accepted, srv)
	}

	if mode == Overwrite {
		for _, s := range local {
			if !seen[s.ID] {
				p.Remove = append(p.Remove, item(s.ID, s.Name, s.Host, ""))
				p.remove = append(p.remove, s.ID)
			}
		}
	}
	p.put = fixJumps(accepted, local, p.remove, &p.Notes)
	p.settings = pickSettings(b.Settings, TravellingSettings(localSettings), mode)
	p.settingsObj = localSettings[SettingsKey]
	for k := range p.settings {
		p.Settings = append(p.Settings, k)
	}
	sort.Strings(p.Settings)
	p.Fingerprint = p.fingerprint()
	return p
}

// ServerOf is the server a record describes, with nothing of this machine:
// no ProxyTrust, no control socket, no distribution. It is what sync checks
// with store.CheckImport, as an import does.
func ServerOf(r Record) store.Server { return overlay(store.Server{}, r) }

// overlay is the server a record becomes: the record's fields on top of the
// local copy, so what is only true here (control socket, distro, trust)
// survives an update.
func overlay(old store.Server, r Record) store.Server {
	s := old
	s.ID, s.Name, s.Host, s.Port, s.User, s.Auth = r.ID, r.Name, r.Host, r.Port, r.User, r.Auth
	s.KeyPath, s.Color, s.Tag, s.Group = r.KeyPath, r.Color, r.Tag, r.Group
	s.JumpID, s.ProxyCommand, s.Protocol = r.JumpID, r.ProxyCommand, r.Protocol
	s.Domain, s.Notes = r.Domain, r.Notes
	s.Kind, s.WSLDistro = r.Kind, r.WSLDistro
	s.UpdatedAt, s.Version = r.UpdatedAt, r.Version
	// These cannot sit with a proxy command or a jump; the file wins, so the
	// machine-only socket gives way.
	if s.ProxyCommand != "" || s.JumpID != "" {
		s.ControlPath = ""
	}
	return s
}

// same compares what a record can carry; the stamps and the local-only
// fields do not make two servers different.
func same(a, b store.Server) bool {
	a.UpdatedAt, b.UpdatedAt, a.Version, b.Version = "", "", 0, 0
	a.ProxyTrust, b.ProxyTrust, a.Distro, b.Distro = "", "", "", ""
	a.ControlPath, b.ControlPath = "", ""
	if a.Port == 0 {
		a.Port = 22
	}
	return a == b
}

// fileIsNewer is true when the file's copy carries a later UpdatedAt than the
// local one. known is false when either has none, or one does not parse: with
// no proof which came last, Merge leaves the local copy alone.
func fileIsNewer(old store.Server, r Record) (newer, known bool) {
	lt, lerr := time.Parse(time.RFC3339, old.UpdatedAt)
	ft, ferr := time.Parse(time.RFC3339, r.UpdatedAt)
	if lerr != nil || ferr != nil {
		return false, false
	}
	return ft.After(lt), true
}

// fixJumps drops a jump that points nowhere or loops, since a chain that
// cannot be followed would fail on connect. It returns the servers to write.
func fixJumps(put []store.Server, local []store.Server, remove []string, notes *[]Item) []store.Server {
	final := map[string]store.Server{}
	for _, s := range local {
		if !slices.Contains(remove, s.ID) {
			final[s.ID] = s
		}
	}
	for _, s := range put {
		final[s.ID] = s
	}
	for i, s := range put {
		if s.JumpID == "" {
			continue
		}
		if _, ok := final[s.JumpID]; !ok {
			put[i].JumpID = ""
			final[s.ID] = put[i]
			*notes = append(*notes, item(s.ID, s.Name, s.Host, ReasonJumpGone))
			continue
		}
		loop := false
		for cur, n := s.JumpID, 0; cur != "" && n <= len(final); n++ {
			if cur == s.ID {
				loop = true
				break
			}
			cur = final[cur].JumpID
		}
		if loop {
			put[i].JumpID = ""
			final[s.ID] = put[i]
			*notes = append(*notes, item(s.ID, s.Name, s.Host, ReasonJumpLoop))
		}
	}
	return put
}

// pickSettings is the settings an import writes: only keys that travel, with
// a value that is JSON of a sane size. Merge fills in what is missing;
// Overwrite replaces.
func pickSettings(in, local map[string]json.RawMessage, mode Mode) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		if !Travels(k) || len(v) > maxSettingLength || !json.Valid(v) {
			continue
		}
		if _, has := local[k]; has && mode == Merge {
			continue
		}
		if cur, has := local[k]; has && string(cur) == string(v) {
			continue
		}
		out[k] = string(v)
	}
	return out
}

func (p Plan) fingerprint() string {
	var lines []string
	add := func(tag string, items []Item) {
		for _, it := range items {
			lines = append(lines, tag+":"+it.ID)
		}
	}
	add("a", p.Add)
	add("u", p.Update)
	add("r", p.Remove)
	for _, k := range p.Settings {
		lines = append(lines, "s:"+k)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(string(p.Mode) + "\n" + strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// mergeSettings is the SettingsKey object with the picked fields written in;
// every other field stays as it is. An object that is missing or damaged is
// one the frontend already ignores, so it is started afresh.
func mergeSettings(obj string, picked map[string]string) (string, error) {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(obj), &fields); err != nil || fields == nil {
		fields = map[string]json.RawMessage{}
	}
	for k, v := range picked {
		fields[k] = json.RawMessage(v)
	}
	out, err := json.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf("portable: settings: %w", err)
	}
	if len(out) > maxSettingLength {
		return "", apperr.New(apperr.InvalidInput, "the settings would grow too large")
	}
	return string(out), nil
}

// Empty reports that applying the plan changes nothing.
func (p Plan) Empty() bool {
	return len(p.Add)+len(p.Update)+len(p.Remove)+len(p.Settings) == 0
}

// Target is the store the import writes to; declared here, where it is used.
type Target interface {
	Servers(ctx context.Context) ([]store.Server, error)
	ApplyImport(ctx context.Context, put []store.Server, remove []string) error
}

// SettingsTarget is the settings file the import writes to.
type SettingsTarget interface {
	All() (map[string]string, error)
	Set(key, value string) error
}

// Preview lists what importing b would do now.
func Preview(ctx context.Context, t Target, st SettingsTarget, b Bundle, mode Mode) (Plan, error) {
	if mode != Merge && mode != Overwrite {
		return Plan{}, apperr.New(apperr.InvalidInput, "unknown import mode")
	}
	local, err := t.Servers(ctx)
	if err != nil {
		return Plan{}, err
	}
	cur, err := st.All()
	if err != nil {
		return Plan{}, err
	}
	return NewPlan(b, local, cur, mode), nil
}

// Apply imports b. fingerprint is the Plan.Fingerprint the user was shown;
// if what the import would do differs now, nothing is written and FS_STALE
// comes back, so a confirmation never covers a different outcome.
func Apply(ctx context.Context, t Target, st SettingsTarget, b Bundle, mode Mode, fingerprint string) (Plan, error) {
	p, err := Preview(ctx, t, st, b, mode)
	if err != nil {
		return Plan{}, err
	}
	if p.Fingerprint != fingerprint {
		return Plan{}, apperr.New(apperr.FSStale, "the import changed since it was shown")
	}
	if mode == Overwrite && len(p.put) == 0 && len(p.Same) == 0 {
		return Plan{}, apperr.New(apperr.InvalidInput, "the file has no servers to replace yours with")
	}
	// Worked out before anything is written, so a settings object that
	// cannot take the fields stops the import as a whole.
	var settings string
	if len(p.settings) > 0 {
		if settings, err = mergeSettings(p.settingsObj, p.settings); err != nil {
			return Plan{}, err
		}
	}
	if err := t.ApplyImport(ctx, p.put, p.remove); err != nil {
		return Plan{}, err
	}
	if settings != "" {
		if err := st.Set(SettingsKey, settings); err != nil {
			return Plan{}, err
		}
	}
	return p, nil
}
