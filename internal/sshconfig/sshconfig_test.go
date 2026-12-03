package sshconfig

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"davish/internal/store"
)

func writeConfig(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for name, body := range files {
		p := filepath.Join(home, ".ssh", name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestLoad(t *testing.T) {
	home := writeConfig(t, map[string]string{
		"config": `# comment
Include conf.d/*
Host web web-alias
  HostName 10.0.0.5
  User deploy
  IdentityFile ~/.ssh/web_ed25519
Host db
  HostName=db.internal
  Port 2222
  ProxyJump bastion
Host sandbox
  HostName 127.0.0.1
  User admin
  ProxyCommand websocat -b - ws://sandbox.stable.example.net:8080/arca/tunnel
Host plain-relay
  HostName=relay.example.net
  ProxyCommand nc %h %p
  ProxyCommand none
Host *.example.com !skip.example.com
  User nobody
Host *
  User fallback
  Port 22
`,
		"conf.d/bastion": "Host bastion\n  HostName bastion.dangth.dev\n  IdentityFile %d/.ssh/b\n",
	})
	hosts, err := Load(home, "me")
	if err != nil {
		t.Fatal(err)
	}
	want := []Host{
		{Alias: "bastion", HostName: "bastion.dangth.dev", User: "fallback", Port: 22, IdentityFile: home + "/.ssh/b"},
		{Alias: "web", HostName: "10.0.0.5", User: "deploy", Port: 22, IdentityFile: "~/.ssh/web_ed25519"},
		{Alias: "web-alias", HostName: "10.0.0.5", User: "deploy", Port: 22, IdentityFile: "~/.ssh/web_ed25519"},
		{Alias: "db", HostName: "db.internal", User: "fallback", Port: 2222, ProxyJump: "bastion"},
		{Alias: "sandbox", HostName: "127.0.0.1", User: "admin", Port: 22,
			ProxyCommand: "websocat -b - ws://sandbox.stable.example.net:8080/arca/tunnel"},
		{Alias: "plain-relay", HostName: "relay.example.net", User: "fallback", Port: 22, ProxyCommand: "nc %h %p"},
	}
	if len(hosts) != len(want) {
		t.Fatalf("got %d hosts: %+v", len(hosts), hosts)
	}
	for i := range want {
		if hosts[i] != want[i] {
			t.Errorf("host %d = %+v, want %+v", i, hosts[i], want[i])
		}
	}
}

// proxyCommands loads config and returns each alias's ProxyCommand.
func proxyCommands(t *testing.T, config string) map[string]string {
	t.Helper()
	hosts, err := Load(writeConfig(t, map[string]string{"config": config}), "me")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, h := range hosts {
		got[h.Alias] = h.ProxyCommand
	}
	return got
}

func TestLoadMatchHost(t *testing.T) {
	const coder = `/usr/local/bin/coder --global-config ~/.config/coderv2 ssh --stdio --hostname-suffix coder %h`
	tests := []struct {
		name   string
		config string
		want   map[string]string
	}{{
		name: "the Coder block from #373; exec is never run",
		config: `Host ws ws2
  HostName ws.coder
Host other
Match host *.coder !exec "/usr/local/bin/coder connect exists %h"
    ProxyCommand ` + coder + `
`,
		want: map[string]string{"ws": coder, "ws2": coder, "other": ""},
	}, {
		name: "matched against HostName, not the alias",
		config: `Host box.coder
  HostName 10.0.0.7
Host lab
  HostName lab.coder
Match host *.coder
  ProxyCommand nc %h %p
`,
		want: map[string]string{"box.coder": "", "lab": "nc %h %p"},
	}, {
		name: "comma-separated patterns with a negated one",
		config: `Host a b c
Host a
  HostName a.dev
Host b
  HostName skip.dev
Host c
  HostName c.test
Match host *.dev,!skip.dev
  ProxyCommand relay %h
`,
		want: map[string]string{"a": "relay %h", "b": "", "c": ""},
	}, {
		name: "a Match without a host criterion never applies",
		config: `Host a
Match all
  ProxyCommand x1
Match user me
  ProxyCommand x2
Match exec "true"
  ProxyCommand x3
Match localuser me
  ProxyCommand x4
`,
		want: map[string]string{"a": ""},
	}, {
		name: "negated host, canonical and final never apply",
		config: `Host a
Match !host zzz
  ProxyCommand x1
Match canonical host a
  ProxyCommand x2
Match final host a
  ProxyCommand x3
`,
		want: map[string]string{"a": ""},
	}, {
		name: "the first of several matching blocks wins",
		config: `Host a
Match host a
  ProxyCommand first
Match host *
  ProxyCommand second
`,
		want: map[string]string{"a": "first"},
	}, {
		name: "first value in file order, together with Host blocks",
		config: `Host early
  ProxyCommand from-host
Match host early,late
  ProxyCommand from-match
Host late
  ProxyCommand from-later-host
`,
		want: map[string]string{"early": "from-host", "late": "from-match"},
	}, {
		name: "ProxyCommand none in a Match block means none",
		config: `Host a
Match host a
  ProxyCommand none
Host *
  ProxyCommand nc %h %p
`,
		want: map[string]string{"a": ""},
	}, {
		name: "every host criterion on the line must match, as in ssh",
		config: `Host a b
Match host b host a,b
  ProxyCommand both
`,
		want: map[string]string{"a": "", "b": "both"},
	}, {
		name: "criteria are case-insensitive",
		config: `Host a
MATCH Host a
  ProxyCommand up
`,
		want: map[string]string{"a": "up"},
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := proxyCommands(t, tc.config)
			if len(got) != len(tc.want) {
				t.Fatalf("got hosts %v, want %v", got, tc.want)
			}
			for alias, want := range tc.want {
				if got[alias] != want {
					t.Errorf("%s: ProxyCommand = %q, want %q", alias, got[alias], want)
				}
			}
		})
	}
}

func TestLoadMatchKeepsOnlyProxyCommand(t *testing.T) {
	home := writeConfig(t, map[string]string{"config": `Host a
Match host a
  HostName elsewhere
  User someone
  Port 2200
  IdentityFile ~/.ssh/other
  ProxyJump bastion
  ProxyCommand nc %h %p
`})
	hosts, err := Load(home, "me")
	if err != nil {
		t.Fatal(err)
	}
	want := Host{Alias: "a", HostName: "a", User: "me", Port: 22, ProxyCommand: "nc %h %p"}
	if len(hosts) != 1 || hosts[0] != want {
		t.Fatalf("got %+v, want %+v", hosts, want)
	}
}

func TestLoadMissing(t *testing.T) {
	hosts, err := Load(t.TempDir(), "me")
	if err != nil || hosts != nil {
		t.Fatalf("got %v, %v", hosts, err)
	}
}

func TestParseJump(t *testing.T) {
	hops, err := ParseJump("a, root@b:2200,ssh://c")
	if err != nil {
		t.Fatal(err)
	}
	want := []Hop{
		{Alias: "a", Host: "a"},
		{Alias: "root@b:2200", User: "root", Host: "b", Port: 2200},
		{Alias: "c", Host: "c"},
	}
	for i := range want {
		if hops[i] != want[i] {
			t.Errorf("hop %d = %+v, want %+v", i, hops[i], want[i])
		}
	}
	if _, err := ParseJump("a,,b"); err == nil {
		t.Error("empty hop accepted")
	}
}

type memSaver struct{ list []store.Server }

func (m *memSaver) Servers(context.Context) ([]store.Server, error) { return m.list, nil }

func (m *memSaver) Save(_ context.Context, s store.Server) (store.Server, error) {
	s.ID = s.Name + "-id"
	m.list = append(m.list, s)
	return s, nil
}

func TestImport(t *testing.T) {
	hosts := []Host{
		{Alias: "bastion", HostName: "b.dangth.dev", User: "me", Port: 22},
		{Alias: "db", HostName: "db.internal", User: "me", Port: 22, ProxyJump: "bastion,ops@mid:2200", IdentityFile: "~/.ssh/k"},
		{Alias: "old", HostName: "old.dangth.dev", User: "me", Port: 22},
	}
	s := &memSaver{list: []store.Server{{ID: "x", Name: "Old", Host: "old.dangth.dev", User: "me", Port: 22}}}
	added, err := Import(context.Background(), s, hosts, []string{"db", "old"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 3 {
		t.Fatalf("added %+v", added)
	}
	b, mid, db := added[0], added[1], added[2]
	if b.Name != "bastion" || b.JumpID != "" {
		t.Errorf("bastion = %+v", b)
	}
	if mid.Host != "mid" || mid.User != "ops" || mid.Port != 2200 || mid.JumpID != b.ID {
		t.Errorf("mid = %+v", mid)
	}
	if db.JumpID != mid.ID || db.Auth != store.AuthKey || db.KeyPath != "~/.ssh/k" {
		t.Errorf("db = %+v", db)
	}
	c := Candidates(hosts, s.list)
	for _, x := range c {
		if !x.Exists {
			t.Errorf("%s not marked existing", x.Alias)
		}
	}
}

func TestImportLoop(t *testing.T) {
	hosts := []Host{
		{Alias: "a", HostName: "a", User: "me", Port: 22, ProxyJump: "b"},
		{Alias: "b", HostName: "b", User: "me", Port: 22, ProxyJump: "a"},
	}
	if _, err := Import(context.Background(), &memSaver{}, hosts, []string{"a"}, "me"); err == nil {
		t.Fatal("loop accepted")
	}
}

func TestImportProxyCommand(t *testing.T) {
	hosts := []Host{
		{Alias: "sandbox", HostName: "127.0.0.1", User: "me", Port: 22,
			ProxyCommand: "websocat -b - ws://relay.example.net/tunnel"},
		{Alias: "via-bastion", HostName: "10.0.0.9", User: "me", Port: 22,
			ProxyJump: "bastion", ProxyCommand: "nc %h %p"},
		{Alias: "bastion", HostName: "b.dangth.dev", User: "me", Port: 22},
	}
	added, err := Import(context.Background(), &memSaver{}, hosts, []string{"sandbox", "via-bastion"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 3 {
		t.Fatalf("added %+v", added)
	}
	if added[0].ProxyCommand != hosts[0].ProxyCommand {
		t.Errorf("saved proxy command = %q", added[0].ProxyCommand)
	}
	// As in ssh, ProxyJump wins: a server saved with both would be refused.
	if added[2].ProxyCommand != "" || added[2].JumpID != added[1].ID {
		t.Errorf("jumped server = %+v", added[2])
	}
}

func TestImportAppFields(t *testing.T) {
	hosts := []Host{
		{Alias: "a1", Name: "Web one", Group: "Prod / EU", HostName: "web1", Port: 22, AskPassword: true},
		{Alias: "a2", Name: "Keyed", HostName: "web2", User: "ops", Port: 22, IdentityFile: "~/.ssh/k", AskPassword: true},
	}
	added, err := Import(context.Background(), &memSaver{}, hosts, []string{"a1", "a2"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 2 {
		t.Fatalf("added %d, want 2", len(added))
	}
	if a := added[0]; a.Name != "Web one" || a.Group != "Prod / EU" || a.User != "me" || a.Auth != store.AuthPassword {
		t.Errorf("first = %+v", a)
	}
	if a := added[1]; a.Auth != store.AuthKey || a.KeyPath != "~/.ssh/k" {
		t.Errorf("a key must win over AskPassword: %+v", a)
	}
}
