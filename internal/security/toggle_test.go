package security

import "testing"

func TestIncomingPolicy(t *testing.T) {
	for in, want := range map[string]string{"DROP\n": "deny", "REJECT": "reject", "ACCEPT": "allow", "": "", "weird": ""} {
		if got := incomingPolicy(in); got != want {
			t.Errorf("incomingPolicy(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestSSHAllowedBy(t *testing.T) {
	link := sshLink{client: "198.51.100.9", server: "192.0.2.10", port: 22}
	tests := []struct {
		name  string
		added []string
		want  bool
	}{
		{"no rules", nil, false},
		{"the port", []string{"ufw allow 22/tcp"}, true},
		{"the profile", []string{"ufw allow OpenSSH"}, true},
		{"limit counts", []string{"ufw limit 22/tcp"}, true},
		{"another port", []string{"ufw allow 80/tcp"}, false},
		{"only a maybe", []string{"ufw allow 'Custom SSH'"}, false},
		{"from elsewhere", []string{"ufw allow from 203.0.113.0/24 to any port 22 proto tcp"}, false},
		{"from the client", []string{"ufw allow from 198.51.100.0/24"}, true},
	}
	for _, tt := range tests {
		if got := sshAllowedBy(tt.added, link); got != tt.want {
			t.Errorf("%s: sshAllowedBy = %v; want %v", tt.name, got, tt.want)
		}
	}
	if sshAllowedBy([]string{"ufw allow 80/tcp"}, sshLink{}) {
		t.Error("an unknown connection was taken as allowed")
	}
}

func TestPlanDisableUFW(t *testing.T) {
	if p := PlanDisableUFW(true); p.Command != "ufw disable" || p.Terminal != "sudo ufw disable" {
		t.Errorf("as root: %+v", p)
	}
	if p := PlanDisableUFW(false); p.Command != "sudo -n ufw disable" {
		t.Errorf("with sudo: %+v", p)
	}
}
