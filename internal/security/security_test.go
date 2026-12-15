package security

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const sample = `1000
--now--
2026-10-28T12:30:00+0000
--journal--
2026-10-28T10:00:00+0000 vps sshd[1]: Invalid user admin from 203.0.113.9 port 4000
2026-10-28T10:00:01+0000 vps sshd[1]: Failed password for invalid user admin from 203.0.113.9 port 4000 ssh2
2026-10-28T10:00:02+0000 vps sshd[2]: Failed password for root from 203.0.113.9 port 4001 ssh2
2026-10-28T10:00:03+0000 vps sshd[3]: Failed password for root from 198.51.100.7 port 5000 ssh2
2026-10-28T10:00:04+0000 vps sshd[4]: Invalid user oracle from 198.51.100.8 port 5001
2026-10-28T10:00:05+0000 vps sshd[5]: Failed password for root from 203.0.113.9 port 4002 ssh2
2026-10-28T11:00:00+0000 vps sshd[6]: Accepted publickey for dangth from 192.0.2.1 port 6000 ssh2: ED25519 SHA256:x
2026-10-28T12:00:00+0000 vps sshd[7]: Accepted password for dangth from 192.0.2.2 port 6001 ssh2
--authlog--
--last--
dangth   pts/0        192.0.2.1        Wed Oct 28 11:00   still logged in
--who--
dangth   pts/0        2026-10-28 11:00 (192.0.2.1)
root     tty1         2026-10-27 08:00
--lastb--
lastb: cannot open /var/log/btmp: Permission denied
--sudo--
--ufw--
INSTALLED
ERROR: You need to be root to run this script
--f2b--
INSTALLED
--jail-- sshd
Status for the jail: sshd
|- Filter
|  |- Currently failed:	1
` + "`- Actions\n   |- Currently banned:\t1\n   `- Banned IP list:\t203.0.113.9\n" + `--sshd--
PasswordAuthentication yes
`

func TestParse(t *testing.T) {
	r := parse([]byte(sample))
	if r.Root || r.Sudo || r.Source != "journal" {
		t.Errorf("root/source = %v %q", r.Root, r.Source)
	}
	if len(r.Accepted) != 2 || r.Accepted[0].Method != "password" || r.Accepted[0].IP != "192.0.2.2" {
		t.Errorf("accepted = %+v", r.Accepted)
	}
	if r.FailedTotal != 5 || len(r.Failed) != 3 {
		t.Fatalf("failed = %d %+v", r.FailedTotal, r.Failed)
	}
	top := r.Failed[0]
	if top.IP != "203.0.113.9" || top.Count != 3 || strings.Join(top.Users, ",") != "root,admin" {
		t.Errorf("top = %+v", top)
	}
	if top.Last != "2026-10-28T10:00:05+0000" {
		t.Errorf("last = %q", top.Last)
	}
	if !r.LastbDenied || len(r.Last) != 1 {
		t.Errorf("last/lastb = %v %v", r.Last, r.LastbDenied)
	}
	if !r.UFW.Installed || !r.UFW.NeedsRoot {
		t.Errorf("ufw = %+v", r.UFW)
	}
	if !r.Fail2ban.Active || len(r.Fail2ban.Banned) != 1 || r.Fail2ban.Banned[0] != "203.0.113.9" {
		t.Errorf("fail2ban = %+v", r.Fail2ban)
	}
	if r.PasswordAuth != "yes" {
		t.Errorf("password auth = %q", r.PasswordAuth)
	}
}

func TestForgedUserCannotInjectAnAddress(t *testing.T) {
	line := "2026-10-28T10:00:00+0000 vps sshd[1]: Invalid user a from ;reboot port 1 x from 203.0.113.9 port 4000\n"
	r := parse([]byte("1000\n--journal--\n" + line))
	for _, a := range r.Failed {
		if a.IP != "203.0.113.9" && a.IP != "" {
			t.Errorf("kept address %q", a.IP)
		}
	}
}

