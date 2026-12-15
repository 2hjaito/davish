package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"davish/internal/portable"
	"davish/internal/store"
	"davish/internal/sync/records"
)

// Deletions that travel by sync (spec 8.7). They follow the project's rules
// for destructive actions (INCIDENT-296):
//
//   - A deletion from the account removes only a local item whose record id
//     this device already received from this account; nothing is deleted
//     because it looks the same.
//   - One pull that would delete more than heldMax servers, or more than a
//     fifth of them (the same for saved commands), deletes none: they wait
//     for the person, who deletes them or keeps them (keeping sends them back).
//   - The same holds for this computer's own deletions going up, so a lost
//     or damaged servers.json cannot empty the other computers.
//   - What is deleted here is copied to the local history first, and a
//     deleted server's saved passwords stay in the keychain for parkDays, so
//     Undo brings it back whole.

const (
	// heldMax is the most servers (or saved commands) one pull deletes
	// without asking.
	heldMax = 3
	// parkDays is how long a server deleted by sync keeps its passwords.
	parkDays = 30
)

// ErrNothingHeld means no deletion waits for the person.
var ErrNothingHeld = errors.New("sync: no deletion is waiting")

// ErrHeldChanged means the held deletions changed after the person saw them.
var ErrHeldChanged = errors.New("sync: the deletions waiting changed; look again")

// tooMany reports whether dels would delete more servers, or saved commands,
// than may go without asking, out of total of each type before deleting.
func tooMany(dels []Deletion, total map[string]int) bool {
	n := map[string]int{}
	for _, d := range dels {
		n[d.Type]++
	}
	for _, typ := range []string{records.TypeServer, records.TypeSnippet} {
		if c := n[typ]; c > 0 && (c > heldMax || c*5 > total[typ]) {
			return true
		}
	}
	return false
}

// recentWindow is how long a deletion applied without asking still counts
// toward the limit.
const recentWindow = 24 * time.Hour

// recent drops what is older than recentWindow from st.RecentDeletes and
// returns what is left as deletions, for the limit.
func (e *Engine) recent(st *State) []Deletion {
	cut := e.now().Add(-recentWindow)
	kept := st.RecentDeletes[:0]
	var out []Deletion
	for _, r := range st.RecentDeletes {
		at, err := time.Parse(time.RFC3339, r.At)
		if err != nil || at.Before(cut) {
			continue
		}
		kept = append(kept, r)
		out = append(out, Deletion{Type: r.Type})
	}
	st.RecentDeletes = kept
	return out
}

// tooManyWithRecent is tooMany for dels together with the deletions applied
// without asking lately, out of what there was before all of them.
func (e *Engine) tooManyWithRecent(st *State, dels []Deletion, here map[string]local) bool {
	recent := e.recent(st)
	total := countTypes(here)
	for _, r := range recent {
		total[r.Type]++
	}
	return tooMany(append(recent, dels...), total)
}

func countTypes(here map[string]local) map[string]int {
	n := map[string]int{}
	for _, l := range here {
		n[l.it.Type]++
	}
	return n
}

// nameOf is what a person recognises of a local item.
func nameOf(l local) string {
	return historyName(HistoryEntry{Type: l.it.Type, LocalID: l.it.LocalID, Data: l.it.Data})
}

// deleteHere removes dels from this computer: a copy of each goes to the
// history first, servers leave their passwords parked, then settings and
// saved commands go in one write and servers in another.
func (e *Engine) deleteHere(ctx context.Context, st *State, here map[string]local, dels []Deletion) error {
	now := e.now().UTC().Format(time.RFC3339)
	var lost []HistoryEntry
	var servers []string
	var fields, snippets []string
	for _, d := range dels {
		l, ok := here[d.ID]
		if !ok {
			continue
		}
		lost = append(lost, HistoryEntry{ID: d.ID, Type: l.it.Type, LocalID: l.it.LocalID, Data: l.it.Data,
			UpdatedAt: e.localTime(d.ID, l, st), DeviceID: e.cfg.Device, Side: "here", LostAt: now, Reason: "deleted"})
		switch l.it.Type {
		case records.TypeServer:
			servers = append(servers, l.it.LocalID)
		case records.TypeSetting:
			fields = append(fields, l.it.LocalID)
		case records.TypeSnippet:
			snippets = append(snippets, l.it.LocalID)
		}
	}
	if err := e.keep(lost); err != nil {
		return err
	}
	if len(fields) > 0 || len(snippets) > 0 {
		all, err := e.cfg.Settings.All()
		if err != nil {
			return err
		}
		if w := settingDeletes(all, fields, snippets); len(w) > 0 {
			if err := e.cfg.Settings.Update(w, nil); err != nil {
				return err
			}
		}
	}
	if len(servers) > 0 {
		if err := e.cfg.Store.RemoveKeepSecrets(ctx, servers); err != nil {
			return err
		}
		for _, id := range servers {
			st.Parked[id] = now
		}
	}
	var done []Deletion
	for _, d := range dels {
		if _, ok := here[d.ID]; ok {
			delete(st.Hashes, d.ID)
			delete(st.DirtyAt, d.ID)
			done = append(done, d)
		}
	}
	if len(done) > 0 && e.cfg.OnDeleted != nil {
		e.cfg.OnDeleted(done)
	}
	return nil
}

