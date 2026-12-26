package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// fakeKeyring is an in-memory Keyring; tests never touch the real keychain.
type fakeKeyring struct {
	m   map[string]string
	err error
	// delErr fails Delete only: a keychain that answers but cannot remove.
	delErr error
}

func newFakeKeyring() *fakeKeyring { return &fakeKeyring{m: map[string]string{}} }

func (f *fakeKeyring) Set(service, user, secret string) error {
	if f.err != nil {
		return f.err
	}
	f.m[service+"|"+user] = secret
	return nil
}

func (f *fakeKeyring) Get(service, user string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	v, ok := f.m[service+"|"+user]
	if !ok {
		return "", ErrNoSecret
	}
	return v, nil
}

func (f *fakeKeyring) Delete(service, user string) error {
	if f.err != nil {
		return f.err
	}
	if f.delErr != nil {
		return f.delErr
	}
	if _, ok := f.m[service+"|"+user]; !ok {
		return ErrNoSecret
	}
	delete(f.m, service+"|"+user)
	return nil
}

func newTestStore(t *testing.T) (*Store, *fakeKeyring, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "davish")
	kr := newFakeKeyring()
	return New(dir, NewSecrets(kr)), kr, dir
}

func vps() Server {
	return Server{Name: "dangth-vps", Host: "vps.example.com", User: "dangth", Auth: AuthAgent}
}

func codeOf(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestEmptyStore(t *testing.T) {
	s, _, _ := newTestStore(t)
	got, err := s.Servers(context.Background())
	if err != nil || len(got) != 0 {
		t.Fatalf("Servers() = %v, %v; want empty, nil", got, err)
	}
}

func TestSaveAddsThenUpdates(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)

	added, err := s.Save(ctx, vps())
	if err != nil {
		t.Fatal(err)
	}
	if added.ID == "" || added.Port != 22 {
		t.Fatalf("added = %+v; want an ID and default port 22", added)
	}

	added.Name = "  production  "
	if _, err := s.Save(ctx, added); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Servers(ctx)
	if len(got) != 1 || got[0].Name != "production" {
		t.Fatalf("Servers() = %+v; want one server named production", got)
	}

	missing := added
	missing.ID = "nope"
	if _, err := s.Save(ctx, missing); codeOf(err) != apperr.NotFound {
		t.Errorf("update unknown id: err = %v; want NOT_FOUND", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Server)
	}{
		{"empty name", func(s *Server) { s.Name = " " }},
		{"host with space", func(s *Server) { s.Host = "evil host" }},
		{"host with shell", func(s *Server) { s.Host = "$(reboot)" }},
		{"port too big", func(s *Server) { s.Port = 70000 }},
		{"bad user", func(s *Server) { s.User = "root; rm" }},
		{"user starting with dash", func(s *Server) { s.User = "-oProxyCommand=x" }},
		{"user starting with @", func(s *Server) { s.User = "@example.com" }},
		{"user too long", func(s *Server) { s.User = strings.Repeat("a", 129) }},
		{"user with a space", func(s *Server) { s.User = `DOMAIN\j doe` }},
		{"user with a quote", func(s *Server) { s.User = `j'doe` }},
		{"unknown auth", func(s *Server) { s.Auth = "magic" }},
		{"unknown connection type", func(s *Server) { s.Protocol = "telnet" }},
		{"key without path", func(s *Server) { s.Auth = AuthKey }},
		{"bad color", func(s *Server) { s.Color = "red" }},
		{"notes too long", func(s *Server) { s.Notes = strings.Repeat("a", 20001) }},
		{"notes with a control character", func(s *Server) { s.Notes = "a\x00b" }},
		{"relative control path", func(s *Server) { s.ControlPath = "mux.sock" }},
		{"control path with jump", func(s *Server) { s.ControlPath = "/tmp/m.sock"; s.JumpID = "other" }},
		{"proxy command with jump", func(s *Server) {
			s.ProxyCommand = "nc %h %p"
			s.JumpID = "other"
		}},
		{"proxy command with control path", func(s *Server) {
			s.ProxyCommand = "nc %h %p"
			s.ControlPath = "/tmp/m.sock"
		}},
		{"proxy command too long", func(s *Server) {
			s.ProxyCommand = strings.Repeat("a", 2049)
		}},
		{"proxy command with newline", func(s *Server) {
			s.ProxyCommand = "nc %h %p\nrm -rf ~"
		}},
		{"group too long", func(s *Server) { s.Group = strings.Repeat("a", 41) }},
		{"group with control char", func(s *Server) { s.Group = "my\x00app" }},
		{"tag too long", func(s *Server) { s.Tag = strings.Repeat("a", 25) }},
		{"tag with control char", func(s *Server) { s.Tag = "pr\x00od" }},
	}
	s, _, _ := newTestStore(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := vps()
			tt.edit(&srv)
			if _, err := s.Save(context.Background(), srv); codeOf(err) != apperr.InvalidInput {
				t.Errorf("err = %v; want INVALID_INPUT", err)
			}
		})
	}

	for _, user := range []string{"root", "deploy-bot", "jane.doe@example.com", "jdoe@CORP.EXAMPLE.COM",
		// A privileged-access manager's proxy login (#401).
		`corp.example.com\jdoe+admin+srv01.example.com`, `DOMAIN\jdoe`, "jdoe+root+db01", strings.Repeat("a", 128)} {
		srv := vps()
		srv.User = user
		if _, err := s.Save(context.Background(), srv); err != nil {
			t.Errorf("user %q rejected: %v", user, err)
		}
	}

	for _, host := range []string{"10.0.0.5", "::1", "my-vps", "a.b.example.org"} {
		srv := vps()
		srv.Host = host
		if _, err := s.Save(context.Background(), srv); err != nil {
			t.Errorf("host %q rejected: %v", host, err)
		}
	}

	srv := vps()
	srv.ProxyCommand = "websocat -b - ws://sandbox.stable.example.net:8080/arca/tunnel"
	if _, err := s.Save(context.Background(), srv); err != nil {
		t.Errorf("a websocat proxy command rejected: %v", err)
	}
}

