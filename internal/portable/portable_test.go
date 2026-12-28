package portable

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/store"
)

// memRing is an in-memory keychain.
type memRing struct{ m map[string]string }

func (r *memRing) Set(service, user, secret string) error { r.m[service+"|"+user] = secret; return nil }
func (r *memRing) Get(service, user string) (string, error) {
	v, ok := r.m[service+"|"+user]
	if !ok {
		return "", store.ErrNoSecret
	}
	return v, nil
}
func (r *memRing) Delete(service, user string) error {
	if _, ok := r.m[service+"|"+user]; !ok {
		return store.ErrNoSecret
	}
	delete(r.m, service+"|"+user)
	return nil
}

type env struct {
	st   *store.Store
	set  *store.Settings
	ring *memRing
	sec  *store.Secrets
}

func newEnv(t *testing.T) env {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "davish")
	ring := &memRing{m: map[string]string{}}
	sec := store.NewSecrets(ring)
	return env{
		st:   store.New(dir, sec),
		set:  store.NewSettings(dir, slog.New(slog.NewTextHandler(io.Discard, nil))),
		ring: ring,
		sec:  sec,
	}
}

func (e env) save(t *testing.T, name, host string) store.Server {
	t.Helper()
	s, err := e.st.Save(context.Background(), store.Server{Name: name, Host: host, User: "u", Auth: store.AuthAgent})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func rec(id, name, host string) Record {
	return Record{ID: id, Name: name, Host: host, Port: 22, User: "u", Auth: store.AuthAgent}
}

func bundle(rs ...Record) Bundle {
	return Bundle{Format: Format, Version: Version, Servers: rs}
}

func names(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Name
	}
	return out
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	srv := store.Server{ID: "0123456789abcdef", Name: "a", Host: "a.example.com", Port: 22, User: "u",
		Auth: store.AuthKey, KeyPath: "~/.ssh/id", ControlPath: "/tmp/sock", Distro: "ubuntu",
		ProxyCommand: "nc %h %p", ProxyTrust: "trusted-hash", UpdatedAt: "2030-01-01T00:00:00Z", Version: 4}
	b := Build([]store.Server{srv}, map[string]string{
		SettingsKey: `{"theme":"dark","lockAfter":5,"terminalGpu":true}`,
		// A top-level key of the same name is some other state, not a setting.
		"editorWrap": `true`,
	}, time.Unix(0, 0))
	raw, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	// What stays on its machine must not be in the file at all.
	for _, leak := range []string{"trusted-hash", "/tmp/sock", "ubuntu", "lockAfter", "terminalGpu", "editorWrap"} {
		if contains(raw, leak) {
			t.Errorf("file carries %q", leak)
		}
	}
	got, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Servers) != 1 || got.Servers[0].KeyPath != "~/.ssh/id" || got.Servers[0].Version != 4 {
		t.Fatalf("servers = %+v", got.Servers)
	}
	if string(got.Settings["theme"]) != `"dark"` || len(got.Settings) != 1 {
		t.Fatalf("settings = %v", got.Settings)
	}
}

func contains(b []byte, s string) bool { return strings.Contains(string(b), s) }

func TestDecodeRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		in   string
		want error
	}{
		"not json":     {`nope`, ErrFormat},
		"other format": {`{"format":"x","version":1}`, ErrFormat},
		"version zero": {`{"format":"davish-export","version":0}`, ErrFormat},
		"newer":        {`{"format":"davish-export","version":2}`, ErrNewer},
	} {
		if _, err := Decode([]byte(tc.in)); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
	// Fields a later version adds are ignored, not an error.
	if _, err := Decode([]byte(`{"format":"davish-export","version":1,"servers":[],"future":{"x":1}}`)); err != nil {
		t.Errorf("unknown field: %v", err)
	}
}