// settingDeletes are the keys of settings.json to write so that fields
// (settings on the allowlist) and snippets (saved commands, by id) are gone.
func settingDeletes(all map[string]string, fields, snippets []string) map[string]string {
	set := map[string]string{}
	if len(fields) > 0 {
		obj := map[string]json.RawMessage{}
		if json.Unmarshal([]byte(all[portable.SettingsKey]), &obj) == nil && obj != nil {
			for _, k := range fields {
				delete(obj, k)
			}
			if b, err := json.Marshal(obj); err == nil {
				set[portable.SettingsKey] = string(b)
			}
		}
	}
	if len(snippets) > 0 {
		var list []json.RawMessage
		if json.Unmarshal([]byte(all[records.SnippetsKey]), &list) == nil {
			list = slices.DeleteFunc(list, func(raw json.RawMessage) bool {
				var s struct {
					ID string `json:"id"`
				}
				return json.Unmarshal(raw, &s) == nil && slices.Contains(snippets, s.ID)
			})
			if b, err := json.Marshal(list); err == nil {
				set[records.SnippetsKey] = string(b)
			}
		}
	}
	return set
}

// outgoing are this computer's own deletions: items synced before that are
// gone here and that the account has not deleted.
func outgoing(st *State, here map[string]local) []Deletion {
	var out []Deletion
	for id := range st.Hashes {
		if _, ok := here[id]; ok || st.Tombstones[id] > 0 {
			continue
		}
		ref, ok := st.Refs[id]
		if !ok || ref.Type == "" {
			continue
		}
		out = append(out, Deletion{ID: id, Type: ref.Type, LocalID: ref.LocalID, Name: refName(ref)})
	}
	slices.SortFunc(out, func(a, b Deletion) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out
}

// refName names an item that is gone here: the type and local id are all
// that is left of it.
func refName(r Ref) string { return r.LocalID }

// unpark removes the passwords of servers sync deleted more than parkDays
// ago that did not come back.
func (e *Engine) unpark(ctx context.Context, st *State) {
	if e.cfg.Secrets == nil || len(st.Parked) == 0 {
		return
	}
	servers, err := e.cfg.Store.Servers(ctx)
	if err != nil {
		return
	}
	cutoff := e.now().Add(-parkDays * 24 * time.Hour)
	for id, at := range st.Parked {
		if slices.ContainsFunc(servers, func(s store.Server) bool { return s.ID == id }) {
			delete(st.Parked, id) // came back (Undo or a new edit)
			continue
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil || t.After(cutoff) {
			continue
		}
		if err := e.cfg.Secrets.DeleteAll(id); err != nil {
			e.log().Warn("sync could not remove a deleted server's passwords", "err", err)
			continue
		}
		delete(st.Parked, id)
	}
}

// HeldNow is what waits for the person, from this computer's files.
func HeldNow(dir string) (Held, error) {
	st, err := readState(dir)
	if err != nil || st.Held == nil {
		return Held{}, err
	}
	h := *st.Held
	h.Fingerprint = h.fingerprint()
	return h, nil
}

// Decide settles the held deletions. deleteThem deletes the incoming ones
// here and sends the outgoing ones up; otherwise the incoming ones are sent
// back to the account and the outgoing ones are read again from it.
func (e *Engine) Decide(ctx context.Context, deleteThem bool, fingerprint string) error {
	e.cycleMu.Lock()
	defer e.cycleMu.Unlock()
	st, err := readState(e.cfg.Dir)
	if err != nil {
		return err
	}
	if st.Held.Empty() {
		return ErrNothingHeld
	}
	// A pull or push since the person looked may have changed the lists;
	// what was not shown is not decided (INCIDENT-296).
	if fingerprint != st.Held.fingerprint() {
		return ErrHeldChanged
	}
	held := *st.Held
	st.Held = nil
	// The person has looked and decided: what came before is settled.
	st.RecentDeletes = nil
	now := e.now().UTC().Format(time.RFC3339)
	if deleteThem {
		if len(held.Incoming) > 0 {
			codec, err := e.cfg.Codec()
			if err != nil {
				return err
			}
			here, err := e.locals(ctx, codec)
			codec.Close()
			if err != nil {
				return err
			}
			if err := e.deleteHere(ctx, &st, here, held.Incoming); err != nil {
				return err
			}
		}
		st.Allowed = append(st.Allowed, idsOf(held.Outgoing)...)
	} else {
		// Keep: what the account deleted goes back up as a new version;
		// what this computer lost comes back from the account.
		for _, d := range held.Incoming {
			delete(st.Hashes, d.ID)
			st.DirtyAt[d.ID] = now
		}
		if len(held.Outgoing) > 0 {
			for _, d := range held.Outgoing {
				delete(st.Hashes, d.ID)
				delete(st.Versions, d.ID)
			}
			st.Cursor = "" // read everything again; nothing is deleted for it
		}
	}
	if err := writeState(e.cfg.Dir, st); err != nil {
		return err
	}
	e.Wake()
	return nil
}

func idsOf(dels []Deletion) []string {
	out := make([]string, 0, len(dels))
	for _, d := range dels {
		out = append(out, d.ID)
	}
	return out
}

// Undo puts back the items a deletion from the account removed here, from
// their copies in the history; sync then sends them up as new versions. A
// server comes back with its parked passwords.
func Undo(ctx context.Context, dir string, st *store.Store, set *store.Settings, ids []string) error {
	h, err := readHistory(dir)
	if err != nil {
		return err
	}
	var restored int
	for _, id := range ids {
		for i := len(h) - 1; i >= 0; i-- {
			if h[i].ID == id && h[i].Reason == "deleted" {
				if err := Restore(ctx, dir, st, set, id, h[i].LostAt); err != nil {
					return err
				}
				restored++
				break
			}
		}
	}
	if restored == 0 {
		return ErrNoHistory
	}
	return nil
}
