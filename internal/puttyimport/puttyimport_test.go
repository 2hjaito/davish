package puttyimport

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"davish/internal/store"
)

func settings(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestParse(t *testing.T) {
	key := filepath.Join(t.TempDir(), "web.ppk")
	if err := os.WriteFile(key, []byte("PuTTY-User-Key-File-3: ssh-ed25519\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		in   map[string]string
		want Session
		skip string
	}{
		{
			name: "plain",
			in:   map[string]string{"Protocol": "ssh", "HostName": "web.dangth.dev", "UserName": "deploy", "PortNumber": "2222", "PublicKeyFile": key},
			want: Session{Name: "plain", Address: "web.dangth.dev", User: "deploy", Port: 2222, KeyFile: key},
		},
		{
			name: "user in host",
			in:   map[string]string{"HostName": "root@10.0.0.5", "PortNumber": "22"},
			want: Session{Name: "user in host", Address: "10.0.0.5", User: "root", Port: 22},
		},
		{
			name: "user field wins over user in host",
			in:   map[string]string{"HostName": "root@10.0.0.5", "UserName": "admin"},
			want: Session{Name: "user field wins over user in host", Address: "10.0.0.5", User: "admin", Port: 22},
		},
		{
			name: "bad port falls back to 22",
			in:   map[string]string{"HostName": "a.davitek.com", "PortNumber": "70000"},
			want: Session{Name: "bad port falls back to 22", Address: "a.davitek.com", Port: 22},
		},
		{
			name: "proxy, tunnel and a missing key are noted",
			in: map[string]string{"HostName": "b.davitek.com", "ProxyMethod": "5", "ProxyHost": "jump",
				"PortForwardings": "L8080=localhost:80", "PublicKeyFile": `C:\keys\gone.ppk`},
			want: Session{Name: "proxy, tunnel and a missing key are noted", Address: "b.davitek.com", Port: 22,
				KeyFile: `C:\keys\gone.ppk`, Notes: []string{NoteKeyMissing, NoteProxy, NoteTunnel}},
		},
		{name: "telnet", in: map[string]string{"Protocol": "telnet", "HostName": "switch"}, skip: SkipProtocol},
		{name: "serial", in: map[string]string{"Protocol": "serial"}, skip: SkipProtocol},
		{name: "no host", in: map[string]string{"Protocol": "ssh", "HostName": "  "}, skip: SkipNoHost},
	}
	for _, tc := range tests {
		got, skip := parse(tc.name, settings(tc.in))
		if tc.skip != "" {
			if skip == nil || skip.Reason != tc.skip || skip.Name != tc.name {
				t.Errorf("%s: skip = %+v, want %s", tc.name, skip, tc.skip)
			}
			continue
		}
		if skip != nil {
			t.Errorf("%s: skipped: %+v", tc.name, skip)
			continue
		}
		if got.Name != tc.want.Name || got.Address != tc.want.Address || got.User != tc.want.User ||
			got.Port != tc.want.Port || got.KeyFile != tc.want.KeyFile || !slices.Equal(got.Notes, tc.want.Notes) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestDefaultSettingsIsNotAServer(t *testing.T) {
	var out Sessions
	out.add("Default Settings", settings(map[string]string{"HostName": "x"}))
	if len(out.Sessions)+len(out.Skipped) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestDecodeName(t *testing.T) {
	for in, want := range map[string]string{
		"web":          "web",
		"prod%20web":   "prod web",
		"a%2Fb%25c":    "a/b%c",
		"Vi%E1%BB%87t": "Việt",
		"trailing%2":   "trailing%2",
		"not%zzhex":    "not%zzhex",
	} {
		if got := decodeName(in); got != want {
			t.Errorf("decodeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestListMarksSavedServers(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{Name: "web", Address: "web.dangth.dev", User: "deploy", Port: 22},
		{Name: "db", Address: "db.dangth.dev", User: "deploy", Port: 22},
	}}
	saved := []store.Server{{ID: "1", Name: "web", Host: "web.dangth.dev", User: "deploy", Port: 22}}
	l := List(found, saved)
	if len(l.Sessions) != 2 || !l.Sessions[0].Exists || l.Sessions[1].Exists {
		t.Errorf("listing = %+v", l)
	}
	if l.Skipped == nil {
		t.Error("skipped must be a list, not null, for the frontend")
	}
}

// A key path on another machine is not looked at while listing: on Windows
// that look alone sends the login hash there. It reads as missing, though
// the file named is there: "//" on Unix still opens the local file, and so
// does an NT path on Windows.
func TestNetworkKeyIsNotLookedAt(t *testing.T) {
	key := filepath.Join(t.TempDir(), "web.ppk")
	if err := os.WriteFile(key, []byte("PuTTY-User-Key-File-3: ssh-ed25519\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	remote := "/" + key
	if runtime.GOOS == "windows" {
		remote = `\??\` + key
	}
	for _, path := range []string{remote, `\\host\share\web.ppk`} {
		got, skip := parse("s", settings(map[string]string{"HostName": "web.example.com", "PublicKeyFile": path}))
		if skip != nil || got.KeyFile != path || !slices.Equal(got.Notes, []string{NoteKeyMissing}) {
			t.Errorf("%q: got %+v, %+v; want the key noted as missing", path, got, skip)
		}
	}
}
