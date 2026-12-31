package security

import "testing"

// fail2ban prints the jail's counters beside the ban list, and they are the
// difference between "nothing is banned now" and "nothing was ever banned"
// (#672).
func TestParseF2BTotals(t *testing.T) {
	lines := []string{
		"INSTALLED",
		"bantime: 3600",
		"--jail-- sshd",
		"Status for the jail: sshd",
		"|- Filter",
		"|  |- Currently failed:\t1",
		"|  |- Total failed:\t13364",
		"`- Actions",
		"   |- Currently banned:\t0",
		"   |- Total banned:\t365",
		"   `- Banned IP list:",
	}
	f := parseF2B(lines)
	if f.Bantime != 3600 {
		t.Errorf("bantime = %d; want 3600", f.Bantime)
	}
	if len(f.Jails) != 1 {
		t.Fatalf("jails = %+v", f.Jails)
	}
	j := f.Jails[0]
	if j.FailedNow != 1 || j.FailedTotal != 13364 || j.BannedTotal != 365 {
		t.Errorf("counters = %+v; want 1/13364/365", j)
	}
	if len(j.Banned) != 0 {
		t.Errorf("banned = %v; want none", j.Banned)
	}

	// fail2ban that will not say: no bantime line, no ban length to print.
	f = parseF2B([]string{"INSTALLED", "--jail-- sshd", "Status for the jail: sshd"})
	if f.Bantime != 0 {
		t.Errorf("bantime = %d; want 0 when it could not be read", f.Bantime)
	}
}
