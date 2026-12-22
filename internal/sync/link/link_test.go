package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"davish/internal/store"
	"davish/internal/sync/fakeapi"
)

// The data of computer A: two servers (one jumps through the other) with a
// saved password, settings that travel and settings that do not, a saved
// command, and per-server state keyed by the server's id.
func seedA(t *testing.T, c *computer) (web, db store.Server) {
	t.Helper()
	web = c.server(t, "web", "203.0.113.10", "deploy", 22)
	db = c.server(t, "db", "203.0.113.20", "root", 2222)
	db.JumpID = web.ID
	var err error
	if db, err = c.st.Save(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	c.password(t, web.ID, "pw-web-A")
	c.setting(t, "settings", map[string]any{"theme": "dark", "dockSize": "large", "lockAfter": 0, "perfBlur": false})
	c.setting(t, "snippets", []map[string]any{{"id": "a1", "name": "follow logs", "command": "journalctl -f", "serverID": web.ID}})
	c.setting(t, "logs:"+web.ID, map[string]any{"kind": "unit", "target": "nginx"})
	return web, db
}

// The data of computer B: the same web server under its own id (a pair), a
// server only B has that jumps through it, and everything the frontend keeps
// per server for it.
func seedB(t *testing.T, c *computer) (web, mail store.Server) {
	t.Helper()
	web = c.server(t, "web (B)", "203.0.113.10", "deploy", 0)
	mail = c.server(t, "mail", "203.0.113.30", "admin", 22)
	mail.JumpID = web.ID
	var err error
	if mail, err = c.st.Save(context.Background(), mail); err != nil {
		t.Fatal(err)
	}
	c.password(t, web.ID, "pw-web-B")
	c.password(t, mail.ID, "pw-mail-B")
	c.setting(t, "settings", map[string]any{"theme": "light", "editorWrap": true, "lockAfter": 5})
	c.setting(t, "snippets", []map[string]any{{"id": "b1", "name": "restart", "command": "systemctl restart app", "serverID": web.ID, "tags": []string{"ops"}}})
	c.setting(t, "logs:"+web.ID, map[string]any{"kind": "file", "target": "/var/log/syslog"})
	c.setting(t, "logs:"+mail.ID, map[string]any{"kind": "unit", "target": "postfix"})
	c.setting(t, "widgets", map[string]any{web.ID: []map[string]any{{"id": "w1", "kind": "cpu"}}, mail.ID: []any{}})
	c.setting(t, "shortcuts", map[string]any{web.ID: []map[string]any{{"id": "k1", "label": "deploy"}}})
	c.setting(t, "deploys:history", map[string]any{web.ID + ":/srv/app": []map[string]any{{"ok": true}}})
	c.setting(t, "window:files", map[string]any{"serverID": web.ID, "x": 10})
	return web, mail
}

func TestFourCellsFake(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	n := 0
	fourCells(t, func(t *testing.T) account {
		n++
		return fakeAccount(t, srv, fmt.Sprintf("cell%d@example.com", n))
	})
}

// fourCells runs the four cases of spec 3.2 (new or used account × empty or
// used computer) on accounts newAccount makes.
func fourCells(t *testing.T, newAccount func(t *testing.T) account) {
	t.Run("new account, empty computer", func(t *testing.T) {
		acc := newAccount(t)
		c := newComputer(t)
		p, res := mergeAll(t, linker(c, acc.sign(t, "C")), false)
		if !p.Empty() {
			t.Errorf("preview of nothing on both sides: %+v", p)
		}
		// The page reads every list's length: an empty one must be [], not null.
		for _, v := range []any{p, res} {
			if j, _ := json.Marshal(v); strings.Contains(string(j), "null") {
				t.Errorf("empty list sent as null: %s", j)
			}
		}
		assertLinked(t, c)
	})

	t.Run("new account, used computer", func(t *testing.T) {
		acc := newAccount(t)
		c := newComputer(t)
		seedA(t, c)
		before := c.files(t)
		d := acc.sign(t, "A")
		p, res := mergeAll(t, linker(c, d), false)
		if got := names(p.Upload); !slices.Equal(got, []string{"db", "web", "dockSize", "theme", "follow logs"}) {
			t.Errorf("upload = %v", got)
		}
		if len(p.Add)+len(p.Differ)+len(p.Pairs) != 0 {
			t.Errorf("preview = %+v; want only uploads", p)
		}
		if res.Uploaded != 5 {
			t.Errorf("uploaded %d, want 5", res.Uploaded)
		}
		// Nothing local changes: the two files are as they were.
		after := c.files(t)
		for _, f := range []string{serversFile, settingsFile} {
			if after[f] != before[f] {
				t.Errorf("%s changed", f)
			}
		}
		got := accountItems(t, d)
		if want := []string{"server/" + c.byName(t)["db"].ID, "server/" + c.byName(t)["web"].ID, "setting/dockSize", "setting/theme", "snippet/a1"}; !sameSet(keysOf(got), want) {
			t.Errorf("account = %v, want %v", keysOf(got), want)
		}
		for _, v := range got {
			for _, secret := range []string{"pw-web-A", "lockAfter", "perfBlur"} {
				if strings.Contains(v, secret) {
					t.Errorf("account holds %q: %s", secret, v)
				}
			}
		}
		assertLinked(t, c)
	})

	t.Run("used account, empty computer", func(t *testing.T) {
		acc := newAccount(t)
		a := newComputer(t)
		web, db := seedA(t, a)
		mergeAll(t, linker(a, acc.sign(t, "A")), false)

		c := newComputer(t)
		p, res := mergeAll(t, linker(c, acc.sign(t, "C")), false)
		if len(p.Add) != 5 || len(p.Upload) != 0 {
			t.Errorf("preview add=%v upload=%v", names(p.Add), names(p.Upload))
		}
		if res.Added != 5 {
			t.Errorf("added %d, want 5", res.Added)
		}
		got := c.byName(t)
		if got["web"].ID != web.ID || got["db"].ID != db.ID || got["db"].JumpID != web.ID {
			t.Errorf("servers here = %+v", got)
		}
		if c.secret(t, web.ID) != "" {
			t.Error("a password came through sync")
		}
		var s map[string]any
		_ = json.Unmarshal([]byte(c.all(t)["settings"]), &s)
		if s["theme"] != "dark" || s["dockSize"] != "large" || s["lockAfter"] != nil {
			t.Errorf("settings here = %v", s)
		}
		if !strings.Contains(c.all(t)["snippets"], `"follow logs"`) {
			t.Errorf("snippets here = %s", c.all(t)["snippets"])
		}
		assertLinked(t, c)
	})

	t.Run("used account, used computer", func(t *testing.T) {
		acc := newAccount(t)
		a := newComputer(t)
		webA, _ := seedA(t, a)
		mergeAll(t, linker(a, acc.sign(t, "A")), false)

		b := newComputer(t)
		webB, mail := seedB(t, b)
		d := acc.sign(t, "B")
		l := linker(b, d)
		p, err := l.Preview(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Pairs) != 1 || p.Pairs[0].Here.LocalID != webB.ID || p.Pairs[0].Account.LocalID != webA.ID {
			t.Fatalf("pairs = %+v", p.Pairs)
		}
		if got := names(p.Upload); !slices.Equal(got, []string{"mail", "editorWrap", "restart"}) {
			t.Errorf("upload = %v", got)
		}
		if got := names(p.Add); !slices.Equal(got, []string{"db", "dockSize", "follow logs"}) {
			t.Errorf("add = %v", got)
		}
		if len(p.Differ) != 1 || p.Differ[0].Name != "theme" || p.Differ[0].Newer != SideAccount {
			t.Errorf("differ = %+v", p.Differ)
		}
		res, err := l.Merge(context.Background(), p.Fingerprint, map[string]bool{webB.ID: true}, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Joined != 1 || len(res.NotJoined) != 0 {
			t.Errorf("result = %+v", res)
		}
		assertJoined(t, b, webB.ID, webA.ID, mail.ID)
		assertLinked(t, b)

		// Both computers' things are in the account, and B's old id is not.
		got := accountItems(t, d)
		for _, k := range []string{"server/" + webA.ID, "server/" + mail.ID, "setting/editorWrap", "snippet/b1", "snippet/a1"} {
			if _, ok := got[k]; !ok {
				t.Errorf("account lacks %s", k)
			}
		}
		if _, ok := got["server/"+webB.ID]; ok {
			t.Error("the joined old id was uploaded")
		}
		if !strings.Contains(got["snippet/b1"], webA.ID) || !strings.Contains(got["server/"+mail.ID], webA.ID) {
			t.Error("uploaded records still point at the old id")
		}
	})
}

// assertJoined checks every trace of the old id moved to the new one on c.
func assertJoined(t *testing.T, c *computer, old, to, jumper string) {
	t.Helper()
	ids := map[string]store.Server{}
	for _, s := range c.servers(t) {
		ids[s.ID] = s
	}
	if _, ok := ids[old]; ok {
		t.Error("the old id is still a server")
	}
	if _, ok := ids[to]; !ok {
		t.Fatal("the account's id is not a server here")
	}
	if ids[jumper].JumpID != to {
		t.Errorf("jump = %q, want %q", ids[jumper].JumpID, to)
	}
	if c.secret(t, to) != "pw-web-B" {
		t.Error("the saved password did not move to the account's id")
	}
	if c.secret(t, old) != "" {
		t.Error("the old id kept its password")
	}
	all := c.all(t)
	for k, v := range all {
		if strings.Contains(k, old) || strings.Contains(v, old) {
			t.Errorf("settings still mention the old id: %s = %s", k, v)
		}
	}
	for _, want := range []struct{ key, has string }{
		{"logs:" + to, "/var/log/syslog"},
		{"widgets", `"` + to + `":[{"id":"w1"`},
		{"shortcuts", `"` + to + `":[{"id":"k1"`},
		{"deploys:history", `"` + to + `:/srv/app"`},
		{"snippets", `"serverID":"` + to + `"`},
		{"window:files", `"serverID":"` + to + `"`},
	} {
		if !strings.Contains(all[want.key], want.has) {
			t.Errorf("%s = %s; want it to hold %s", want.key, all[want.key], want.has)
		}
	}
}

func assertLinked(t *testing.T, c *computer) {
	t.Helper()
	st, err := ReadState(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Step != StepLinked || st.LastAccount == "" || st.Pending != nil {
		t.Errorf("state = %+v", st)
	}
	ss, err := ReadSyncState(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	if ss.Account != st.LastAccount || ss.Versions == nil {
		t.Errorf("sync state = %+v", ss)
	}
}

func names(list []Entry) []string {
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.Name
	}
	return out
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// Preview writes nothing, and Not now (never calling Merge) leaves the
// computer exactly as it was.
func TestPreviewWritesNothing(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)

	b := newComputer(t)
	seedB(t, b)
	before, ring := b.files(t), b.ring.snapshot()
	if _, err := linker(b, acc.sign(t, "B")).Preview(context.Background()); err != nil {
		t.Fatal(err)
	}
	if after := b.files(t); !mapsEqual(after, before) {
		t.Errorf("preview wrote files: %v", keysOf(after))
	}
	if !mapsEqual(b.ring.snapshot(), ring) {
		t.Error("preview touched the keychain")
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// Keep both makes two servers of a pair: both stay here, both are uploaded
// or added, and each keeps its own password.
func TestKeepBoth(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	webA, _ := seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)

	b := newComputer(t)
	webB, _ := seedB(t, b)
	d := acc.sign(t, "B")
	mergeAll(t, linker(b, d), false)
	got := b.byName(t)
	if got["web"].ID != webA.ID || got["web (B)"].ID != webB.ID {
		t.Errorf("servers = %v", keysOf(stringify(got)))
	}
	if b.secret(t, webB.ID) != "pw-web-B" {
		t.Error("B's password is gone")
	}
	items := accountItems(t, d)
	if _, ok := items["server/"+webB.ID]; !ok {
		t.Error("B's server was not uploaded")
	}
	if !strings.Contains(b.all(t)["logs:"+webB.ID], "syslog") {
		t.Error("B's per-server settings moved")
	}
}

func stringify(m map[string]store.Server) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v.ID
	}
	return out
}

// A join that cannot copy the saved password stays two servers, and both
// keep what they had.
func TestJoinThatCannotCopyKeepsBoth(t *testing.T) {
	for name, block := range map[string]func(b *computer, target string){
		"different password already there": func(b *computer, target string) {
			_ = b.sec.Set(target, store.SecretPassword, "something else")
		},
		"keychain refuses": func(b *computer, target string) {
			b.ring.failSet = target + ":password"
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv := fakeapi.New()
			t.Cleanup(srv.Close)
			acc := fakeAccount(t, srv, "a@example.com")
			a := newComputer(t)
			webA, _ := seedA(t, a)
			mergeAll(t, linker(a, acc.sign(t, "A")), false)

			b := newComputer(t)
			webB, mail := seedB(t, b)
			block(b, webA.ID)
			_, res := mergeAll(t, linker(b, acc.sign(t, "B")), true)
			if res.Joined != 0 || len(res.NotJoined) != 1 {
				t.Fatalf("result = %+v", res)
			}
			ids := map[string]store.Server{}
			for _, s := range b.servers(t) {
				ids[s.ID] = s
			}
			if _, ok := ids[webB.ID]; !ok {
				t.Error("B's server is gone")
			}
			if _, ok := ids[webA.ID]; !ok {
				t.Error("the account's server was not added")
			}
			if b.secret(t, webB.ID) != "pw-web-B" {
				t.Error("B's password is gone")
			}
			if ids[mail.ID].JumpID != webB.ID {
				t.Error("a jump moved for a join that did not happen")
			}
			if !strings.Contains(b.all(t)["logs:"+webB.ID], "syslog") {
				t.Error("per-server settings left the old id")
			}
		})
	}
}

// The local copy wins a difference when it was edited later, and goes up;
// an item without a stamp never wins.
func TestDifferences(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	web, db := seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)

	// C got the account's data, then edits web later than A did, and has
	// a different db edited earlier.
	c := newComputer(t)
	mergeAll(t, linker(c, acc.sign(t, "C")), false)
	web.Name, web.UpdatedAt = "web (renamed on C)", "2099-01-01T00:00:00Z"
	db.Name, db.UpdatedAt = "db (old edit)", "2000-01-01T00:00:00Z"
	if err := c.st.ApplyImport(context.Background(), []store.Server{web, db}, nil); err != nil {
		t.Fatal(err)
	}
	// Linking again from scratch (as after signing out and in).
	if err := writeState(c.dir, State{}); err != nil {
		t.Fatal(err)
	}
	d := acc.sign(t, "C2")
	p, _ := mergeAll(t, linker(c, d), false)
	want := map[string]string{"web (renamed on C)": SideHere, "db (old edit)": SideAccount}
	if len(p.Differ) != 2 {
		t.Fatalf("differ = %+v", p.Differ)
	}
	for _, e := range p.Differ {
		if want[e.Name] != e.Newer {
			t.Errorf("%s: newer = %s, want %s", e.Name, e.Newer, want[e.Name])
		}
	}
	got := c.byName(t)
	if _, ok := got["web (renamed on C)"]; !ok {
		t.Error("the later local edit was overwritten")
	}
	if _, ok := got["db"]; !ok {
		t.Error("the account's later edit did not arrive")
	}
	if !strings.Contains(accountItems(t, d)["server/"+web.ID], "renamed on C") {
		t.Error("the later local edit did not go up")
	}
}