func TestTag(t *testing.T) {
	s, _, _ := newTestStore(t)
	ctx := context.Background()

	srv := vps()
	srv.Tag = "  my   prod \t"
	saved, err := s.Save(ctx, srv)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.Tag != "my prod" {
		t.Errorf("tag = %q; want whitespace trimmed and collapsed", saved.Tag)
	}

	// Exactly the limit passes, counted in characters rather than bytes.
	srv = vps()
	srv.Tag = strings.Repeat("é", maxTagLen)
	if _, err := s.Save(ctx, srv); err != nil {
		t.Errorf("tag at the limit rejected: %v", err)
	}

	// An untagged server leaves the field out of servers.json.
	srv = vps()
	untagged, err := s.Save(ctx, srv)
	if err != nil {
		t.Fatalf("save untagged: %v", err)
	}
	if untagged.Tag != "" {
		t.Errorf("tag = %q; want empty", untagged.Tag)
	}
}

func TestGroup(t *testing.T) {
	s, _, _ := newTestStore(t)
	ctx := context.Background()

	srv := vps()
	srv.Group = "  my   amazing\tapp "
	saved, err := s.Save(ctx, srv)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved.Group != "my amazing app" {
		t.Errorf("group = %q; want whitespace trimmed and collapsed", saved.Group)
	}

	// The limit counts characters, not bytes.
	srv = vps()
	srv.Group = strings.Repeat("é", maxGroupLen)
	if _, err := s.Save(ctx, srv); err != nil {
		t.Errorf("group at the limit rejected: %v", err)
	}

	// A server without a group stays without one.
	got, err := s.Save(ctx, vps())
	if err != nil {
		t.Fatalf("save ungrouped: %v", err)
	}
	if got.Group != "" {
		t.Errorf("group = %q; want empty", got.Group)
	}
}

func TestKeyPathOnlyForKeyAuth(t *testing.T) {
	s, _, _ := newTestStore(t)
	srv := vps()
	srv.KeyPath = "/home/u/.ssh/id_ed25519"
	got, err := s.Save(context.Background(), srv)
	if err != nil || got.KeyPath != "" {
		t.Fatalf("agent auth kept key path %q (err %v)", got.KeyPath, err)
	}
}

