package security

import (
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
)

func TestParseRule(t *testing.T) {
	tests := []struct {
		line string
		args string // the words the delete names, "" when refused
	}{
		{"ufw allow 22/tcp", "allow 22/tcp"},
		{"ufw deny from 203.0.113.7", "deny from 203.0.113.7"},
		{"ufw limit 2222", "limit 2222"},
		{"ufw allow from 10.0.0.0/8 to any port 5432 proto tcp", "allow from 10.0.0.0/8 to any port 5432 proto tcp"},
		{"ufw allow 80,443/tcp comment 'web server'", "allow 80,443/tcp"},
		{"ufw allow 'Nginx Full'", "allow Nginx Full"},
		{"ufw allow in on lo", "allow in on lo"},
		{"ufw allow 6000:6010/udp", "allow 6000:6010/udp"},
		{"ufw allow log 22/tcp", "allow log 22/tcp"},
		// Refused: routes, other commands, anything a shell could read.
		{"ufw route allow in on eth0 out on eth1", ""},
		{"ufw reset", ""},
		{"ufw delete allow 22", ""},
		{"sudo ufw allow 22", ""},
		{"ufw allow 22; rm -rf /", ""},
		{"ufw allow $(id)", ""},
		{"ufw allow 22 comment 'x'; id'", ""},
		{"ufw allow 'unclosed", ""},
		{"ufw allow", ""},
		{"ufw allow from", ""},
		{"ufw allow 22\nufw reset", ""},
	}
	for _, tt := range tests {
		r, err := parseRule(tt.line)
		if tt.args == "" {
			if err == nil {
				t.Errorf("parseRule(%q) = %v; want refused", tt.line, r.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseRule(%q): %v", tt.line, err)
			continue
		}
		if got := strings.Join(r.args, " "); got != tt.args {
			t.Errorf("parseRule(%q) args = %q; want %q", tt.line, got, tt.args)
		}
	}
}

func TestPlanDeleteRule(t *testing.T) {
	p, err := PlanDeleteRule("ufw allow 22/tcp", true)
	if err != nil {
		t.Fatal(err)
	}
	want := `ufw show added | grep -qxF -e 'ufw allow 22/tcp' || exit 3; ufw delete allow 22/tcp || exit; ` +
		`! ufw show added | grep -qxF -e 'ufw allow 22/tcp' || { echo 'ufw still lists the rule' >&2; exit 1; }`
	if p.Command != want {
		t.Errorf("as root:\n got %s\nwant %s", p.Command, want)
	}
	s, _ := PlanDeleteRule("ufw allow 22/tcp", false)
	if !strings.HasPrefix(s.Command, "sudo -n sh -c ") || !strings.HasPrefix(s.Terminal, "sudo sh -c ") {
		t.Errorf("with sudo: %+v", s)
	}
	// A profile name with a space stays one word.
	p, _ = PlanDeleteRule("ufw allow 'Nginx Full'", true)
	if !strings.Contains(p.Command, "ufw delete allow 'Nginx Full' ||") {
		t.Errorf("profile: %s", p.Command)
	}
	if _, err := PlanDeleteRule("ufw reset", true); err == nil {
		t.Error("ufw reset was planned")
	}
}

func TestCheckRuleDelete(t *testing.T) {
	link := sshLink{client: "198.51.100.9", server: "192.0.2.10", port: 22}
	tests := []struct {
		name  string
		line  string
		added []string
		link  sshLink
		lock  bool
	}{
		{"the only SSH rule", "ufw allow 22/tcp", []string{"ufw allow 22/tcp", "ufw allow 80/tcp"}, link, true},
		{"another rule keeps SSH", "ufw allow 22/tcp", []string{"ufw allow 22/tcp", "ufw allow OpenSSH"}, link, false},
		{"limit is a grant too", "ufw limit 22/tcp", []string{"ufw limit 22/tcp"}, link, true},
		{"a web rule", "ufw allow 80/tcp", []string{"ufw allow 22/tcp", "ufw allow 80/tcp"}, link, false},
		{"a deny never locks out", "ufw deny from 203.0.113.7", []string{"ufw deny from 203.0.113.7"}, link, false},
		{"SSH on another port", "ufw allow 22/tcp", []string{"ufw allow 22/tcp", "ufw allow 2222/tcp"}, sshLink{port: 2222}, false},
		{"the rule for that port", "ufw allow 2222/tcp", []string{"ufw allow 22/tcp", "ufw allow 2222/tcp"}, sshLink{port: 2222}, true},
		{"a range holds it", "ufw allow 20:30/tcp", []string{"ufw allow 20:30/tcp"}, link, true},
		{"a list holds it", "ufw allow 22,80/tcp", []string{"ufw allow 22,80/tcp"}, link, true},
		{"udp is not SSH", "ufw allow 22/udp", []string{"ufw allow 22/udp"}, link, false},
		{"every port from the client", "ufw allow from 198.51.100.0/24", []string{"ufw allow from 198.51.100.0/24"}, link, true},
		{"every port from elsewhere", "ufw allow from 203.0.113.0/24", []string{"ufw allow from 203.0.113.0/24"}, link, false},
		{"from the client to the port", "ufw allow from 198.51.100.9 to any port 22 proto tcp",
			[]string{"ufw allow from 198.51.100.9 to any port 22 proto tcp"}, link, true},
		{"an unknown profile may be SSH", "ufw allow 'Custom SSH'", []string{"ufw allow 'Custom SSH'"}, link, true},
		{"a maybe does not keep SSH", "ufw allow 22/tcp", []string{"ufw allow 22/tcp", "ufw allow 'Custom SSH'"}, link, true},
		{"loopback only", "ufw allow in on lo", []string{"ufw allow in on lo"}, link, false},
		{"unknown connection, any allow may be it", "ufw allow 80/tcp", []string{"ufw allow 80/tcp"}, sshLink{}, true},
		{"unknown connection, a sure grant elsewhere", "ufw allow 80/tcp", []string{"ufw allow 80/tcp", "ufw allow from any"}, sshLink{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkRuleDelete(tt.line, tt.added, tt.link)
			var ae *apperr.Error
			locked := errors.As(err, &ae) && ae.Code == apperr.SecWouldLockOut
			if locked != tt.lock || (err != nil && !locked) {
				t.Errorf("checkRuleDelete = %v; want lock-out %v", err, tt.lock)
			}
		})
	}
}

func TestParseUFWAdded(t *testing.T) {
	f := parseUFW([]string{
		"INSTALLED", "Status: active", "", "To Action From", "22/tcp ALLOW Anywhere",
		"ADDED", "Added user rules (see 'ufw status' for running firewall):", "ufw allow 22/tcp", "ufw deny from 203.0.113.7",
	})
	if strings.Join(f.Added, "|") != "ufw allow 22/tcp|ufw deny from 203.0.113.7" {
		t.Errorf("added = %q", f.Added)
	}
	if len(f.Lines) != 3 || !f.Active {
		t.Errorf("status = %+v", f)
	}
}
