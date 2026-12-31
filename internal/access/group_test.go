package access

import (
	"strings"
	"testing"

	"davish/internal/shellx"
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
	// G4: only our group's entries; nothing removed wholesale. setfacl -b
	// and -k come only in tidyLine, under its own checks (tidy_test.go).
	r = strings.ReplaceAll(r, shellx.Quote(tidyLine), "")
	for _, bad := range []string{"rm -r", "u:"} {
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

func TestParseGroups(t *testing.T) {
	gs := parseGroups([]string{
		"G\tdavish-g-intern\tdavish-ann,davish-bob",
		"F\tdavish-g-intern\t/var/www/site",
		"F\tdavish-g-intern\t/srv/a b",
		"G\tdavish-g-ops\t",
		"F\tdavish-g-other\t/nope",
		"G\tdocker\tx",
		"junk",
	})
	if len(gs) != 2 || gs[0].Name != "davish-g-intern" || len(gs[0].Members) != 2 || len(gs[0].Folders) != 2 ||
		gs[0].Folders[1] != "/srv/a b" || gs[1].Name != "davish-g-ops" || len(gs[1].Members) != 0 || len(gs[1].Folders) != 0 {
		t.Errorf("%+v", gs)
	}
}

func TestPlanGroupChange(t *testing.T) {
	g := GroupSpec{Name: "davish-g-intern", Folders: []string{"/srv/keep", "/srv/new"}}
	c, err := PlanGroupChange(g, []string{"/srv/keep", "/srv/old"}, []string{"davish-ann"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Added, ",") != "/srv/new" || strings.Join(c.Dropped, ",") != "/srv/old" || len(c.Members) != 1 {
		t.Errorf("%+v", c)
	}
	line := changeGroupLine(g.Name, []string{"/srv/keep", "/srv/old"}, g.Folders)
	// The change stops when the grants file is not what was listed.
	if !strings.Contains(line, "DAVISH_STALE") || !strings.Contains(line, `'/srv/keep
/srv/old'`) {
		t.Error("no stale check against the listed folders")
	}
	// Only the dropped folder loses the group's entry; the kept one is not touched.
	if strings.Count(line, `setfacl -R -P -x "g:$g"`) != 1 || strings.Contains(line, `-x "g:$g" '/srv/keep'`) {
		t.Error("the change takes back more than the dropped folder")
	}
	if strings.Count(line, `setfacl -R -P -m "g:$g:rX"`) != 1 {
		t.Error("the change gives more than the new folder")
	}
	// The union is recorded before any ACL change.
	if strings.Index(line, "/srv/keep\n/srv/old\n/srv/new") > strings.Index(line, "setfacl -R") {
		t.Error("the union is written after an ACL change")
	}
	if _, err := PlanGroupChange(g, g.Folders, nil, false); err == nil {
		t.Error("a change with nothing to change was planned")
	}
	if _, err := PlanGroupChange(GroupSpec{Name: g.Name, Folders: []string{"/etc/ssh"}}, nil, nil, false); err == nil {
		t.Error("G5: a refused folder was planned")
	}
}

func TestBookGroups(t *testing.T) {
	b, err := OpenBook(t.TempDir() + "/book.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.SaveGroup("docker", false); err == nil {
		t.Error("a bad group name was saved")
	}
	if _, err := b.SaveGroup("davish-g-intern", true); err != nil {
		t.Fatal(err)
	}
	if err := b.SetGroupServer("davish-g-intern", "s1", []string{"/srv/a"}); err != nil {
		t.Fatal(err)
	}
	if err := b.DeleteGroup("davish-g-intern"); err == nil {
		t.Error("a template still set up on a server was deleted")
	}
	b2, _ := OpenBook(b.path)
	gs := b2.Groups()
	if len(gs) != 1 || !gs[0].Journal || strings.Join(gs[0].Servers["s1"], ",") != "/srv/a" {
		t.Errorf("reopened %+v", gs)
	}
	if err := b2.SetGroupServer("davish-g-intern", "s1", nil); err != nil {
		t.Fatal(err)
	}
	if err := b2.DeleteGroup("davish-g-intern"); err != nil || len(b2.Groups()) != 0 {
		t.Errorf("delete: %v %+v", err, b2.Groups())
	}
}
