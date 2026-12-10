package appimport

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// tabbyFixture copies testdata/tabby/config.yaml with KEYPATH replaced by a
// key file it creates.
func tabbyFixture(t *testing.T) (path, key string) {
	t.Helper()
	dir := t.TempDir()
	key = filepath.Join(dir, "id_test")
	if err := os.WriteFile(key, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/tabby/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "config.yaml")
	body := strings.ReplaceAll(string(raw), "KEYPATH", filepath.ToSlash(key))
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil { //nolint:gosec // a path under t.TempDir()
		t.Fatal(err)
	}
	return path, filepath.ToSlash(key)
}

func writeTabby(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func byName(t *testing.T, s Sessions, name string) Session {
	t.Helper()
	for _, x := range s.Sessions {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no session %q", name)
	return Session{}
}

func sorted(n []string) []string {
	out := slices.Clone(n)
	slices.Sort(out)
	return out
}

func codeOf(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestLoadTabby(t *testing.T) {
	path, key := tabbyFixture(t)
	got, err := LoadTabby(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != path {
		t.Errorf("Path = %q", got.Path)
	}
	check := func(name string, want Session) {
		t.Helper()
		s := byName(t, got, name)
		s.ID = ""
		s.Name = ""
		s.Notes = sorted(s.Notes)
		want.Notes = sorted(want.Notes)
		if fmt.Sprintf("%+v", s) != fmt.Sprintf("%+v", want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, s, want)
		}
	}
	check("bastion", Session{Group: "Production", Address: "bastion.example.com", User: "deploy", Port: 2222})
	check("web-1", Session{Group: "Production / Web", Address: "web1.internal", User: "www", Port: 22, KeyFile: key,
		Jump: []string{"ssh:custom:bastion:1111"}, Notes: []string{NoteMoreKeys, NoteTunnel}})
	check("legacy-db", Session{Group: "Old Servers", Address: "10.0.0.5", User: "admin", Port: 22, Password: true,
		Notes: []string{NotePassword}})
	check("vaulted", Session{Address: "vaulted.example.com", User: "ops", Port: 22, Notes: []string{NoteKeyInApp, NoteProxy}})
	check("lost-key", Session{Address: "lost.example.com", User: "ops", Port: 22, KeyFile: `C:\Users\x\.ssh\id_rsa`,
		Notes: []string{NoteKeyMissing}})
	check("via-proxy", Session{Address: "inner.example.com", User: "ops", Port: 22,
		ProxyCommand: "cloudflared access ssh --hostname %h", Jump: []string{"ssh:custom:bastion:1111"}})
	check("broken-jump", Session{Address: "lonely.example.com", User: "ops", Port: 22, Jump: []string{"openssh-config:abcdef"}})
	if byName(t, got, "web-1").ID != "ssh:custom:web-1:2222" {
		t.Error("ID is not the profile id")
	}
	wantSkip := []Skipped{{Name: "no-host", Reason: SkipNoHost}, {Name: "console", Reason: SkipProtocol}}
	if len(got.Skipped) != 2 || !slices.Contains(got.Skipped, wantSkip[0]) || !slices.Contains(got.Skipped, wantSkip[1]) {
		t.Errorf("Skipped = %+v", got.Skipped)
	}
	if len(got.Sessions) != 7 {
		t.Errorf("%d sessions", len(got.Sessions))
	}
}

func TestListTabby(t *testing.T) {
	path, _ := tabbyFixture(t)
	found, err := LoadTabby(path)
	if err != nil {
		t.Fatal(err)
	}
	l := List(found, nil, "me")
	by := map[string]Candidate{}
	for _, c := range l.Sessions {
		by[c.Name] = c
	}
	if !slices.Contains(by["broken-jump"].Notes, NoteJumpMissing) {
		t.Error("broken-jump lacks jumpMissing")
	}
	vp := by["via-proxy"]
	if len(vp.Jump) != 0 || slices.Contains(vp.Notes, NoteJumpMissing) {
		t.Errorf("via-proxy = %+v", vp)
	}
	if by["web-1"].Via != "bastion" {
		t.Errorf("Via = %q", by["web-1"].Via)
	}
}

func TestTabbyNoSecrets(t *testing.T) {
	path, _ := tabbyFixture(t)
	found, err := LoadTabby(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(List(found, nil, "me"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SECRET-MARKER") || strings.Contains(fmt.Sprintf("%#v", found), "SECRET-MARKER") {
		t.Error("a password leaked")
	}
}

func TestTabbyKey(t *testing.T) {
	for _, c := range []struct {
		entry, host, user, path string
		inApp                   bool
	}{
		{"file:///home/a/.ssh/%h.key", "web1", "u", "/home/a/.ssh/web1.key", false},
		{"~/.ssh/id_%r", "h", "bob", "~/.ssh/id_bob", false},
		{"vault://k1", "h", "u", "", true},
	} {
		p, in := tabbyKey(c.entry, c.host, c.user)
		if p != c.path || in != c.inApp {
			t.Errorf("tabbyKey(%q) = %q, %v", c.entry, p, in)
		}
	}
}

func TestTabbyEnvUser(t *testing.T) {
	t.Setenv("DAVISH_TEST_TABBY_USER", "envuser")
	p := writeTabby(t, "version: 8\nprofiles:\n  - id: a\n    type: ssh\n    name: a\n    options:\n      host: h.example.com\n      user: $DAVISH_TEST_TABBY_USER\n")
	got, err := LoadTabby(p)
	if err != nil {
		t.Fatal(err)
	}
	// The variable is never read: no user here, the local user in List.
	if len(got.Sessions) != 1 || got.Sessions[0].User != "" {
		t.Errorf("%+v", got.Sessions)
	}
	l := List(got, nil, "me")
	if c := byID(t, l, "a"); c.User != "me" {
		t.Errorf("user = %q, want me", c.User)
	}
	if strings.Contains(fmt.Sprintf("%+v", l), "envuser") {
		t.Error("the environment value leaked")
	}
}

func TestTabbyGroupWithoutID(t *testing.T) {
	p := writeTabby(t, "version: 8\ngroups:\n  - name: NoId\n    defaults:\n      ssh:\n        options:\n          user: grp\nprofiles:\n  - id: a\n    type: ssh\n    name: a\n    options:\n      host: h.example.com\n")
	got, err := LoadTabby(p)
	if err != nil {
		t.Fatal(err)
	}
	s := byName(t, got, "a")
	if s.Group != "" || s.User == "grp" {
		t.Errorf("%+v", s)
	}
}

func TestLoadTabbyRefused(t *testing.T) {
	for body, want := range map[string]apperr.Code{
		"encrypted: true\nversion: 8\n": apperr.ImportConfigEncrypted,
		"version: 2\n":                  apperr.ImportConfigOld,
		"ssh:\n  connections: []\n":     apperr.ImportConfigOld,
	} {
		if _, err := LoadTabby(writeTabby(t, body)); codeOf(err) != want {
			t.Errorf("%q: %v", body, err)
		}
	}
}

func TestLoadTabbyNotTabby(t *testing.T) {
	for _, body := range []string{"- a\n- b\n", "just text", "a: [b"} {
		if _, err := LoadTabby(writeTabby(t, body)); codeOf(err) != apperr.ImportFormatUnknown {
			t.Errorf("%q: %v", body, err)
		}
	}
	big := writeTabby(t, "version: 8\n# "+strings.Repeat("x", 4<<20)+"\n")
	if _, err := LoadTabby(big); codeOf(err) != apperr.InvalidInput {
		t.Errorf("big: %v", err)
	}
	if _, err := LoadTabby(t.TempDir()); codeOf(err) != apperr.InvalidInput {
		t.Errorf("dir: %v", err)
	}
	if _, err := LoadTabby(filepath.Join(t.TempDir(), "none.yaml")); codeOf(err) != apperr.NotFound {
		t.Errorf("missing: %v", err)
	}
	got, err := LoadTabby(writeTabby(t, "\ufeffversion: 8\n"))
	if err != nil || len(got.Sessions) != 0 {
		t.Errorf("BOM: %v %+v", err, got)
	}
	if got, err := LoadTabby(""); err != nil || len(got.Sessions) != 0 {
		t.Errorf("empty path: %v", err)
	}
}

func TestTabbyCandidates(t *testing.T) {
	none := func(string) string { return "" }
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		goos string
		env  func(string) string
		want []string
	}{
		{"darwin", none, []string{filepath.FromSlash("/h/Library/Application Support/tabby/config.yaml")}},
		{"windows", env(map[string]string{"APPDATA": `C:\A`}), []string{filepath.Join(`C:\A`, "tabby", "config.yaml")}},
		{"linux", env(map[string]string{"XDG_CONFIG_HOME": "/x"}), []string{filepath.FromSlash("/x/tabby/config.yaml")}},
		{"linux", none, []string{filepath.FromSlash("/h/.config/tabby/config.yaml")}},
		{"linux", env(map[string]string{"TABBY_CONFIG_DIRECTORY": "/p", "XDG_CONFIG_HOME": "/x"}), []string{filepath.FromSlash("/p/config.yaml")}},
	} {
		got := tabbyCandidates(c.goos, "/h", c.env)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.goos, got, c.want)
		}
	}
}

// A key path on another machine is not looked at while listing: on Windows
// that look alone sends the login hash there. It reads as missing, though
// the file named is there: "//" on Unix still opens the local file, and so
// does an NT path on Windows.
func TestTabbyNetworkKeyIsNotLookedAt(t *testing.T) {
	key := filepath.Join(t.TempDir(), "id_test")
	if err := os.WriteFile(key, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	remote := "/" + key
	if runtime.GOOS == "windows" {
		remote = `\??\` + key
	}
	for _, path := range []string{remote, `\\host\share\key`} {
		p := writeTabby(t, "version: 8\nprofiles:\n  - id: a\n    type: ssh\n    name: a\n    options:\n      host: h.example.com\n      privateKeys:\n        - 'file://"+path+"'\n")
		got, err := LoadTabby(p)
		if err != nil {
			t.Fatal(err)
		}
		if s := byName(t, got, "a"); s.KeyFile != path || !slices.Contains(s.Notes, NoteKeyMissing) {
			t.Errorf("%q: got %+v; want the key noted as missing", path, s)
		}
	}
}
