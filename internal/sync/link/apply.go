package link

import (
	"context"
	"encoding/json"
	"errors"
	"maps"

	"davish/internal/portable"
	"davish/internal/store"
	"davish/internal/sync/records"
)

// write is step 5: it brings the account's records into this computer's data
// and joins the pairs chosen to join, then returns the plan as it stands
// after. Run again on data it already wrote, it finds nothing to do.
//
// The order keeps a crash harmless at every point:
//
//  1. Saved passwords of a server being joined are copied to the account's
//     id. A pair whose copy fails stays two servers.
//  2. settings.json gets the account's settings and saved commands, and a
//     copy of everything it keeps for an old id under the new id, in one
//     write.
//  3. servers.json gets the account's servers and loses the joined old ids,
//     in one write; only then are the old ids' passwords removed.
//  4. settings.json loses what it kept for the old ids.
func (l *Linker) write(ctx context.Context, st *State, v view, p plan, res *Result) (plan, error) {
	if len(p.joins) > 0 {
		kept := map[string]string{}
		for old, target := range p.joins {
			conflict, err := copySecrets(l.Secrets, old, target)
			if err != nil || conflict {
				if err != nil {
					l.log().Warn("join kept as two servers", "op", "link", "id", old, "err", err)
				}
				res.NotJoined = append(res.NotJoined, Pair{Here: p.local[l.Codec.ID(records.TypeServer, old)].entry, Account: Entry{Type: records.TypeServer, LocalID: target}})
				continue
			}
			kept[old] = target
		}
		if len(kept) != len(p.joins) {
			st.Joins = kept
			if err := writeState(l.Dir, *st); err != nil {
				return p, err
			}
			var err error
			if p, err = l.planFrom(ctx, v, st.Joins, true); err != nil {
				return p, err
			}
		}
		if err := l.at("secrets"); err != nil {
			return p, err
		}
	}

	servers, err := l.Store.Servers(ctx)
	if err != nil {
		return p, err
	}
	all, err := l.Settings.All()
	if err != nil {
		return p, err
	}
	put, remove, wrote := l.serverChanges(servers, p)
	set, wroteSettings := settingChanges(all, p)
	wrote += wroteSettings
	view := maps.Clone(all)
	maps.Copy(view, set)
	for old, target := range p.joins {
		c := copyIDs(view, old, target)
		maps.Copy(view, c)
		maps.Copy(set, c)
	}
	if len(set) > 0 {
		if err := l.Settings.Update(set, nil); err != nil {
			return p, err
		}
		if err := l.at("settings"); err != nil {
			return p, err
		}
	}
	if len(put) > 0 || len(remove) > 0 {
		if err := l.Store.ApplyImport(ctx, put, remove); err != nil {
			return p, err
		}
		if err := l.at("servers"); err != nil {
			return p, err
		}
	}
	cleaned, err := l.finishJoins(ctx, st.Joins)
	if err != nil {
		return p, err
	}
	if wrote == 0 && len(set) == 0 && len(put) == 0 && len(remove) == 0 && !cleaned {
		return p, nil
	}
	res.Joined += len(p.joins)
	res.Added += len(p.Add)
	for _, e := range p.Differ {
		if e.Newer == SideAccount {
			res.Updated++
		}
	}
	return l.planFrom(ctx, v, st.Joins, true)
}

// finishJoins removes from settings.json what it keeps for the old id of
// every join whose servers are done: the old id is gone from servers.json
// and the account's is there. The copy runs again first, so nothing is
// removed that has no copy, whatever step a crash stopped at. It reports
// whether it changed anything.
func (l *Linker) finishJoins(ctx context.Context, joins map[string]string) (bool, error) {
	if len(joins) == 0 {
		return false, nil
	}
	servers, err := l.Store.Servers(ctx)
	if err != nil {
		return false, err
	}
	here := map[string]bool{}
	for _, s := range servers {
		here[s.ID] = true
	}
	all, err := l.Settings.All()
	if err != nil {
		return false, err
	}
	copies := map[string]string{}
	var done [][2]string
	for old, target := range joins {
		if here[old] || !here[target] {
			continue
		}
		c := copyIDs(all, old, target)
		maps.Copy(all, c)
		maps.Copy(copies, c)
		done = append(done, [2]string{old, target})
	}
	if len(copies) > 0 {
		if err := l.Settings.Update(copies, nil); err != nil {
			return false, err
		}
	}
	set, del := map[string]string{}, []string(nil)
	for _, j := range done {
		s, d := dropIDs(all, j[0], j[1])
		maps.Copy(all, s)
		for _, k := range d {
			delete(all, k)
		}
		maps.Copy(set, s)
		del = append(del, d...)
	}
	if len(set) > 0 || len(del) > 0 {
		if err := l.Settings.Update(set, del); err != nil {
			return false, err
		}
	}
	return len(copies)+len(set)+len(del) > 0, nil
}