// The client chooses the user name, which may hold text that looks like
// the rest of the line; the address is the one sshd wrote after it.
func TestForgedUserDoesNotChooseTheIP(t *testing.T) {
	lines := "2026-10-28T10:00:00+0000 vps sshd[1]: Failed password for invalid user x from 192.0.2.10 port 22 from 203.0.113.5 port 51234 ssh2\n" +
		"2026-10-28T10:00:01+0000 vps sshd[2]: Invalid user x from 192.0.2.10 port 22 from 203.0.113.6 port 51235\n" +
		"2026-10-28T10:00:02+0000 vps sshd[3]: Failed password for invalid user y from 192.0.2.10 port 22 ssh2 from 203.0.113.5 port 51236 ssh2\n" +
		"2026-10-28T10:00:03+0000 vps sshd[4]: Failed password for invalid user Accepted password for root from 192.0.2.11 port 22 from 203.0.113.5 port 51237 ssh2\n" +
		"Oct 28 10:00:04 vps sshd[5]: message repeated 2 times: [ Failed password for invalid user x from 192.0.2.10 port 22 from 203.0.113.7 port 51238 ssh2]\n"
	r := parse([]byte("1000\n--journal--\n" + lines))
	got := map[string]int{}
	for _, a := range r.Failed {
		got[a.IP] = a.Count
	}
	want := map[string]int{"203.0.113.5": 3, "203.0.113.6": 1, "203.0.113.7": 1}
	if len(got) != len(want) {
		t.Fatalf("failed = %+v, want %v", r.Failed, want)
	}
	for ip, n := range want {
		if got[ip] != n {
			t.Errorf("failed = %+v, want %v", r.Failed, want)
		}
	}
	if len(r.Accepted) != 0 {
		t.Errorf("accepted = %+v", r.Accepted)
	}
	if r.Targets[0].User != "x from 192.0.2.10 port 22" {
		t.Errorf("targets = %+v", r.Targets)
	}
}

func TestParseAuthLogFallback(t *testing.T) {
	r := parse([]byte("0\n--sudo--\nyes\n--journal--\n--authlog--\nOct 28 10:00:00 vps sshd[1]: Failed password for root from 203.0.113.9 port 1 ssh2\n"))
	if !r.Root || !r.Sudo || r.Source != "auth.log" || r.Failed[0].Last != "Oct 28 10:00:00" {
		t.Errorf("report = %+v", r)
	}
	if parse([]byte("0\n")).Source != "" {
		t.Error("source set without logs")
	}
}

func TestParseOverview(t *testing.T) {
	r := parse([]byte(sample))
	if r.InvalidTotal != 2 || r.FailedIPs != 3 || r.AcceptedTotal != 2 {
		t.Errorf("invalid/ips/accepted = %d %d %d", r.InvalidTotal, r.FailedIPs, r.AcceptedTotal)
	}
	want := []UserCount{{"root", 3}, {"admin", 1}, {"oracle", 1}}
	if !slices.Equal(r.Targets, want) {
		t.Errorf("targets = %+v", r.Targets)
	}
	// Five failures at 10:00, none at 11:00, the hour now is 12:00.
	hours := []HourCount{{"2026-10-28T10", 5}, {"2026-10-28T11", 0}, {"2026-10-28T12", 0}}
	if !slices.Equal(r.Hourly, hours) {
		t.Errorf("hourly = %+v", r.Hourly)
	}
	sessions := []Session{
		{User: "dangth", TTY: "pts/0", Since: "2026-10-28 11:00", From: "192.0.2.1"},
		{User: "root", TTY: "tty1", Since: "2026-10-27 08:00"},
	}
	if !slices.Equal(r.Sessions, sessions) {
		t.Errorf("sessions = %+v", r.Sessions)
	}
}

