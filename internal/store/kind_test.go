package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// wslHost is a WSL server: a distribution of this computer, and nothing an
// SSH login would need.
func wslHost() Server {
	return Server{Name: "Ubuntu", Kind: KindWSL, WSLDistro: "Ubuntu-22.04"}
}

func TestWSLServerDropsSSHFields(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newTestStore(t)

	srv, err := s.Save(ctx, Server{
		Name: "Ubuntu", Kind: KindWSL, WSLDistro: "Ubuntu-22.04",
		// Nothing of this applies to a distribution on this computer; a
		// caller that sends it anyway must not have it stored.
		Host: "ignored.example.com", Port: 2222, User: "root", Auth: AuthKey, KeyPath: "~/.ssh/id_ed25519",
		JumpID: "jump", ProxyCommand: "nc %h %p", ControlPath: "/tmp/ctl", Protocol: ProtocolSFTP, Domain: "CORP",
	})
	if err != nil {
		t.Fatal(err)
	}
	if srv.Kind != KindWSL || srv.WSLDistro != "Ubuntu-22.04" {
		t.Errorf("saved = %+v; want kind wsl and the distribution kept", srv)
	}
	if srv.Host != "" || srv.Port != 0 || srv.User != "" || srv.Auth != "" {
		t.Errorf("saved = %+v; want no host, port, user or auth", srv)
	}
	if srv.KeyPath != "" || srv.JumpID != "" || srv.ProxyCommand != "" || srv.ControlPath != "" || srv.Protocol != "" || srv.Domain != "" {
		t.Errorf("saved = %+v; want no key, jump, proxy, control socket, protocol or domain", srv)
	}

	// What lands on disk: the kind and the distribution, and none of the
	// login the kind does not have.
	raw, err := os.ReadFile(filepath.Join(dir, serversFile)) //nolint:gosec // path is under t.TempDir()
	if err != nil {
		t.Fatal(err)
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("servers.json: %v\n%s", err, raw)
	}
	if len(f.Servers) != 1 {
		t.Fatalf("servers.json holds %d servers", len(f.Servers))
	}
	onDisk := f.Servers[0]
	if onDisk.Kind != KindWSL || onDisk.WSLDistro != "Ubuntu-22.04" {
		t.Errorf("on disk = %+v; want kind wsl and the distribution", onDisk)
	}
	if onDisk.Host != "" || onDisk.Port != 0 || onDisk.User != "" || onDisk.Auth != "" {
		t.Errorf("on disk = %+v; want no host, port, user or auth", onDisk)
	}
	if !strings.Contains(string(raw), `"kind": "wsl"`) && !strings.Contains(string(raw), `"kind":"wsl"`) {
		t.Errorf("servers.json does not say the kind:\n%s", raw)
	}
}

func TestSSHKindIsStoredEmpty(t *testing.T) {
	s, _, _ := newTestStore(t)
	srv := vps()
	srv.Kind = KindSSH
	saved, err := s.Save(context.Background(), srv)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Kind != "" {
		t.Errorf("Kind = %q, want empty for an SSH host", saved.Kind)
	}
	if saved.WSL() {
		t.Error("an SSH host reports itself as WSL")
	}
}