func TestMergeRefuses(t *testing.T) {
	ctx := context.Background()
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)
	b := newComputer(t)
	webB, _ := seedB(t, b)
	l := linker(b, acc.sign(t, "B"))
	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before := b.files(t)

	if _, err := l.Merge(ctx, p.Fingerprint, nil, false); !errors.Is(err, ErrUndecided) {
		t.Errorf("no answer for the pair: err = %v", err)
	}
	if _, err := l.Merge(ctx, "stale", map[string]bool{webB.ID: true}, false); !errors.Is(err, ErrChanged) {
		t.Errorf("stale fingerprint: err = %v", err)
	}
	// Another computer changes the account between preview and Merge.
	other := newComputer(t)
	other.server(t, "new elsewhere", "203.0.113.99", "x", 22)
	mergeAll(t, linker(other, acc.sign(t, "O")), false)
	if _, err := l.Merge(ctx, p.Fingerprint, map[string]bool{webB.ID: true}, false); !errors.Is(err, ErrChanged) {
		t.Errorf("account changed since the preview: err = %v", err)
	}
	if after := b.files(t); !mapsEqual(after, before) {
		t.Error("a refused merge wrote something")
	}
}

// A computer last linked with one account does not merge into another
// without being told to, and the preview names both.
func TestAnotherAccount(t *testing.T) {
	ctx := context.Background()
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	first := fakeAccount(t, srv, "first@example.com")
	second := fakeAccount(t, srv, "second@example.com")
	c := newComputer(t)
	seedA(t, c)
	mergeAll(t, linker(c, first.sign(t, "C")), false)

	l := linker(c, second.sign(t, "C"))
	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.PreviousEmail != "first@example.com" || p.Email != "second@example.com" {
		t.Fatalf("preview names %q and %q", p.PreviousEmail, p.Email)
	}
	if _, err := l.Merge(ctx, p.Fingerprint, nil, false); !errors.Is(err, ErrOtherAccount) {
		t.Fatalf("err = %v", err)
	}
	if _, err := l.Merge(ctx, p.Fingerprint, nil, true); err != nil {
		t.Fatal(err)
	}
	st, _ := ReadState(c.dir)
	if st.LastEmail != "second@example.com" {
		t.Errorf("state = %+v", st)
	}
}

