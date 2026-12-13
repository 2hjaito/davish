package sshconfig

import (
	"strings"
	"testing"
)

func TestParseKnownHosts(t *testing.T) {
	in := strings.Join([]string{
		"# a comment",
		"web.example.com,203.0.113.7 ssh-ed25519 AAAAC3Nza",
		"[db.example.com]:2222 ssh-ed25519 AAAAC3Nza",
		"|1|aGFzaA==|c2FsdA== ssh-ed25519 AAAAC3Nza",
		"@cert-authority *.example.com ssh-rsa AAAAB3",
		"@revoked old.example.com ssh-rsa AAAAB3",
		"*.internal ssh-ed25519 AAAAC3Nza",
		"!bad.example.com ssh-ed25519 AAAAC3Nza",
		"203.0.113.9 ecdsa-sha2-nistp256 AAAAE2",
		"web.example.com ssh-rsa AAAAB3",
		"[broken]:x ssh-ed25519 AAAAC3Nza",
		"",
	}, "\n")
	got := parseKnownHosts(strings.NewReader(in), "deploy")
	want := []Host{
		{Alias: "web.example.com", HostName: "web.example.com", User: "deploy", Port: 22, FromKnownHosts: true},
		{Alias: "db.example.com:2222", HostName: "db.example.com", User: "deploy", Port: 2222, FromKnownHosts: true},
		{Alias: "203.0.113.9", HostName: "203.0.113.9", User: "deploy", Port: 22, FromKnownHosts: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A host the config already names is listed once, from the config.
func TestWithKnownHosts(t *testing.T) {
	config := []Host{{Alias: "web", HostName: "web.example.com", User: "deploy", Port: 22}}
	known := []Host{
		{Alias: "web.example.com", HostName: "web.example.com", Port: 22, FromKnownHosts: true},
		{Alias: "web", HostName: "other.example.com", Port: 22, FromKnownHosts: true},
		{Alias: "new.example.com", HostName: "new.example.com", Port: 22, FromKnownHosts: true},
	}
	got := withKnownHosts(config, known)
	if len(got) != 2 || got[0].Alias != "web" || got[1].Alias != "new.example.com" || !got[1].FromKnownHosts {
		t.Fatalf("got %+v", got)
	}
}
