package portable

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// An export from one computer, imported on another, carries the look
// settings into the settings object there: the fields the file holds are
// written, the others are left as they were, and nothing lands beside the
// object where the app would never read it.
func TestSettingsTravelBetweenComputers(t *testing.T) {
	ctx := context.Background()
	from, to := newEnv(t), newEnv(t)
	from.save(t, "a", "a.example.com")
	if err := from.set.Set(SettingsKey, `{"theme":"dark","dockSize":"large","lockAfter":0,"sudoPrompt":false}`); err != nil {
		t.Fatal(err)
	}
	if err := to.set.Set(SettingsKey, `{"theme":"light","lockAfter":30,"terminalGpu":true,"future":{"x":1}}`); err != nil {
		t.Fatal(err)
	}
	if err := to.set.Set("window:files", `{"x":1}`); err != nil {
		t.Fatal(err)
	}

	servers, _ := from.st.Servers(ctx)
	all, _ := from.set.All()
	raw, err := Encode(Build(servers, all, time.Unix(0, 0)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(b.Settings)); !slices.Equal(got, []string{"dockSize", "theme"}) {
		t.Fatalf("file settings = %v; want dockSize and theme", got)
	}

	// Merge only fills in fields this computer does not have yet.
	p, err := Preview(ctx, to.st, to.set, b, Merge)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Settings, []string{"dockSize"}) {
		t.Fatalf("merge settings = %v; want dockSize", p.Settings)
	}
	if _, err := Apply(ctx, to.st, to.set, b, Merge, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"theme": "light", "dockSize": "large", "lockAfter": 30.0, "terminalGpu": true, "future": map[string]any{"x": 1.0}}
	assertSettingsObject(t, to, want)

	// Replace writes every field the file holds.
	p, err = Preview(ctx, to.st, to.set, b, Overwrite)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Settings, []string{"theme"}) {
		t.Fatalf("overwrite settings = %v; want theme", p.Settings)
	}
	if _, err := Apply(ctx, to.st, to.set, b, Overwrite, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	want["theme"] = "dark"
	assertSettingsObject(t, to, want)

	after, _ := to.set.All()
	for _, k := range []string{"theme", "dockSize", "lockAfter", "sudoPrompt"} {
		if _, ok := after[k]; ok {
			t.Errorf("import wrote %q beside the settings object", k)
		}
	}
	if after["window:files"] != `{"x":1}` {
		t.Errorf("import touched another key: %s", after["window:files"])
	}
}

// A computer that never saved a setting, or whose object is damaged, gets
// the file's settings in a fresh object.
func TestSettingsIntoMissingOrDamagedObject(t *testing.T) {
	for name, cur := range map[string]string{"missing": "", "damaged": `"oops"`, "null": `null`} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			e := newEnv(t)
			if cur != "" {
				if err := e.set.Set(SettingsKey, cur); err != nil {
					t.Fatal(err)
				}
			}
			b := bundle(rec("0123456789abcdef", "a", "a.example.com"))
			b.Settings = map[string]json.RawMessage{"theme": json.RawMessage(`"dark"`)}
			p, err := Preview(ctx, e.st, e.set, b, Merge)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Apply(ctx, e.st, e.set, b, Merge, p.Fingerprint); err != nil {
				t.Fatal(err)
			}
			assertSettingsObject(t, e, map[string]any{"theme": "dark"})
		})
	}
}

func assertSettingsObject(t *testing.T, e env, want map[string]any) {
	t.Helper()
	all, err := e.set.All()
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(all[SettingsKey]), &got); err != nil {
		t.Fatalf("settings object: %v", err)
	}
	gj, _ := json.Marshal(got)
	wj, _ := json.Marshal(want)
	if string(gj) != string(wj) {
		t.Errorf("settings object = %s; want %s", gj, wj)
	}
}

// The frontend keeps its settings in one object under SettingsKey, and every
// setting that travels is a field of it. A rename on either side breaks this
// test rather than every export quietly coming out empty again.
func TestSettingsMatchTheFrontend(t *testing.T) {
	const file = "lib/stores/settings.svelte.ts"
	src, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", file)) //nolint:gosec // a fixed file of this repository
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if !strings.Contains(s, "save('"+SettingsKey+"', this.#data)") || !strings.Contains(s, "('"+SettingsKey+"', null)") {
		t.Fatalf("%s no longer saves and loads its data under %q", file, SettingsKey)
	}
	start := strings.Index(s, "interface SettingsData ")
	end := strings.Index(s[start+1:], "\n}")
	if start < 0 || end < 0 {
		t.Fatalf("interface SettingsData not found in %s", file)
	}
	body := s[start : start+1+end]
	body = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(body, "")
	body = regexp.MustCompile(`//[^\n]*`).ReplaceAllString(body, "")
	fields := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s+([A-Za-z_][A-Za-z0-9_]*)\??\s*:`).FindAllStringSubmatch(body, -1) {
		fields[m[1]] = true
	}
	for _, k := range settingKeys {
		if !fields[k] {
			t.Errorf("setting %q travels but SettingsData has no such field", k)
		}
	}
}