// The #296 rule: a merge must leave alone every server the file does not
// list, and an overwrite must remove exactly the ones its preview named.
func TestMergeLeavesLocalOnlyServersAndPasswords(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	mine := e.save(t, "only-here", "here.example.com")
	if err := e.sec.Set(mine.ID, store.SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	b := bundle(rec("0123456789abcdef", "from-file", "file.example.com"))

	p, err := Preview(ctx, e.st, e.set, b, Merge)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Remove) != 0 {
		t.Fatalf("a merge listed removals: %v", names(p.Remove))
	}
	if _, err := Apply(ctx, e.st, e.set, b, Merge, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	got, _ := e.st.Servers(ctx)
	if len(got) != 2 || got[0].ID != mine.ID {
		t.Fatalf("servers = %+v", got)
	}
	if _, err := e.sec.Get(mine.ID, store.SecretPassword); err != nil {
		t.Errorf("merge lost a saved password: %v", err)
	}
}

// A nil slice is JSON null. The import dialog reads .length on every list, so
// a Merge preview (Remove is always empty) must send [] rather than null.
func TestPreviewJSONEmptyListsAreArrays(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	here := e.save(t, "web", "web.example.com")
	b := bundle(rec(here.ID, "web", "web.example.com"), rec("0123456789abcdef", "from-file", "file.example.com"))

	p, err := Preview(ctx, e.st, e.set, b, Merge)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Add) != 1 {
		t.Fatalf("add = %v; want the server from the file", names(p.Add))
	}
	if p.Remove == nil {
		t.Fatal("merge remove is nil; JSON would be null and the preview would not render")
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"add", "update", "remove", "same", "keep", "skip", "notes", "settings"} {
		v, ok := got[key]
		if !ok {
			t.Errorf("%s missing from preview JSON", key)
			continue
		}
		if string(v) == "null" {
			t.Errorf("%s is JSON null; want an array so the preview can read .length", key)
		}
		if len(v) == 0 || v[0] != '[' {
			t.Errorf("%s = %s; want a JSON array", key, v)
		}
	}
	if string(got["remove"]) != "[]" {
		t.Errorf("merge remove = %s; want []", got["remove"])
	}

	// Same servers already here: every change list is empty, still arrays.
	same := bundle(rec(here.ID, "web", "web.example.com"))
	idle, err := Preview(ctx, e.st, e.set, same, Merge)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(idle)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"add", "update", "remove", "settings"} {
		if string(got[key]) != "[]" {
			t.Errorf("idle merge %s = %s; want []", key, got[key])
		}
	}
}