// A server saved before the kind existed is an SSH host: the field is
// missing, and nothing about the record changes.
func TestServerWithoutKindIsAnSSHHost(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "davish")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"version":1,"servers":[{"id":"a1","name":"web","host":"web.example.com","port":22,"user":"deploy","auth":"agent"}]}`
	if err := os.WriteFile(filepath.Join(dir, serversFile), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(dir, NewSecrets(newFakeKeyring()))
	got, err := s.Servers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != "" || got[0].WSL() {
		t.Fatalf("Servers() = %+v; want one SSH host", got)
	}
	if got[0].Host != "web.example.com" || got[0].Port != 22 {
		t.Errorf("Servers() = %+v; want the record as it was saved", got)
	}
}

func TestWSLValidation(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	for name, srv := range map[string]Server{
		"no distribution":                   {Name: "u", Kind: KindWSL},
		"distribution with a NUL":           {Name: "u", Kind: KindWSL, WSLDistro: "Ubuntu\x00Debian"},
		"distribution with a quote":         {Name: "u", Kind: KindWSL, WSLDistro: `Ubuntu"; rm -rf ~`},
		"distribution starting with a dash": {Name: "u", Kind: KindWSL, WSLDistro: "-d"},
		"no name":                           {Kind: KindWSL, WSLDistro: "Ubuntu"},
	} {
		if _, err := s.Save(ctx, srv); codeOf(err) != apperr.InvalidInput {
			t.Errorf("%s: err = %v; want INVALID_INPUT", name, err)
		}
	}
	// A WSL server keeps the labels every other server has: an unknown
	// colour is refused the same way.
	bad := wslHost()
	bad.Color = "orange"
	if _, err := s.Save(ctx, bad); codeOf(err) != apperr.InvalidInput {
		t.Errorf("colour: err = %v; want INVALID_INPUT", err)
	}
	ok := wslHost()
	ok.Color = "#16a067"
	ok.Tag = "local"
	ok.Group = "This PC"
	if _, err := s.Save(ctx, ok); err != nil {
		t.Errorf("a WSL host with a colour, tag and group: %v", err)
	}
}

func TestValidWSLDistro(t *testing.T) {
	for name, want := range map[string]bool{
		"Ubuntu": true, "Ubuntu-22.04": true, "Ubuntu 20.04": true, "Debian": true,
		"kali-linux": true, "docker-desktop-data": true, "AlmaLinux-9": true,
		"openSUSE-Tumbleweed": true, "user@host_distro": true,
		"": false, "-d": false, "a b; rm -rf /": false, "Ubuntu\nDebian": false,
		"$(reboot)": false, `"quoted"`: false, strings.Repeat("a", 65): false,
	} {
		if got := ValidWSLDistro(name); got != want {
			t.Errorf("ValidWSLDistro(%q) = %v, want %v", name, got, want)
		}
	}
}

// Editing a WSL host keeps it a WSL host: a save from the form does not
// quietly turn it back into something that logs in.
func TestWSLSaveKeepsKindAndDistro(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	added, err := s.Save(ctx, wslHost())
	if err != nil {
		t.Fatal(err)
	}
	added.Name = "Ubuntu dev"
	added.Notes = "systemd is on here"
	saved, err := s.Save(ctx, added)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.WSL() || saved.WSLDistro != "Ubuntu-22.04" || saved.Notes != "systemd is on here" {
		t.Errorf("saved = %+v; want the kind, distribution and notes kept", saved)
	}
	// An SSH host that a caller sends with a distribution keeps neither:
	// the field belongs to the WSL kind alone.
	srv := vps()
	srv.WSLDistro = "Ubuntu"
	plain, err := s.Save(ctx, srv)
	if err != nil {
		t.Fatal(err)
	}
	if plain.WSLDistro != "" {
		t.Errorf("WSLDistro = %q, want empty for an SSH host", plain.WSLDistro)
	}
}

// A build without the kind field wrote a WSL record back without it, leaving a
// server with a distribution and no host, login or auth. Read as an SSH host it
// fails at connect with "unknown auth method", so the store recovers it.
func TestWSLRecordWithoutKindComesBackAsWSL(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newTestStore(t)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":1,"servers":[{"id":"w1","name":"WSL Ubuntu","host":"","port":0,"user":"","auth":"","distro":"ubuntu","wslDistro":"Ubuntu","version":2}]}`
	if err := os.WriteFile(filepath.Join(dir, serversFile), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := s.Server(ctx, "w1")
	if err != nil {
		t.Fatalf("Server: %v", err)
	}
	if !got.WSL() || got.WSLDistro != "Ubuntu" {
		t.Fatalf("kind = %q, distro = %q; want a WSL record", got.Kind, got.WSLDistro)
	}
	if got.Host != "" || got.Auth != "" {
		t.Fatalf("host = %q, auth = %q; want them dropped", got.Host, got.Auth)
	}
}