func TestFileHoldsNoSecretsAndIsPrivate(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newTestStore(t)
	srv, err := s.Save(ctx, vps())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.secrets.Set(srv.ID, SecretPassword, "hunter2-very-secret"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, serversFile)) //nolint:gosec // path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "hunter2") {
		t.Fatal("servers.json contains the password")
	}

	if runtime.GOOS == "windows" {
		return // POSIX modes do not apply
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, serversFile): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o; want %o", filepath.Base(path), got, want)
		}
	}
}

func TestNoTempFilesLeft(t *testing.T) {
	s, _, dir := newTestStore(t)
	for range 3 {
		if _, err := s.Save(context.Background(), vps()); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("config dir has %d entries; want only servers.json", len(entries))
	}
}

func TestDeleteRemovesSecrets(t *testing.T) {
	ctx := context.Background()
	s, kr, _ := newTestStore(t)
	a, _ := s.Save(ctx, vps())
	b, _ := s.Save(ctx, vps())
	_ = s.secrets.Set(a.ID, SecretPassword, "pw-a")
	_ = s.secrets.Set(a.ID, SecretPassphrase, "pp-a")
	_ = s.secrets.Set(b.ID, SecretPassword, "pw-b")

	if err := s.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Servers(ctx)
	if len(got) != 1 || got[0].ID != b.ID {
		t.Fatalf("Servers() = %+v; want only b", got)
	}
	if len(kr.m) != 1 {
		t.Errorf("keychain has %d entries; want only b's password", len(kr.m))
	}
	if err := s.Delete(ctx, a.ID); codeOf(err) != apperr.NotFound {
		t.Errorf("second delete: err = %v; want NOT_FOUND", err)
	}
}