// Linking twice finds everything the same and changes nothing.
func TestLinkAgainIsIdempotent(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	b := newComputer(t)
	seedB(t, b)
	d := acc.sign(t, "B")
	mergeAll(t, linker(b, d), false)
	servers, settings := b.files(t)[serversFile], b.files(t)[settingsFile]
	p, _ := mergeAll(t, linker(b, d), false)
	if !p.Empty() || len(p.Same) == 0 {
		t.Errorf("second preview = %+v", p)
	}
	if b.files(t)[serversFile] != servers || b.files(t)[settingsFile] != settings {
		t.Error("linking again rewrote local data")
	}
}

// A record of the account this version cannot read is counted, left alone
// and never stops the link.
func TestUnreadableRecordsAreSkipped(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	d := acc.sign(t, "A")
	// A record sealed under another key: the server cannot tell.
	other := fakeAccount(t, srv, "other@example.com")
	stranger := newCodec(t, other.keys, d.user)
	it := mustItem(t, stranger)
	if _, err := d.remote.Push(context.Background(), apiPush(t, it)); err != nil {
		t.Fatal(err)
	}
	c := newComputer(t)
	seedA(t, c)
	p, _ := mergeAll(t, linker(c, d), false)
	if p.Unreadable != 1 {
		t.Errorf("unreadable = %d", p.Unreadable)
	}
	assertLinked(t, c)
}
