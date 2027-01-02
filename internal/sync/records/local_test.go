package records

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"davish/internal/portable"
	"davish/internal/store"
)

// Every field of a saved server is classified here. A field added to
// store.Server fails this test until someone decides whether it syncs (ADR
// 0027: an allowlist, never a blocklist). Secrets are not fields of
// store.Server at all: they live in the keychain under the server's id.
var serverFields = map[string]bool{
	"ID": true, "Name": true, "Host": true, "Port": true, "User": true, "Auth": true,
	"KeyPath": true, "Color": true, "Tag": true, "Group": true, "JumpID": true,
	"ProxyCommand": true, "Protocol": true, "Domain": true, "Notes": true,
	// Kind and WSLDistro travel with the server: another Windows computer
	// opens the same distribution, and one that has no wsl.exe says so.
	"Kind": true, "WSLDistro": true,
	// UpdatedAt travels outside the data, as the item's stamp; Version is
	// the server's to assign.
	"UpdatedAt": false, "Version": false,
	// Machine-only: a confirmation made here, a socket here, a logo found
	// here, a MAC address read here for Wake-on-LAN (each device reads it
	// when it connects).
	"ProxyTrust": false, "ControlPath": false, "Distro": false, "MAC": false,
}

func TestEveryServerFieldIsClassified(t *testing.T) {
	typ := reflect.TypeFor[store.Server]()
	for i := range typ.NumField() {
		if _, ok := serverFields[typ.Field(i).Name]; !ok {
			t.Errorf("store.Server.%s is not classified as syncing or not", typ.Field(i).Name)
		}
	}
}