// serverChanges are the servers to write and the ids to remove for p. wrote
// counts the servers the account changes or adds.
func (l *Linker) serverChanges(servers []store.Server, p plan) (put []store.Server, remove []string, wrote int) {
	byID := map[string]store.Server{}
	for _, s := range servers {
		byID[s.ID] = s
	}
	fromAccount := func(r *remote) store.Server {
		srv := r.opened.Server
		if old, ok := byID[srv.ID]; ok {
			srv.Version = old.Version
			// The control socket is this machine's; it cannot sit with a
			// proxy command or a jump (as portable's import keeps it).
			if srv.ProxyCommand == "" && srv.JumpID == "" {
				srv.ControlPath = old.ControlPath
			}
		}
		return srv
	}
	for _, e := range p.Add {
		if e.Type != records.TypeServer {
			continue
		}
		put = append(put, fromAccount(p.remote[l.Codec.ID(e.Type, e.LocalID)]))
		wrote++
	}
	for _, e := range p.Differ {
		if e.Type != records.TypeServer || e.Newer != SideAccount {
			continue
		}
		put = append(put, fromAccount(p.remote[l.Codec.ID(e.Type, e.LocalID)]))
		wrote++
	}
	for old, target := range p.joins {
		if _, here := byID[target]; !here {
			if r := p.remote[l.Codec.ID(records.TypeServer, target)]; r != nil {
				srv := r.opened.Server
				if o := byID[old]; srv.ProxyCommand == "" && srv.JumpID == "" {
					srv.ControlPath = o.ControlPath
				}
				put = append(put, srv)
			}
		}
		remove = append(remove, old)
		// Servers that jumped through the old id jump through the new one.
		for _, s := range servers {
			if s.JumpID == old {
				s.JumpID = target
				put = append(put, s)
			}
		}
	}
	return put, remove, wrote
}

// settingChanges are the keys of settings.json to write for the account's
// settings and saved commands in p.
func settingChanges(all map[string]string, p plan) (set map[string]string, wrote int) {
	set = map[string]string{}
	var fields []*remote
	var snippets []*remote
	pick := func(e Entry) {
		for _, r := range p.remote {
			if r.opened.Type == e.Type && r.opened.LocalID == e.LocalID {
				switch e.Type {
				case records.TypeSetting:
					fields = append(fields, r)
				case records.TypeSnippet:
					snippets = append(snippets, r)
				}
			}
		}
	}
	for _, e := range p.Add {
		pick(e)
	}
	for _, e := range p.Differ {
		if e.Newer == SideAccount {
			pick(e)
		}
	}
	if len(fields) > 0 {
		obj := map[string]json.RawMessage{}
		if json.Unmarshal([]byte(all[portable.SettingsKey]), &obj) != nil || obj == nil {
			obj = map[string]json.RawMessage{}
		}
		for _, r := range fields {
			obj[r.opened.Setting.Key] = r.opened.Setting.Value
		}
		if b, err := json.Marshal(obj); err == nil {
			set[portable.SettingsKey] = string(b)
			wrote += len(fields)
		}
	}
	if len(snippets) > 0 {
		var list []json.RawMessage
		if json.Unmarshal([]byte(all[records.SnippetsKey]), &list) != nil {
			list = nil
		}
		for _, r := range snippets {
			b, err := json.Marshal(r.opened.Snippet)
			if err != nil {
				continue
			}
			at := -1
			for i, raw := range list {
				var s struct {
					ID string `json:"id"`
				}
				if json.Unmarshal(raw, &s) == nil && s.ID == r.opened.Snippet.ID {
					at = i
					break
				}
			}
			if at >= 0 {
				list[at] = b
			} else {
				list = append(list, b)
			}
			wrote++
		}
		if b, err := json.Marshal(list); err == nil {
			set[records.SnippetsKey] = string(b)
		}
	}
	return set, wrote
}

// secretKinds are the secrets a server can have in the keychain.
var secretKinds = []store.SecretKind{store.SecretPassword, store.SecretPassphrase, store.SecretMongo}

// copySecrets copies every saved secret of server from to server to, never
// overwriting: conflict is true when to already holds a different one, and
// then nothing more is copied.
func copySecrets(sec *store.Secrets, from, to string) (conflict bool, err error) {
	for _, kind := range secretKinds {
		v, err := sec.Get(from, kind)
		if errors.Is(err, store.ErrNoSecret) {
			continue
		}
		if err != nil {
			return false, err
		}
		cur, err := sec.Get(to, kind)
		switch {
		case errors.Is(err, store.ErrNoSecret):
			if err := sec.Set(to, kind, v); err != nil {
				return false, err
			}
		case err != nil:
			return false, err
		case cur != v:
			return true, nil
		}
	}
	return false, nil
}
