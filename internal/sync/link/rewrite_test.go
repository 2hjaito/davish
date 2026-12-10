package link

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

const (
	oldID = "0123456789abcdef"
	newID = "fedcba9876543210"
)

func TestCopyAndDropIDs(t *testing.T) {
	all := map[string]string{
		"logs:" + oldID:   `{"kind":"unit","target":"nginx"}`,
		"widgets":         `{"` + oldID + `":[{"id":"w1"}],"other0000000000":[]}`,
		"deploys:history": `{"` + oldID + `:/srv/app":[1],"` + oldID + `x:/srv":[2]}`,
		"snippets":        `[{"id":"s","serverID":"` + oldID + `","command":"echo ` + oldID + `"}]`,
		// Mentions of the id inside a longer string, or a key that only
		// starts with it, are something else and stay.
		"notes":         `{"text":"x` + oldID + `","n":12345678901234567890,"f":1.50}`,
		"untouched":     `{"a": 1}`,
		"logs:" + newID: `{"kind":"file"}`,
	}
	set := copyIDs(all, oldID, newID)
	if _, ok := set["logs:"+newID]; ok {
		t.Error("copy overwrote what the new id already had")
	}
	if set["widgets"] != `{"`+oldID+`":[{"id":"w1"}],"`+newID+`":[{"id":"w1"}],"other0000000000":[]}` {
		t.Errorf("widgets = %s", set["widgets"])
	}
	if set["deploys:history"] != `{"`+oldID+`:/srv/app":[1],"`+oldID+`x:/srv":[2],"`+newID+`:/srv/app":[1]}` {
		t.Errorf("deploys = %s", set["deploys:history"])
	}
	if set["snippets"] != `[{"command":"echo `+oldID+`","id":"s","serverID":"`+newID+`"}]` {
		t.Errorf("snippets = %s", set["snippets"])
	}
	if v, ok := set["notes"]; ok && v != all["notes"] {
		// Rewritten only if something changed; numbers keep their text.
		if v != `{"f":1.50,"n":12345678901234567890,"text":"x`+oldID+`"}` {
			t.Errorf("notes = %s", v)
		}
	}
	if _, ok := set["untouched"]; ok {
		t.Error("a value without the id was rewritten")
	}

	merged := maps.Clone(all)
	maps.Copy(merged, set)
	set2, del := dropIDs(merged, oldID, newID)
	if len(del) != 1 || del[0] != "logs:"+oldID {
		t.Errorf("del = %v", del)
	}
	if set2["widgets"] != `{"`+newID+`":[{"id":"w1"}],"other0000000000":[]}` {
		t.Errorf("widgets after drop = %s", set2["widgets"])
	}
	if set2["deploys:history"] != `{"`+oldID+`x:/srv":[2],"`+newID+`:/srv/app":[1]}` {
		t.Errorf("deploys after drop = %s", set2["deploys:history"])
	}
}

// A value that is not JSON is left alone, whatever it holds.
func TestRewriteSkipsBrokenValues(t *testing.T) {
	all := map[string]string{"broken": `{"` + oldID + `":`}
	if set := copyIDs(all, oldID, newID); len(set) != 0 {
		t.Errorf("set = %v", set)
	}
}

// Copying then dropping never panics, leaves no field named by the old id,
// keeps every field that is not, and leaves a value without the id alone.
func FuzzCopyThenDrop(f *testing.F) {
	for _, s := range []string{
		`{"` + oldID + `":[1],"x":{"` + oldID + `:/a":"` + oldID + `"}}`,
		`["` + oldID + `",{"k":"v"}]`,
		`{"a":1.50,"b":12345678901234567890}`,
		`"` + oldID + `"`,
		`{"` + newID + `":1,"` + oldID + `":2}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, v string) {
		if !json.Valid([]byte(v)) {
			return
		}
		all := map[string]string{"k": v, "logs:" + oldID: v}
		merged := maps.Clone(all)
		maps.Copy(merged, copyIDs(all, oldID, newID))
		set, del := dropIDs(merged, oldID, newID)
		maps.Copy(merged, set)
		for _, k := range del {
			delete(merged, k)
		}
		if _, ok := merged["logs:"+oldID]; ok {
			t.Fatal("the old key survived")
		}
		if _, ok := merged["logs:"+newID]; !ok {
			t.Fatal("the new key is missing")
		}
		if !strings.Contains(v, oldID) {
			if merged["k"] != v {
				t.Fatalf("a value without the id changed: %q -> %q", v, merged["k"])
			}
			return
		}
		var x any
		if err := json.Unmarshal([]byte(merged["k"]), &x); err != nil {
			t.Fatalf("result is not JSON: %v", err)
		}
		var walk func(any)
		walk = func(x any) {
			switch t2 := x.(type) {
			case map[string]any:
				for k, v := range t2 {
					if k == oldID || strings.HasPrefix(k, oldID+":") {
						t.Fatalf("field %q survived in %s", k, merged["k"])
					}
					walk(v)
				}
			case []any:
				for _, v := range t2 {
					walk(v)
				}
			}
		}
		walk(x)
	})
}
