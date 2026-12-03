package hostimport

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeTree writes files under dir, creating folders as needed.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadFinalShell(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		// The keys live here; nothing may read them.
		"config.json":          `{"secret_key_list":[{"id":"key1","name":"prod","key_data":"LS0tLS1CRUdJTg=="}]}`,
		"conn/a/folder.json":   `{"id":"clients","name":"Clients","parent_id":"root"}`,
		"conn/a/b/folder.json": `{"id":"acme","name":"Acme  Corp","parent_id":"clients"}`,
		"conn/a/b/h1_connect_config.json": `{"id":"h1","name":"web","host":"web.davitek.com","port":2222,` +
			`"user_name":"deploy","password":"U2FsdGVkX1+cipher","authentication_type":1,"conection_type":100,"parent_id":"acme"}`,
		"conn/h2_connect_config.json": `{"id":"h2","name":"db","host":"10.0.0.5","port":"22",` +
			`"user_name":"root","secret_key_id":"key1","authentication_type":2,"conection_type":100,"parent_id":"root"}`,
		// Same name in another folder: told apart by id.
		"conn/a/h3_connect_config.json":   `{"id":"h3","name":"web","host":"admin@web2.davitek.com","port":0,"conection_type":100,"parent_id":"clients"}`,
		"conn/h4_connect_config.json":     `{"id":"h4","name":"desk","host":"10.1.1.1","conection_type":101,"parent_id":"root"}`,
		"conn/h5_connect_config.json":     `{"id":"h5","name":"empty","host":" ","conection_type":100,"parent_id":"root"}`,
		"conn/h6_connect_config.json":     `{"id":"h6","name":"orphan","host":"o.davitek.com","conection_type":100,"parent_id":"gone"}`,
		"conn/broken_connect_config.json": `{"id":`,
		"conn/notes.txt":                  `not a record`,
		// History and drafts are not live connections.
		"backup/conn/old_connect_config.json": `{"id":"old","name":"old","host":"old.davitek.com","conection_type":100}`,
		"conn/deleted/x_connect_config.json":  `{"id":"del","name":"del","host":"del.davitek.com","conection_type":100}`,
		"conn/temp/draft_connect_config.json": `{"id":"tmp","name":"tmp","host":"tmp.davitek.com","conection_type":100}`,
	})
	got, err := LoadFinalShell(dir)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Session{}
	for _, s := range got.Sessions {
		byID[s.ID] = s
	}
	if len(byID) != 4 {
		t.Fatalf("sessions = %+v", got.Sessions)
	}
	want := map[string]Session{
		"h1": {ID: "h1", Name: "web", Group: "Clients / Acme Corp", Address: "web.davitek.com", User: "deploy", Port: 2222,
			Password: true, Notes: []string{NotePassword}},
		"h2": {ID: "h2", Name: "db", Address: "10.0.0.5", User: "root", Port: 22, Notes: []string{NoteKeyInApp}},
		"h3": {ID: "h3", Name: "web", Group: "Clients", Address: "web2.davitek.com", User: "admin", Port: 22,
			Password: true, Notes: []string{NotePassword}},
		"h6": {ID: "h6", Name: "orphan", Address: "o.davitek.com", Port: 22, Password: true, Notes: []string{NotePassword}},
	}
	for id, w := range want {
		g := byID[id]
		if g.Name != w.Name || g.Group != w.Group || g.Address != w.Address || g.User != w.User ||
			g.Port != w.Port || g.Password != w.Password || !slices.Equal(g.Notes, w.Notes) || g.KeyFile != "" {
			t.Errorf("%s = %+v, want %+v", id, g, w)
		}
	}
	slices.SortFunc(got.Skipped, func(a, b Skipped) int { return strings.Compare(a.Name, b.Name) })
	if !slices.Equal(got.Skipped, []Skipped{{Name: "desk", Reason: SkipProtocol}, {Name: "empty", Reason: SkipNoHost}}) {
		t.Errorf("skipped = %+v", got.Skipped)
	}
}

func TestLoadFinalShellTakesConnFolderAndMissingFolder(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"conn/h1_connect_config.json": `{"id":"h1","name":"a","host":"a.davitek.com","conection_type":100}`,
	})
	got, err := LoadFinalShell(filepath.Join(dir, "conn"))
	if err != nil || len(got.Sessions) != 1 {
		t.Fatalf("picking conn/ itself: %+v, %v", got, err)
	}
	got, err = LoadFinalShell(filepath.Join(dir, "nope"))
	if err != nil || len(got.Sessions) != 0 {
		t.Fatalf("missing folder: %+v, %v", got, err)
	}
}

func TestFinalShellFolderCycleStops(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"conn/1/folder.json":           `{"id":"a","name":"A","parent_id":"b"}`,
		"conn/2/folder.json":           `{"id":"b","name":"B","parent_id":"a"}`,
		"conn/1/h_connect_config.json": `{"id":"h","name":"h","host":"h.davitek.com","conection_type":100,"parent_id":"a"}`,
	})
	got, err := LoadFinalShell(dir)
	if err != nil || len(got.Sessions) != 1 || got.Sessions[0].Group != "B / A" {
		t.Fatalf("got %+v, %v", got.Sessions, err)
	}
}

func TestFitGroupAndName(t *testing.T) {
	if g := fitGroup("Company / Production / Asia / Singapore / Web tier"); g != "Production / Asia / Singapore / Web tier" {
		t.Errorf("group = %q", g)
	}
	if g := fitGroup(strings.Repeat("x", 50)); len(g) != 40 {
		t.Errorf("long single folder = %q", g)
	}
	long := strings.Repeat("服", 30) // 90 bytes
	if n := fitName(long, "h"); len(n) > 64 || !strings.HasPrefix(long, n) {
		t.Errorf("name = %q", n)
	}
	if n := fitName("  ", "10.0.0.1"); n != "10.0.0.1" {
		t.Errorf("empty name = %q", n)
	}
}
