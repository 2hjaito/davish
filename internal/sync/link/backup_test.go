package link

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"davish/internal/sync/fakeapi"
)

// Pruning keeps the newest three backups and removes nothing that is not a
// backup file, however close its name (INCIDENT-296 item 4).
func TestPruneKeepsThreeAndTouchesNothingElse(t *testing.T) {
	c := newComputer(t)
	c.server(t, "a", "203.0.113.1", "u", 22)
	c.setting(t, "settings", map[string]any{"theme": "dark"})
	mustNot := map[string]string{
		"servers.json.broken-1700000000":         "keep",
		"settings.json.broken-1700000000":        "keep",
		"servers.json.bak-2026":                  "keep",
		"servers.json.bak-20200101T000000Zx":     "keep",
		"servers.json.bak-20200101T000000Z.tmp":  "keep",
		"other.json.bak-20200101T000000Z":        "keep",
		"servers.json.bak-20200101t000000z":      "keep",
		".servers.json.bak-20200101T000000Z":     "keep",
		"link_state.json":                        "{}",
		"keybindings.json":                       "[]",
		"settings.json.bak-20200101T000000Z.old": "keep",
	}
	for name, body := range mustNot {
		if err := os.WriteFile(filepath.Join(c.dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A folder with a backup's name is not a backup.
	if err := os.Mkdir(filepath.Join(c.dir, "servers.json.bak-20190101T000000Z"), 0o700); err != nil {
		t.Fatal(err)
	}
	var stamps []string
	for i := range 5 {
		s, err := backup(c.dir, testNow.Add(time.Duration(i)*time.Hour), State{Account: "u1"})
		if err != nil {
			t.Fatal(err)
		}
		stamps = append(stamps, s)
	}
	got, err := Backups(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{stamps[4], stamps[3], stamps[2]}
	if !slices.Equal(got, want) {
		t.Errorf("backups = %v, want %v", got, want)
	}
	files := c.files(t)
	for _, s := range stamps[:2] {
		for _, f := range []string{serversFile, settingsFile, linkFile} {
			if _, ok := files[f+".bak-"+s]; ok {
				t.Errorf("%s.bak-%s was kept", f, s)
			}
		}
	}
	for _, s := range want {
		for _, f := range []string{serversFile, settingsFile, linkFile} {
			if _, ok := files[f+".bak-"+s]; !ok {
				t.Errorf("%s.bak-%s is missing", f, s)
			}
		}
	}
	for name, body := range mustNot {
		if files[name] != body {
			t.Errorf("%s was touched", name)
		}
	}
	if fi, err := os.Stat(filepath.Join(c.dir, "servers.json.bak-20190101T000000Z")); err != nil || !fi.IsDir() {
		t.Error("the folder named like a backup was touched")
	}
	if files[serversFile] == "" || files[settingsFile] == "" {
		t.Error("an original file was touched")
	}
}

// A backup is the bytes of the files as they were before the first write,
// and the files are not touched by taking it.
func TestBackupCopiesBeforeTheFirstWrite(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)

	b := newComputer(t)
	seedB(t, b)
	before := b.files(t)
	_, res := mergeAll(t, linker(b, acc.sign(t, "B")), true)
	after := b.files(t)
	if after[serversFile+".bak-"+res.Backup] != before[serversFile] {
		t.Error("the servers backup is not the file as it was")
	}
	if after[settingsFile+".bak-"+res.Backup] != before[settingsFile] {
		t.Error("the settings backup is not the file as it was")
	}
	if fi, err := os.Stat(filepath.Join(b.dir, serversFile+".bak-"+res.Backup)); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("backup mode = %v", fi.Mode())
	}
}

// Restore lists what it changes, changes this computer only, and gives a
// joined server its password back under its old id.
func TestRestoreFromBackup(t *testing.T) {
	ctx := context.Background()
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	webA, dbA := seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)

	b := newComputer(t)
	webB, mail := seedB(t, b)
	before := b.files(t)
	d := acc.sign(t, "B")
	_, res := mergeAll(t, linker(b, d), true)
	b.password(t, dbA.ID, "pw-db-saved-after")
	account := accountItems(t, d)

	if _, err := PlanRestore(ctx, b.dir, b.st, b.set, b.sec, "../../etc"); !errors.Is(err, ErrNoBackup) {
		t.Errorf("bad stamp: err = %v", err)
	}
	if _, err := PlanRestore(ctx, b.dir, b.st, b.set, b.sec, "20000101T000000Z"); !errors.Is(err, ErrNoBackup) {
		t.Errorf("missing backup: err = %v", err)
	}
	p, err := PlanRestore(ctx, b.dir, b.st, b.set, b.sec, res.Backup)
	if err != nil {
		t.Fatal(err)
	}
	removed := map[string]RestoreItem{}
	for _, it := range p.Remove {
		removed[it.ID] = it
	}
	if len(removed) != 2 || !removed[webA.ID].HasSecrets || !removed[dbA.ID].HasSecrets {
		t.Errorf("remove = %+v", p.Remove)
	}
	if len(p.Add) != 1 || p.Add[0].ID != webB.ID {
		t.Errorf("add = %+v", p.Add)
	}
	if len(p.Change) != 1 || p.Change[0].ID != mail.ID {
		t.Errorf("change = %+v", p.Change)
	}
	if !slices.Contains(p.Settings, "settings") || !slices.Contains(p.Settings, "logs:"+webB.ID) {
		t.Errorf("settings = %v", p.Settings)
	}

	if _, err := Restore(ctx, b.dir, b.st, b.set, b.sec, res.Backup, "stale"); !errors.Is(err, ErrChanged) {
		t.Errorf("stale fingerprint: err = %v", err)
	}
	if _, err := Restore(ctx, b.dir, b.st, b.set, b.sec, res.Backup, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	var was, now struct {
		Servers []json.RawMessage `json:"servers"`
	}
	_ = json.Unmarshal([]byte(before[serversFile]), &was)
	_ = json.Unmarshal([]byte(b.files(t)[serversFile]), &now)
	if len(now.Servers) != len(was.Servers) {
		t.Errorf("servers after restore = %d, before link = %d", len(now.Servers), len(was.Servers))
	}
	for _, s := range b.servers(t) {
		if s.ID != webB.ID && s.ID != mail.ID {
			t.Errorf("server %s %q after restore", s.ID, s.Name)
		}
		if s.ID == mail.ID && s.JumpID != webB.ID {
			t.Errorf("mail jumps through %q", s.JumpID)
		}
	}
	if b.secret(t, webB.ID) != "pw-web-B" || b.secret(t, mail.ID) != "pw-mail-B" {
		t.Error("a password did not come back")
	}
	var layout struct {
		UI map[string]json.RawMessage `json:"ui"`
	}
	_ = json.Unmarshal([]byte(before[settingsFile]), &layout)
	all := b.all(t)
	if len(all) != len(layout.UI) {
		t.Errorf("settings keys after restore = %v", keysOf(all))
	}
	for k, v := range layout.UI {
		if all[k] != compact(v) {
			t.Errorf("%s = %s, was %s", k, all[k], v)
		}
	}
	// The account is untouched.
	if got := accountItems(t, d); !mapsEqual(got, account) {
		t.Error("restore changed the account")
	}
}
