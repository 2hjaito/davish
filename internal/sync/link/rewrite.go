package link

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Joining two ids of one server (spec 3.2 "Joining two ids") moves what
// settings.json keeps for the old id to the account's id. The frontend keeps
// such things in three shapes, all found by the old id itself, which is 16
// random hex digits and so matches nothing else:
//
//   - a key with the id as one of its ":" parts: "logs:<id>";
//   - an object field named by the id, or starting with "<id>:": the
//     per-server maps of shortcuts, widgets, Ollama, SQLite files, the last
//     folder in Files, and the deploy and Git recipes keyed "<id>:<dir>";
//   - a string that is the id: a saved command's serverID, a window's server.
//
// The move is two writes. copyIDs adds the new keys and fields beside the
// old ones and points the strings at the new id; dropIDs then removes the
// old keys and fields, and only after the servers themselves were joined.
// A crash between the two leaves both, which loses nothing.

// copyIDs returns the keys of all to write so that everything held for the
// id old is also held for the id to. A value that does not mention old is
// not touched.
func copyIDs(all map[string]string, old, to string) map[string]string {
	set := map[string]string{}
	for k, v := range all {
		nk, renamed := renameKey(k, old, to)
		if !strings.Contains(v, old) {
			if renamed {
				if _, exists := all[nk]; !exists {
					set[nk] = v
				}
			}
			continue
		}
		nv, ok := rewriteJSON(v, old, to, false)
		if !ok {
			continue
		}
		if renamed {
			if _, exists := all[nk]; !exists {
				set[nk] = nv
			}
			continue
		}
		if nv != v {
			set[k] = nv
		}
	}
	return set
}

// dropIDs returns the keys to write and to delete so that nothing is held
// for old any more. It runs after copyIDs, so each thing has its copy.
func dropIDs(all map[string]string, old, to string) (set map[string]string, del []string) {
	set = map[string]string{}
	for k, v := range all {
		if _, renamed := renameKey(k, old, to); renamed {
			del = append(del, k)
			continue
		}
		if !strings.Contains(v, old) {
			continue
		}
		if nv, ok := rewriteJSON(v, old, to, true); ok && nv != v {
			set[k] = nv
		}
	}
	return set, del
}

// renameKey replaces old in a key made of ":" parts.
func renameKey(k, old, to string) (string, bool) {
	parts := strings.Split(k, ":")
	renamed := false
	for i, p := range parts {
		if p == old {
			parts[i] = to
			renamed = true
		}
	}
	return strings.Join(parts, ":"), renamed
}

// rewriteJSON copies (or, with drop, removes) the fields named by old and
// points strings equal to old at to, everywhere in the value. ok is false
// for a value that is not JSON, which is then left alone.
func rewriteJSON(v, old, to string, drop bool) (string, bool) {
	dec := json.NewDecoder(strings.NewReader(v))
	dec.UseNumber()
	var x any
	if err := dec.Decode(&x); err != nil {
		return v, false
	}
	x = rewrite(x, old, to, drop)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(x); err != nil {
		return v, false
	}
	return strings.TrimSuffix(buf.String(), "\n"), true
}

func rewrite(x any, old, to string, drop bool) any {
	switch t := x.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, v := range t {
			out[k] = rewrite(v, old, to, drop)
		}
		for k, v := range t {
			nk, ok := fieldFor(k, old, to)
			if !ok {
				continue
			}
			if drop {
				delete(out, k)
				continue
			}
			if _, exists := t[nk]; !exists {
				out[nk] = rewrite(v, old, to, drop)
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, v := range t {
			out[i] = rewrite(v, old, to, drop)
		}
		return out
	case string:
		if t == old {
			return to
		}
		return t
	}
	return x
}

// fieldFor is the field name for the id to of a field named by old: "<old>"
// or "<old>:<rest>".
func fieldFor(k, old, to string) (string, bool) {
	if k == old {
		return to, true
	}
	if rest, ok := strings.CutPrefix(k, old+":"); ok {
		return to + ":" + rest, true
	}
	return "", false
}