// Fill every field with a value of its own, then check that exactly the
// syncing ones reach the record's data.
func TestServerDataHoldsOnlySyncingFields(t *testing.T) {
	var s store.Server
	v := reflect.ValueOf(&s).Elem()
	marks := map[string]string{}
	for i := range v.NumField() {
		f := v.Type().Field(i)
		switch f.Type.Kind() {
		case reflect.String:
			mark := "mark-" + strings.ToLower(f.Name) + "-x"
			v.Field(i).SetString(mark)
			marks[f.Name] = mark
		case reflect.Int:
			v.Field(i).SetInt(int64(40000 + i))
			marks[f.Name] = ":" + itoa(40000+i)
		}
	}
	it, err := FromServer(s)
	if err != nil {
		t.Fatal(err)
	}
	data := string(it.Data)
	for name, mark := range marks {
		if serverFields[name] != strings.Contains(data, mark) {
			t.Errorf("field %s: syncs=%v, but its value in the data is %v", name, serverFields[name], strings.Contains(data, mark))
		}
	}
	if it.UpdatedAt != s.UpdatedAt {
		t.Error("the stamp is not carried as the item's updatedAt")
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// settings.json as the app writes it: the frontend keeps its preferences as
// one object under "settings", saved commands under "snippets", and many
// other entries of its own.
func appSettings(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"settings": `{"theme":"dark","dockSize":"large","lockAfter":0,"sudoPrompt":false,"autoUpdate":false,` +
			`"terminalGpu":true,"startup":"desktop","perfPreset":"low","editorWrap":true}`,
		"snippets": `[{"id":"a1","name":"Uptime","command":"uptime","serverID":""},` +
			`{"id":"a1","name":"Twice","command":"true","serverID":""},` +
			`{"id":"b2","name":"Bad","command":"\u001b[2J","serverID":""},` +
			`{"id":"c3","name":"Logs","command":"journalctl -f","serverID":"0123456789abcdef","tags":["logs"],"alias":"jf","extra":1}]`,
		"windows":           `[{"app":"terminal"}]`,
		"theme":             `"light"`, // a top-level key named like a field is not the setting
		"logs:0123456789ab": `{"units":["nginx"]}`,
		"lang":              `"vi"`,
	}
}

func TestFromSettingsReadsTheSettingsObject(t *testing.T) {
	items := FromSettings(appSettings(t))
	var got []string
	for _, it := range items {
		if it.Type != TypeSetting {
			t.Fatalf("type %q", it.Type)
		}
		got = append(got, it.LocalID+"="+string(it.Data))
	}
	want := []string{
		`dockSize={"key":"dockSize","value":"large"}`,
		`editorWrap={"key":"editorWrap","value":true}`,
		`theme={"key":"theme","value":"dark"}`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("items = %v\nwant    %v", got, want)
	}
	for _, all := range []map[string]string{{}, {"settings": `not json`}, {"settings": `[1,2]`}} {
		if n := len(FromSettings(all)); n != 0 {
			t.Fatalf("FromSettings(%v) = %d items", all, n)
		}
	}
}

func TestFromSnippets(t *testing.T) {
	items, skipped := FromSnippets(appSettings(t))
	if len(items) != 2 || skipped != 2 {
		t.Fatalf("items = %d, skipped = %d; want 2 and 2", len(items), skipped)
	}
	if items[0].LocalID != "a1" || items[1].LocalID != "c3" {
		t.Fatalf("ids = %s, %s", items[0].LocalID, items[1].LocalID)
	}
	if strings.Contains(string(items[1].Data), "extra") {
		t.Fatalf("an unknown field went out: %s", items[1].Data)
	}
	for _, it := range items {
		if _, err := Check(stamped(it)); err != nil {
			t.Fatalf("%s does not pass its own check: %v", it.LocalID, err)
		}
	}
	if items, _ := FromSnippets(map[string]string{"snippets": `{"id":"x"}`}); len(items) != 0 {
		t.Fatal("a snippets entry that is not a list gave items")
	}
}

// --- what the frontend writes ---------------------------------------------

// settingsFields classifies every field of the frontend's settings object.
// true: travels (it must then be on the allowlist of internal/portable);
// false: stays on this computer. A field added to SettingsData or StoredPerf
// fails TestEverySettingIsClassified until it is placed here.
var settingsFields = map[string]bool{
	// Looks and habits.
	"theme": true, "wallpaperDim": true, "wallpaperAccent": true, "outlineFill": true, "monoFont": true, "systemMonoFont": true,
	"windowDrag": true, "filesShowHidden": true, "filesFolderSizes": true,
	"dockTransparent": true, "dockSize": true, "dockPosition": true, "dockAutohide": true,
	"serverRail": true, "serverRailSide": true, "serverRailY": true, "dockServerTile": true,
	// A path on this computer, and a note read on this computer.
	"assistantCli": false, "assistantNoticeSeen": false,
	"terminalScheme": true, "terminalFont": true, "terminalFontSize": true, "terminalScrollback": true,
	"terminalCursor": true, "terminalBlink": true, "terminalAbbrev": true, "terminalSolid": true,
	"editorWrap": true, "editorWhitespace": true, "editorLineNumbers": true, "editorIndent": true,
	"editorFontSize": true, "editorBackup": true,
	// Guards of the app: a record must not be able to switch them off.
	"lockAfter": false, "sudoForgetAfter": false, "sudoPrompt": false, "autoUpdate": false, "gitAvatars": false, "syncBeta": false,
	// Follow this machine's hardware, platform habits or start-up.
	"terminalGpu": false, "startup": false, "reduceGlass": false, "reduceMotion": false,
	"perfPreset": false, "perfLater": false, "perfBlur": false, "perfShadow": false, "perfOpaque": false,
	"perfWallpaper": false, "perfMotion": false, "perfWidgets": false, "perfWallpaperImage": false,
	"perfNoDmabuf": false, "perfNoCompositing": false,
	// The right button copies and pastes on Windows and opens the menu on Linux,
	// so its default belongs to the machine, not to the person.
	"terminalRightClickActs": false,
	// Whether ⌥ must type characters depends on this machine's keyboard layout.
	"terminalOptionMeta": false,
	// Whether Files shows its details pane is about this screen's room.
	"filesDetails": false, "filesDetailsWidth": false,
	// Not classified as travelling yet (not on the .davish allowlist either).
	"terminalPrompt": false, "menubarStats": false, "menubarOrder": false, "menubarMascots": false,
	"alertMem": false, "alertDisk": false, "alertHold": false,
}

// snippetFields classifies the fields of the frontend's Snippet.
var snippetFields = map[string]bool{
	"id": true, "name": true, "command": true, "serverID": true, "tags": true, "alias": true,
}

var tsField = regexp.MustCompile(`(?m)^\s+(?:readonly\s+)?([A-Za-z_][A-Za-z0-9_]*)\??\s*:`)

// interfaceFields reads the field names of a TypeScript interface from the
// frontend's source.
func interfaceFields(t *testing.T, file, name string) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "src", file)) //nolint:gosec // a fixed file of this repository
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	start := strings.Index(s, "interface "+name+" ")
	if start < 0 {
		t.Fatalf("interface %s not found in %s", name, file)
	}
	open := strings.Index(s[start:], "{")
	end := strings.Index(s[start:], "\n}")
	if open < 0 || end < 0 {
		t.Fatalf("interface %s in %s: no body", name, file)
	}
	body := s[start+open+1 : start+end]
	// Drop comments, so words in them are not taken for fields.
	body = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(body, "")
	body = regexp.MustCompile(`//[^\n]*`).ReplaceAllString(body, "")
	var out []string
	for _, m := range tsField.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		t.Fatalf("interface %s in %s: no fields read", name, file)
	}
	return out
}

func TestEverySettingIsClassified(t *testing.T) {
	fields := append(
		interfaceFields(t, "lib/stores/settings.svelte.ts", "SettingsData"),
		interfaceFields(t, "lib/perf.ts", "StoredPerf")...)
	for _, f := range fields {
		travels, ok := settingsFields[f]
		if !ok {
			t.Errorf("setting %q is not classified as syncing or not", f)
			continue
		}
		if travels != portable.Travels(f) {
			t.Errorf("setting %q: classified travels=%v, the allowlist says %v", f, travels, portable.Travels(f))
		}
	}
	// Every key on the allowlist names a real field: a typo would travel
	// nothing and nobody would notice.
	for k, travels := range settingsFields {
		if travels && !slices.Contains(fields, k) {
			t.Errorf("allowlisted setting %q is not a field of the settings object", k)
		}
	}
}

func TestEverySnippetFieldIsClassified(t *testing.T) {
	fields := interfaceFields(t, "apps/snippets/snippets.ts", "Snippet")
	typ := reflect.TypeFor[Snippet]()
	var goFields []string
	for i := range typ.NumField() {
		goFields = append(goFields, strings.Split(typ.Field(i).Tag.Get("json"), ",")[0])
	}
	for _, f := range fields {
		travels, ok := snippetFields[f]
		if !ok {
			t.Errorf("Snippet.%s is not classified as syncing or not", f)
			continue
		}
		if travels != slices.Contains(goFields, f) {
			t.Errorf("Snippet.%s: classified travels=%v, records.Snippet disagrees", f, travels)
		}
	}
}
