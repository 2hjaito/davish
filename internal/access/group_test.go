package access

import (
	"strings"
	"testing"
)

func TestValidGroup(t *testing.T) {
	for _, g := range []string{"davish-g-intern", "davish-g-ops2", "davish-g-qa-team"} {
		if !ValidGroup(g) {
			t.Errorf("%q refused", g)
		}
	}
	for _, g := range []string{"", "davish-intern", "davish-g-", "davish-g-x", "davish-g-Intern", "davish-g-1ab", "docker", "davish-g-a;b", "davish-g-" + strings.Repeat("a", 18)} {
		if ValidGroup(g) {
			t.Errorf("%q accepted", g)
		}
	}
}

func TestPlanGroup(t *testing.T) {
	p, err := PlanGroup(GroupSpec{Name: "davish-g-intern", Folders: []string{"/var/www/site", "/srv/app logs"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	c := p.SetUp.Command
	for _, want := range []string{"groupadd", "DAVISH_NOT_SET_UP", "DAVISH_EXISTS", `setfacl -R -P -m "g:$g:rX"`, `"d:g:$g:rX"`, "DAVISH_GROUP_CREATED"} {
		if !strings.Contains(c, want) {
			t.Errorf("set up lacks %q", want)
		}
	}
	// The grants file is written before the ACLs, so a removal after a
	// half-done setup still knows the folders.
	if strings.Index(c, grants) > strings.Index(c, `setfacl -R -P -m`) {
		t.Error("ACLs before the grants file")
	}
	r := p.Remove.Command
	for _, want := range []string{"DAVISH_MEMBERS", "DAVISH_NOT_OURS", `setfacl -R -P -x "g:$g"`, `"d:g:$g"`, "groupdel"} {
		if !strings.Contains(r, want) {
			t.Errorf("remove lacks %q", want)
		}
	}
	// G4: only our group's entries; nothing removed wholesale.
	for _, bad := range []string{"setfacl -b", "setfacl -k", "rm -r", "u:"} {
		if strings.Contains(r, bad) {
			t.Errorf("remove has %q", bad)
		}
	}
	// List and remove read the same grants file (rule 1 of INCIDENT-296).
	if !strings.Contains(p.List.Command, grants+`/"$g"`) || !strings.Contains(r, grants+`/"$g"`) {
		t.Error("list and remove differ on the grants file")
	}
}

func TestPlanGroupRefuses(t *testing.T) {
	for i, g := range []GroupSpec{
		{Name: "docker"},
		{Name: "davish-g-intern", Folders: []string{"/etc/ssh"}},
		{Name: "davish-g-intern", Folders: []string{"/"}},
		{Name: "davish-g-intern", Folders: []string{"/var/www", "/var/www"}},
		{Name: "davish-g-intern", Folders: make([]string, 21)},
	} {
		if _, err := PlanGroup(g, false); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestUserInGroup(t *testing.T) {
	u := spec()
	u.Group = "davish-g-intern"
	u.Journal = true
	principal, err := u.check()
	if err != nil {
		t.Fatal(err)
	}
	c := createLine(u, principal)
	if !strings.Contains(c, "-G systemd-journal,davish-g-intern ") || !strings.Contains(c, "DAVISH_NO_GROUP") {
		t.Errorf("create does not join the group: %s", c)
	}
	// G3: the id check names exactly the account's own group, journal and
	// the access group.
	if !strings.Contains(c, "'davish-intern systemd-journal davish-g-intern'") {
		t.Error("id check does not list the expected groups")
	}
	// G2: no user takes a group's name; G3: only access groups.
	bad := spec()
	bad.Name = "davish-g-intern"
	if _, err := PlanUser(bad, false); err == nil {
		t.Error("a user named like a group was accepted")
	}
	bad = spec()
	bad.Group = "docker"
	if _, err := PlanUser(bad, false); err == nil {
		t.Error("a user joining docker was accepted")
	}
}
