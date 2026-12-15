package records

import (
	"encoding/json"
	"slices"
	"sort"

	"davish/internal/portable"
	"davish/internal/store"
)

// From the local stores to items. Only three entries of the local data are
// ever read: the servers, the "settings" object of settings.json (and only
// the fields on the allowlist of internal/portable), and the "snippets"
// array. Every other entry of settings.json (windows, layouts, per-server
// state, the lock, the sudo prompt) stays on this computer by construction.
//
// The items carry no UpdatedAt or DeviceID: the engine sets them from its
// own state before sealing (servers come with the store's UpdatedAt).

// SnippetsKey is the entry of settings.json that holds the saved commands,
// written by the frontend's snippets store.
const SnippetsKey = "snippets"

// FromServer is the item of one saved server.
func FromServer(s store.Server) (Item, error) {
	r := portable.RecordOf(s)
	r.UpdatedAt, r.Version = "", 0
	data, err := json.Marshal(r)
	if err != nil {
		return Item{}, err
	}
	return Item{Type: TypeServer, LocalID: s.ID, Data: data, UpdatedAt: s.UpdatedAt}, nil
}

// notSynced are settings a .davish file carries but sync does not: a switch
// that guards data. Turning off the Editor's backups before it overwrites
// a file on a server is for the person at this computer to decide, not for
// a record from the account.
var notSynced = []string{"editorBackup"}

// Syncs reports whether a setting travels by sync: on the .davish allowlist
// and not one that guards data.
func Syncs(key string) bool {
	return portable.Travels(key) && !slices.Contains(notSynced, key)
}

// FromSettings is one item per setting on the allowlist that settings.json
// holds, sorted by key. all is what Settings.All returns.
func FromSettings(all map[string]string) []Item {
	picked := portable.TravellingSettings(all)
	keys := make([]string, 0, len(picked))
	for k := range picked {
		if Syncs(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]Item, 0, len(keys))
	for _, k := range keys {
		data, err := json.Marshal(Setting{Key: k, Value: picked[k]})
		if err != nil {
			continue
		}
		out = append(out, Item{Type: TypeSetting, LocalID: k, Data: data})
	}
	return out
}

// FromSnippets is one item per saved command in settings.json, in the order
// the user keeps them. A command the checks would refuse on another device,
// or a second one with an id already seen, is left out and counted in
// skipped; it stays on this computer.
func FromSnippets(all map[string]string) (items []Item, skipped int) {
	var list []json.RawMessage
	if json.Unmarshal([]byte(all[SnippetsKey]), &list) != nil {
		return nil, 0
	}
	seen := map[string]bool{}
	for _, raw := range list {
		var s Snippet
		if json.Unmarshal(raw, &s) != nil || seen[s.ID] {
			skipped++
			continue
		}
		data, err := json.Marshal(s)
		if err != nil {
			skipped++
			continue
		}
		it := Item{Type: TypeSnippet, LocalID: s.ID, Data: data}
		if _, err := checkSnippet(it); err != nil {
			skipped++
			continue
		}
		seen[s.ID] = true
		items = append(items, it)
	}
	return items, skipped
}