func TestForgetSecretsKeepsServers(t *testing.T) {
	ctx := context.Background()
	s, kr, _ := newTestStore(t)
	a, _ := s.Save(ctx, vps())
	b, _ := s.Save(ctx, vps())
	_ = s.secrets.Set(a.ID, SecretPassword, "pw-a")
	_ = s.secrets.Set(b.ID, SecretPassphrase, "pp-b")
	_ = kr.Set("davish", "app-lock:hash", "kept")

	if err := s.ForgetSecrets(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Servers(ctx); len(got) != 2 {
		t.Errorf("servers = %d; want both kept", len(got))
	}
	if len(kr.m) != 1 {
		t.Errorf("keychain = %v; want only the entry that is not a server secret", kr.m)
	}
}

func TestReorder(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	a, _ := s.Save(ctx, vps())
	b, _ := s.Save(ctx, vps())
	c, _ := s.Save(ctx, vps())

	if err := s.Reorder(ctx, []string{c.ID, a.ID, b.ID}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Servers(ctx)
	if got[0].ID != c.ID || got[1].ID != a.ID || got[2].ID != b.ID {
		t.Errorf("order = %s %s %s; want c a b", got[0].ID, got[1].ID, got[2].ID)
	}

	for name, ids := range map[string][]string{
		"missing one": {a.ID, b.ID},
		"duplicate":   {a.ID, a.ID, b.ID},
		"unknown":     {a.ID, b.ID, "zzz"},
	} {
		if err := s.Reorder(ctx, ids); codeOf(err) != apperr.InvalidInput {
			t.Errorf("%s: err = %v; want INVALID_INPUT", name, err)
		}
	}
}

func TestCorruptFile(t *testing.T) {
	s, _, dir := newTestStore(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"not json":      "{oops",
		"newer version": `{"version": 99, "servers": []}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, serversFile), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Servers(context.Background()); codeOf(err) != apperr.StoreCorrupt {
			t.Errorf("%s: err = %v; want STORE_CORRUPT", name, err)
		}
	}
}

func TestCanceledContext(t *testing.T) {
	s, _, _ := newTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Save(ctx, vps()); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v; want context.Canceled", err)
	}
}

func TestSetDistro(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	saved, err := s.Save(ctx, vps())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetDistro(ctx, saved.ID, "ubuntu"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Server(ctx, saved.ID)
	if got.Distro != "ubuntu" {
		t.Fatalf("distro = %q", got.Distro)
	}
	// A server that is gone is not an error.
	if err := s.SetDistro(ctx, "gone", "debian"); err != nil {
		t.Errorf("unknown server: %v", err)
	}
}

// The edit dialog sends a whole server without the distribution; saving it
// must not lose what the connection found, and must not take a value from
// the caller either.
func TestSaveKeepsDistro(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	saved, _ := s.Save(ctx, vps())
	if err := s.SetDistro(ctx, saved.ID, "debian"); err != nil {
		t.Fatal(err)
	}
	edit := saved
	edit.Name = "renamed"
	edit.Distro = "windows"
	out, err := s.Save(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}
	if out.Distro != "debian" {
		t.Errorf("distro after an edit = %q; want debian", out.Distro)
	}
	if got, _ := s.Server(ctx, saved.ID); got.Name != "renamed" || got.Distro != "debian" {
		t.Errorf("stored = %+v", got)
	}
}

// A proxy command runs on this computer, so only one the user confirmed runs
// (ADR 0031). No save confirms one: what arrives with the server, or a
// caller's word that the user typed it, is never believed.
func TestProxyTrust(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	cmd := "websocat -b - ws://relay/tunnel"

	// An import saves the command as it is: not confirmed.
	srv := vps()
	srv.ProxyCommand = cmd
	imported, err := s.Save(ctx, srv)
	if err != nil || imported.ProxyTrust != "" {
		t.Fatalf("imported: trust %q, %v", imported.ProxyTrust, err)
	}

	// A trust that came with the server is ignored, typed or not.
	forged := vps()
	forged.ProxyCommand = cmd
	forged.ProxyTrust = ProxyHash(cmd)
	got, err := s.Save(ctx, forged)
	if err != nil || got.ProxyTrust != "" {
		t.Fatalf("a trust that came with the server was believed: %q, %v", got.ProxyTrust, err)
	}

	// Confirmed by the user.
	if err := s.ConfirmProxy(ctx, got.ID, ProxyHash(cmd)); err != nil {
		t.Fatal(err)
	}
	typed, err := s.Server(ctx, got.ID)
	if err != nil || typed.ProxyTrust != ProxyHash(cmd) {
		t.Fatalf("confirmed: trust %q, %v", typed.ProxyTrust, err)
	}

	// Saved again with the command untouched: the trust stays.
	again := typed
	again.Name = "renamed"
	kept, err := s.Save(ctx, again)
	if err != nil || kept.ProxyTrust != ProxyHash(cmd) {
		t.Fatalf("unchanged command lost its trust: %q, %v", kept.ProxyTrust, err)
	}

	// Changed, and not typed (a file rewrote it): no longer confirmed.
	changed := kept
	changed.ProxyCommand = cmd + " --evil"
	lost, err := s.Save(ctx, changed)
	if err != nil || lost.ProxyTrust != "" {
		t.Fatalf("a changed command kept the old trust: %q, %v", lost.ProxyTrust, err)
	}

	// Removing the command removes the trust.
	none := lost
	none.ProxyCommand = ""
	cleared, err := s.Save(ctx, none)
	if err != nil || cleared.ProxyTrust != "" {
		t.Fatalf("no command, trust %q, %v", cleared.ProxyTrust, err)
	}
}

func TestConfirmProxy(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	cmd := "cloudflared access ssh --hostname %h"
	srv := vps()
	srv.ProxyCommand = cmd
	saved, err := s.Save(ctx, srv)
	if err != nil {
		t.Fatal(err)
	}

	// A confirmation of another command does not count.
	if err := s.ConfirmProxy(ctx, saved.ID, ProxyHash("nc evil 22")); codeOf(err) != apperr.FSStale {
		t.Fatalf("another command: err = %v; want FS_STALE", err)
	}
	if got, _ := s.Server(ctx, saved.ID); got.ProxyTrust != "" {
		t.Fatalf("a wrong hash confirmed it: %q", got.ProxyTrust)
	}

	if err := s.ConfirmProxy(ctx, saved.ID, ProxyHash(cmd)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Server(ctx, saved.ID); got.ProxyTrust != ProxyHash(cmd) {
		t.Fatalf("trust = %q", got.ProxyTrust)
	}

	// A server without a command, or one that is gone, cannot be confirmed.
	plain, _ := s.Save(ctx, vps())
	if err := s.ConfirmProxy(ctx, plain.ID, ProxyHash("")); codeOf(err) != apperr.FSStale {
		t.Errorf("no command: err = %v", err)
	}
	if err := s.ConfirmProxy(ctx, "gone", ProxyHash(cmd)); codeOf(err) != apperr.NotFound {
		t.Errorf("unknown server: err = %v", err)
	}
}

func TestValidHostUser(t *testing.T) {
	for h, want := range map[string]bool{
		"web1.example.com": true, "10.0.0.5": true, "2001:db8::1": true,
		"web_01.internal": false, "box:2222": false, "fe80::1%en0": false, "[2001:db8::1]": false, "": false,
	} {
		if got := ValidHost(h); got != want {
			t.Errorf("ValidHost(%q) = %v, want %v", h, got, want)
		}
	}
	for u, want := range map[string]bool{
		"deploy": true, "a.b@corp": true, "_svc": true,
		"1admin": false, "John Doe": false, "": false,
	} {
		if got := ValidUser(u); got != want {
			t.Errorf("ValidUser(%q) = %v, want %v", u, got, want)
		}
	}
	srv := Server{Name: "x", Host: "web_01", Port: 22, User: "me", Auth: AuthAgent}
	if got := codeOf(Check(srv)); got != apperr.InvalidInput {
		t.Errorf("Check(bad host) code = %v, want INVALID_INPUT", got)
	}
	srv.Host = " web1 "
	if err := Check(srv); err != nil {
		t.Errorf("Check(padded host) = %v, want nil", err)
	}
}

// The text the user confirms must be the text that runs, so characters
// that reorder or hide text are refused.
func TestProxyCommandRefusesBidiAndZeroWidth(t *testing.T) {
	s, _, _ := newTestStore(t)
	var bad []rune
	for r := '\u200B'; r <= '\u200D'; r++ {
		bad = append(bad, r)
	}
	for r := '\u202A'; r <= '\u202E'; r++ {
		bad = append(bad, r)
	}
	for r := '\u2066'; r <= '\u2069'; r++ {
		bad = append(bad, r)
	}
	// Direction marks, the Arabic letter mark, the word joiner and
	// invisible operators, tag characters.
	bad = append(bad, '\uFEFF', '\u200E', '\u200F', '\u061C', '\u2060', '\u2064', '\U000E0001', '\U000E0041')
	for _, r := range bad {
		srv := vps()
		srv.ProxyCommand = "nc %h %p " + string(r) + "# x"
		if _, err := s.Save(context.Background(), srv); codeOf(err) != apperr.InvalidInput {
			t.Errorf("U+%04X: err = %v; want INVALID_INPUT", r, err)
		}
	}
	srv := vps()
	srv.ProxyCommand = "nc %h %p"
	if _, err := s.Save(context.Background(), srv); err != nil {
		t.Errorf("plain command: %v", err)
	}
}

// On Linux without a Secret Service nothing was ever saved, so deleting a
// server is not an error for want of a keychain to clean (#376 follow-up).
// A keychain that answers and fails to remove a secret still says so.
func TestDeleteWithoutAKeychainIsNoError(t *testing.T) {
	ctx := context.Background()
	s, kr, _ := newTestStore(t)
	a, err := s.Save(ctx, srvWithID("", "a"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Save(ctx, srvWithID("", "b"))
	if err != nil {
		t.Fatal(err)
	}
	kr.err = errors.New("The name org.freedesktop.secrets was not provided by any .service files")
	if err := s.Delete(ctx, a.ID); err != nil {
		t.Fatalf("delete without a keychain = %v", err)
	}
	kr.err = nil
	kr.delErr = errors.New("the keychain is locked")
	if err := s.Delete(ctx, b.ID); codeOf(err) != apperr.KeychainUnavailable {
		t.Fatalf("delete with a keychain that cannot remove = %v", err)
	}
	if got, _ := s.Servers(ctx); len(got) != 0 {
		t.Fatalf("servers left: %+v", got)
	}
}

// A server saved before connection types existed has no protocol field, and
// that is a full SSH login. Choosing SSH stores nothing either, so a re-save
// does not rewrite the file just to add the default. SFTP-only is the only
// value that is written.
func TestProtocolDefaultsToSSHAndSFTPOnlyIsStored(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newTestStore(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw := []byte("{\n  \"version\": 1,\n  \"servers\": [\n    {\"id\": \"0123456789abcdef\", \"name\": \"old\", \"host\": \"h.example\", \"port\": 22, \"user\": \"me\", \"auth\": \"agent\"}\n  ]\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "servers.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := s.Server(ctx, "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if old.SFTPOnly() || old.Protocol != "" {
		t.Fatalf("old server protocol = %q", old.Protocol)
	}

	sshSrv := vps()
	sshSrv.Protocol = ProtocolSSH
	saved, err := s.Save(ctx, sshSrv)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Protocol != "" || saved.SFTPOnly() {
		t.Fatalf("ssh protocol stored as %q", saved.Protocol)
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, "servers.json")) //nolint:gosec // path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(onDisk), `"protocol"`) && strings.Contains(string(onDisk), saved.ID) {
		// The old server has no protocol. The new one must not grow one either.
		t.Fatalf("default SSH was written into servers.json:\n%s", onDisk)
	}

	sftpSrv := vps()
	sftpSrv.Name = "hosting"
	sftpSrv.Protocol = "SFTP"
	saved, err = s.Save(ctx, sftpSrv)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.SFTPOnly() || saved.Protocol != ProtocolSFTP {
		t.Fatalf("sftp protocol = %q", saved.Protocol)
	}
	again, err := s.Server(ctx, saved.ID)
	if err != nil || !again.SFTPOnly() {
		t.Fatalf("reloaded = %+v, %v", again, err)
	}
}

func TestRDPStoresDomainAndDefaultsThePort(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newTestStore(t)
	srv := vps()
	srv.Protocol = ProtocolRDP
	srv.Port = 0
	srv.Domain = " CORP "
	srv.Auth = AuthKey
	srv.KeyPath = "/tmp/id"
	srv.JumpID = "0123456789abcdef"
	srv.ProxyCommand = "nc %h %p"
	saved, err := s.Save(ctx, srv)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.RDP() || saved.Port != 3389 || saved.Domain != "CORP" {
		t.Fatalf("saved = %+v", saved)
	}
	if saved.Auth != AuthPassword || saved.KeyPath != "" || saved.JumpID != "" || saved.ProxyCommand != "" {
		t.Fatalf("rdp kept ssh-only fields: %+v", saved)
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, "servers.json")) //nolint:gosec // path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(onDisk), "/tmp/id") || strings.Contains(string(onDisk), "nc %h") {
		t.Fatalf("servers.json kept an SSH-only field:\n%s", onDisk)
	}
	bad := vps()
	bad.Protocol = ProtocolRDP
	bad.Domain = `CORP\ada`
	if _, err := s.Save(ctx, bad); err == nil {
		t.Fatal("a domain with a backslash was accepted")
	}
}

// Notes are text: line breaks, tabs and Markdown are kept as typed.
func TestValidateKeepsNotes(t *testing.T) {
	srv := Server{Name: "web", Host: "example.com", Port: 22, User: "deploy", Auth: AuthAgent,
		Notes: "# web-1\r\n\n- shop.example.com\tbehind nginx\n`/srv/shop` · **prod**"}
	if err := validate(srv); err != nil {
		t.Errorf("notes refused: %v", err)
	}
}

// The MAC is learned when a server connects: an edit keeps it, and neither
// a new server nor an edit takes one from the caller.
func TestSetMACAndSaveKeepsIt(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	in := vps()
	in.MAC = "52:54:00:00:00:01"
	saved, err := s.Save(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if saved.MAC != "" {
		t.Errorf("a new server took the caller's MAC %q", saved.MAC)
	}
	if err := s.SetMAC(ctx, saved.ID, "52:54:00:12:34:56"); err != nil {
		t.Fatal(err)
	}
	edit, _ := s.Server(ctx, saved.ID)
	edit.Name = "renamed"
	edit.MAC = "52:54:00:99:99:99"
	if _, err := s.Save(ctx, edit); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Server(ctx, saved.ID)
	if got.MAC != "52:54:00:12:34:56" || got.Name != "renamed" {
		t.Errorf("after edit: %+v", got)
	}
	if err := s.SetMAC(ctx, "gone", "52:54:00:12:34:56"); err != nil {
		t.Errorf("unknown server: %v", err)
	}
}