func TestOverwriteRemovesExactlyWhatPreviewNamed(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	keep := e.save(t, "in-both", "both.example.com")
	gone := e.save(t, "only-here", "here.example.com")
	if err := e.sec.Set(gone.ID, store.SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	if err := e.sec.Set(keep.ID, store.SecretPassword, "pw2"); err != nil {
		t.Fatal(err)
	}
	r := rec(keep.ID, "in-both", "both.example.com")
	r.Name = "renamed-by-file"
	b := bundle(r)

	p, err := Preview(ctx, e.st, e.set, b, Overwrite)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(p.Remove); len(got) != 1 || got[0] != "only-here" {
		t.Fatalf("preview removes %v; want only-here", got)
	}
	if _, err := Apply(ctx, e.st, e.set, b, Overwrite, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	got, _ := e.st.Servers(ctx)
	if len(got) != 1 || got[0].Name != "renamed-by-file" {
		t.Fatalf("servers = %+v", got)
	}
	if _, err := e.sec.Get(gone.ID, store.SecretPassword); err == nil {
		t.Error("removed server kept its password")
	}
	if v, err := e.sec.Get(keep.ID, store.SecretPassword); err != nil || v != "pw2" {
		t.Errorf("a server that stayed lost its password: %q %v", v, err)
	}
}

func TestOverwriteWithNothingToReplaceWithIsRefused(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.save(t, "a", "a.example.com")
	b := bundle()
	p, _ := Preview(ctx, e.st, e.set, b, Overwrite)
	if len(p.Remove) != 1 {
		t.Fatalf("preview = %+v", p)
	}
	if _, err := Apply(ctx, e.st, e.set, b, Overwrite, p.Fingerprint); err == nil {
		t.Fatal("an empty file wiped the server list")
	}
	if got, _ := e.st.Servers(ctx); len(got) != 1 {
		t.Fatalf("servers = %+v", got)
	}
}

// If the servers change between the preview and the confirmation, the user
// confirmed something else: nothing is written.
func TestApplyRefusesStalePreview(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.save(t, "a", "a.example.com")
	b := bundle(rec("0123456789abcdef", "x", "x.example.com"))
	p, _ := Preview(ctx, e.st, e.set, b, Overwrite)
	e.save(t, "added-after-preview", "late.example.com")
	_, err := Apply(ctx, e.st, e.set, b, Overwrite, p.Fingerprint)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.FSStale {
		t.Fatalf("err = %v; want FS_STALE", err)
	}
	if got, _ := e.st.Servers(ctx); len(got) != 2 {
		t.Fatalf("a stale import still wrote: %+v", got)
	}
}

func TestMergeUpdatesOnlyWhatIsProvablyNewer(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	local := e.save(t, "old-name", "a.example.com")
	local.UpdatedAt, local.Version = "2030-06-01T00:00:00Z", 2
	if err := e.st.ApplyImport(ctx, []store.Server{local}, nil); err != nil {
		t.Fatal(err)
	}

	older := rec(local.ID, "file-older", "a.example.com")
	older.UpdatedAt = "2030-01-01T00:00:00Z"
	newer := rec(local.ID, "file-newer", "a.example.com")
	newer.UpdatedAt = "2031-01-01T00:00:00Z"
	unstamped := rec(local.ID, "file-unstamped", "a.example.com")

	for name, tc := range map[string]struct {
		r    Record
		upd  int
		keep string
	}{
		"older":     {older, 0, ReasonLocalNewer},
		"newer":     {newer, 1, ""},
		"unstamped": {unstamped, 0, ReasonNoStamp},
	} {
		p, err := Preview(ctx, e.st, e.set, bundle(tc.r), Merge)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Update) != tc.upd || (tc.keep != "" && (len(p.Keep) != 1 || p.Keep[0].Reason != tc.keep)) {
			t.Errorf("%s: update=%v keep=%v", name, p.Update, p.Keep)
		}
	}
}

func TestIdenticalServerIsNotAChange(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	s := e.save(t, "a", "a.example.com")
	p, _ := Preview(ctx, e.st, e.set, Build([]store.Server{s}, nil, time.Now()), Merge)
	if !p.Empty() || len(p.Same) != 1 {
		t.Fatalf("plan = %+v", p)
	}
}

// What a file brings is checked again: a bad record is listed and skipped,
// and one bad record does not stop the good ones.
func TestBadRecordsAreSkippedNotFatal(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	bad := []Record{
		rec("../../etc/passwd", "path id", "a.example.com"),
		rec("0123456789abcde1", "bad host", "not a host!"),
		{ID: "0123456789abcde2", Name: "key without path", Host: "a.example.com", Port: 22, User: "u", Auth: store.AuthKey},
		rec("0123456789abcde3", "dup", "a.example.com"),
		rec("0123456789abcde3", "dup", "a.example.com"),
	}
	good := rec("0123456789abcde4", "good", "g.example.com")
	b := bundle(append(bad, good)...)
	p, _ := Preview(ctx, e.st, e.set, b, Merge)
	if got := names(p.Add); len(got) != 2 || got[1] != "good" {
		t.Fatalf("add = %v", got)
	}
	if len(p.Skip) != 4 {
		t.Fatalf("skip = %v", p.Skip)
	}
	if _, err := Apply(ctx, e.st, e.set, b, Merge, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
}

func TestProxyCommandFromFileIsFlaggedAndNotTrusted(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	r := rec("0123456789abcdef", "p", "p.example.com")
	r.ProxyCommand = "nc %h %p"
	b := bundle(r)
	p, _ := Preview(ctx, e.st, e.set, b, Merge)
	if len(p.Notes) != 1 || p.Notes[0].Reason != ReasonProxy {
		t.Fatalf("notes = %v", p.Notes)
	}
	if _, err := Apply(ctx, e.st, e.set, b, Merge, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	got, _ := e.st.Servers(ctx)
	if got[0].ProxyTrust != "" {
		t.Fatalf("imported proxy command is trusted: %q", got[0].ProxyTrust)
	}
}

func TestJumpLoopAndMissingJumpAreDropped(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	a := rec("0123456789abcde1", "a", "a.example.com")
	a.JumpID = "0123456789abcde2"
	b := rec("0123456789abcde2", "b", "b.example.com")
	b.JumpID = "0123456789abcde1"
	c := rec("0123456789abcde3", "c", "c.example.com")
	c.JumpID = "ffffffffffffffff"
	bun := bundle(a, b, c)
	p, _ := Preview(ctx, e.st, e.set, bun, Merge)
	if _, err := Apply(ctx, e.st, e.set, bun, Merge, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	for _, s := range mustServers(t, e) {
		if s.Name == "c" && s.JumpID != "" {
			t.Errorf("a jump to nowhere was kept: %+v", s)
		}
	}
	if len(p.Notes) < 2 {
		t.Errorf("notes = %v; want the loop and the missing jump reported", p.Notes)
	}
}

func mustServers(t *testing.T, e env) []store.Server {
	t.Helper()
	got, err := e.st.Servers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Settings that guard the app are never taken from a file, and Merge keeps
// the ones already set here.
func TestSettingsAllowlist(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	if err := e.set.Set(SettingsKey, `{"theme":"light"}`); err != nil {
		t.Fatal(err)
	}
	b := bundle()
	b.Settings = map[string]json.RawMessage{
		"theme":      json.RawMessage(`"dark"`),
		"editorWrap": json.RawMessage(`true`),
		"lockAfter":  json.RawMessage(`0`),
		"sudoPrompt": json.RawMessage(`false`),
		"autoUpdate": json.RawMessage(`false`),
		"dockSize":   json.RawMessage(`{broken`),
	}
	p, _ := Preview(ctx, e.st, e.set, b, Merge)
	if len(p.Settings) != 1 || p.Settings[0] != "editorWrap" {
		t.Fatalf("merge settings = %v; want only editorWrap", p.Settings)
	}
	p, _ = Preview(ctx, e.st, e.set, b, Overwrite)
	if len(p.Settings) != 2 {
		t.Fatalf("overwrite settings = %v; want theme and editorWrap", p.Settings)
	}
	if _, err := Apply(ctx, e.st, e.set, b, Overwrite, p.Fingerprint); err == nil {
		t.Fatal("overwrite with no servers should be refused")
	}
	all, _ := e.set.All()
	if _, ok := all["lockAfter"]; ok {
		t.Error("lockAfter came from a file")
	}
	if all[SettingsKey] != `{"theme":"light"}` {
		t.Errorf("a refused import wrote settings: %s", all[SettingsKey])
	}
}

func TestOverwriteKeepsLocalOnlyFields(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	s := e.save(t, "a", "a.example.com")
	if err := e.st.SetDistro(ctx, s.ID, "ubuntu"); err != nil {
		t.Fatal(err)
	}
	r := rec(s.ID, "a2", "a.example.com")
	b := bundle(r)
	p, _ := Preview(ctx, e.st, e.set, b, Overwrite)
	if _, err := Apply(ctx, e.st, e.set, b, Overwrite, p.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if got := mustServers(t, e); got[0].Distro != "ubuntu" {
		t.Errorf("an update dropped the distro found on this machine: %+v", got[0])
	}
}