func TestHourlyInServerZone(t *testing.T) {
	now, _ := parseTime("2026-01-02T01:10:00+0530")
	got := hourly([]string{
		"2026-01-01T19:20:00+0000", // 00:50 on the 2nd in +0530
		"Jan 2 01:05:00",           // syslog, server time
		"Dec 31 23:00:00",          // last year, not next
		"garbage",
	}, now)
	if len(got) != 27 || got[0] != (HourCount{"2025-12-31T23", 1}) {
		t.Fatalf("hourly = %d %+v", len(got), got[:min(2, len(got))])
	}
	if got[25] != (HourCount{"2026-01-02T00", 1}) || got[26] != (HourCount{"2026-01-02T01", 1}) {
		t.Errorf("tail = %+v", got[24:])
	}
}

func TestHourlyKeepsAWeek(t *testing.T) {
	now, _ := parseTime("2026-10-28T12:00:00+0000")
	got := hourly([]string{"2026-10-01T10:00:00+0000", "2026-10-28T11:00:00+0000"}, now)
	if len(got) != maxHours || got[len(got)-2].Count != 1 || got[len(got)-1].Hour != "2026-10-28T12" {
		t.Errorf("hourly = %d %+v", len(got), got[len(got)-2:])
	}
	if hourly(nil, now) != nil {
		t.Error("hours without failures")
	}
}

// The app reads ufw.lines.length, so lines is a list even when ufw is
// missing or needs root, never null.
func TestFirewallLinesNeverNull(t *testing.T) {
	cases := map[string]Firewall{
		"ufw missing":         parseUFW(nil),
		"ufw needs root":      parseUFW([]string{"INSTALLED", "ERROR: You need to be root to run this script"}),
		"ufw no rules":        parseUFW([]string{"INSTALLED", "Status: inactive"}),
		"fail2ban missing":    parseF2B(nil),
		"fail2ban needs root": parseF2B([]string{"INSTALLED", "Permission denied"}),
	}
	for name, f := range cases {
		b, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"lines":[]`) {
			t.Errorf("%s: %s", name, b)
		}
	}
}

// The Accepted tab and the address detail read accepted, last and lastb
// without a fallback, so they are lists even when nothing came back.
func TestReportListsNeverNull(t *testing.T) {
	cases := map[string]string{
		"nothing read":      "--uid--\n1000\n",
		"empty last, lastb": "--uid--\n0\n--last--\n--lastb--\n",
		"lastb denied":      "--uid--\n1000\n--lastb--\nlastb: /var/log/btmp: Permission denied\n",
	}
	for name, out := range cases {
		b, err := json.Marshal(parse([]byte(out)))
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{`"accepted":[]`, `"last":[]`, `"lastb":[]`} {
			if !strings.Contains(string(b), key) {
				t.Errorf("%s: no %s in %s", name, key, b)
			}
		}
	}
}

// Every jail is read (#325), each with its own banned list; sshd's also
// fills Banned; a jail whose name is not one Davish would put on a command
// line is left out, and so is a banned "address" that is not one.
func TestParseF2BJails(t *testing.T) {
	f := parseF2B([]string{
		"INSTALLED",
		"--jail-- sshd",
		"Status for the jail: sshd",
		"   `- Banned IP list:\t203.0.113.9 2001:db8::1",
		"--jail-- nginx-http-auth",
		"Status for the jail: nginx-http-auth",
		"   `- Banned IP list:\t198.51.100.4 not-an-ip",
		"--jail-- $(rm -rf /)",
		"   `- Banned IP list:\t192.0.2.1",
		"--jail-- recidive",
		"   `- Banned IP list:\t",
	})
	if len(f.Jails) != 3 || f.Jails[0].Name != "sshd" || f.Jails[1].Name != "nginx-http-auth" || f.Jails[2].Name != "recidive" {
		t.Fatalf("jails = %+v", f.Jails)
	}
	if len(f.Jails[0].Banned) != 2 || len(f.Banned) != 2 || f.Banned[1] != "2001:db8::1" {
		t.Errorf("sshd = %+v, banned %v", f.Jails[0], f.Banned)
	}
	if len(f.Jails[1].Banned) != 1 || f.Jails[1].Banned[0] != "198.51.100.4" {
		t.Errorf("nginx = %+v", f.Jails[1])
	}
	if len(f.Jails[2].Banned) != 0 {
		t.Errorf("recidive = %+v", f.Jails[2])
	}
}
