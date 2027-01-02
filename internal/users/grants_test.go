package users

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGrantsCheck(t *testing.T) {
	g, err := Grants{
		Folders:  []FolderGrant{{Path: "/srv/b"}, {Path: "/srv/a", Write: true}},
		Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"restart", "start"}}, {Unit: "app@1.service", Actions: []string{"stop"}}, {Unit: "idle.service"}},
	}.check()
	if err != nil {
		t.Fatal(err)
	}
	if g.Folders[0].Path != "/srv/a" || g.Services[0].Unit != "app@1.service" || len(g.Services) != 2 {
		t.Errorf("sorted and empty dropped: %+v", g)
	}
	if strings.Join(g.Services[1].Actions, ",") != "start,restart" {
		t.Errorf("actions in order: %v", g.Services[1].Actions)
	}
	for _, bad := range []Grants{
		{Folders: []FolderGrant{{Path: "/root/x"}}},
		{Folders: []FolderGrant{{Path: "/etc"}}},
		{Folders: []FolderGrant{{Path: "/srv/a"}, {Path: "/srv/a", Write: true}}},
		{Services: []ServiceGrant{{Unit: "web", Actions: []string{"restart"}}}},
		{Services: []ServiceGrant{{Unit: "a b.service", Actions: []string{"restart"}}}},
		{Services: []ServiceGrant{{Unit: "x:y.service", Actions: []string{"restart"}}}},
		{Services: []ServiceGrant{{Unit: "*.service", Actions: []string{"restart"}}}},
		{Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"edit"}}}},
		{Services: []ServiceGrant{{Unit: "nginx.service", Actions: []string{"restart"}}}},
		{Services: []ServiceGrant{{Unit: "a.service", Actions: []string{"start"}}, {Unit: "a.service", Actions: []string{"stop"}}}},
	} {
		if _, err := bad.check(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestSudoersText(t *testing.T) {
	if sudoersText("hood", Grants{Docker: true, Cron: true}) != "" {
		t.Error("a file without sudo rights")
	}
	txt := sudoersText("hood", Grants{Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"restart"}}}, Nginx: true})
	want := []string{
		"hood ALL=(root) NOPASSWD: SYSTEMCTL restart web.service",
		"hood ALL=(root) NOPASSWD: NGINX -t",
		"hood ALL=(root) NOPASSWD: SYSTEMCTL reload nginx.service",
	}
	for _, w := range want {
		if !strings.Contains(txt, w+"\n") {
			t.Errorf("missing %q in\n%s", w, txt)
		}
	}
	if strings.ContainsAny(strings.ReplaceAll(txt, "# Written by Davish (Users). Davish rewrites this file; edits are lost.", ""), "*,\\") {
		t.Errorf("a wildcard or list in\n%s", txt)
	}
}

// The file as the server has it (paths filled in) reads back as granted.
func TestParseCurrentRoundTrip(t *testing.T) {
	g := Grants{
		Folders:  []FolderGrant{{Path: "/srv/a", Write: true}, {Path: "/srv/b"}},
		Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"start", "restart"}}},
		Nginx:    true, Docker: true, Journal: true, Cron: true,
	}
	file := strings.NewReplacer("SYSTEMCTL", "/usr/bin/systemctl", "NGINX", "/usr/sbin/nginx").Replace(sudoersText("hood", g))
	var out strings.Builder
	out.WriteString("G\thood docker systemd-journal davish-users\nH\tdocker\nH\tsudo\nR\tw /srv/a\nR\tr /srv/b\nR\tx /srv\nC\tyes\n")
	for _, l := range strings.Split(strings.TrimSpace(file), "\n") {
		out.WriteString("S\t" + l + "\n")
	}
	c := ParseCurrent([]byte(out.String()))
	if c.Foreign {
		t.Fatalf("own file read as foreign:\n%s", file)
	}
	if d := diff(c, g); len(d.Add) != 0 || len(d.Remove) != 0 {
		t.Errorf("round trip differs: %+v\ncurrent %+v", d, c.Grants)
	}
	if len(c.Opened) != 1 || c.Opened[0] != "/srv" || len(c.Has) != 2 {
		t.Errorf("opened %v has %v", c.Opened, c.Has)
	}
}

func TestParseCurrentForeign(t *testing.T) {
	for _, l := range []string{
		"hood ALL=(ALL) NOPASSWD: ALL",
		"hood ALL=(root) NOPASSWD: /usr/bin/systemctl restart *",
		"hood ALL=(root) NOPASSWD: /usr/bin/systemctl restart nginx.service",
		"hood ALL=(root) NOPASSWD: /usr/sbin/nginx -t",
	} {
		if !ParseCurrent([]byte("S\t" + l + "\n")).Foreign {
			t.Errorf("%q not foreign", l)
		}
	}
}

func TestDiffWords(t *testing.T) {
	cur := Current{Grants: Grants{Folders: []FolderGrant{{Path: "/srv/a"}}, Docker: true, Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"restart"}}}}}
	want := Grants{Folders: []FolderGrant{{Path: "/srv/a", Write: true}}, Cron: true, Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"restart", "stop"}}}}
	d := diff(cur, want)
	if strings.Join(d.Add, "|") != "folder-w /srv/a|service stop web.service|cron" || strings.Join(d.Remove, "|") != "folder-r /srv/a|group docker" {
		t.Errorf("%+v", d)
	}
}

func TestApplyLineChecksBeforeChanging(t *testing.T) {
	l := applyLine("hood", Current{Grants: Grants{Sudo: true}}, Grants{
		Folders:  []FolderGrant{{Path: "/srv/a"}},
		Services: []ServiceGrant{{Unit: "web.service", Actions: []string{"restart"}}},
	})
	first := strings.Index(l, "setfacl -R")
	for _, check := range []string{"DAVISH_FOLDER", "DAVISH_SELF", "visudo -cf"} {
		if i := strings.Index(l, check); i < 0 || i > first {
			t.Errorf("%s comes after the first change", check)
		}
	}
	if strings.Index(l, `mv -f "$t" "$sud"`) < strings.Index(l, "gpasswd") {
		t.Error("the sudoers file is put in place before the other changes")
	}
}

// The window adds to these lists: they must be [] in JSON, never null.
func TestListsAreNeverNull(t *testing.T) {
	b, err := json.Marshal(ParseCurrent([]byte("G\thood\nC\tyes\n")))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("null in %s", b)
	}
	g, _ := Grants{}.check()
	if b, _ := json.Marshal(g); strings.Contains(string(b), "null") {
		t.Errorf("null in %s", b)
	}
	if b, _ := json.Marshal(diff(Current{}, Grants{})); strings.Contains(string(b), "null") {
		t.Errorf("null in %s", b)
	}
}

// ADR 0060: one rule per container and action, with the list, and the
// arguments the Docker window runs.
func TestSudoersTextContainers(t *testing.T) {
	txt := sudoersText("hood", Grants{Containers: []ContainerGrant{{Name: "web-1", Actions: []string{"logs", "restart"}}}})
	want := []string{
		"hood ALL=(root) NOPASSWD: DOCKER ps -a --no-trunc --format {{json .}}",
		"hood ALL=(root) NOPASSWD: DOCKER logs --tail 200 --timestamps web-1",
		"hood ALL=(root) NOPASSWD: DOCKER restart web-1",
	}
	for _, w := range want {
		if !strings.Contains(txt, w+"\n") {
			t.Errorf("missing %q in\n%s", w, txt)
		}
	}
	for _, bad := range []string{"exec", "inspect", " run ", "*"} {
		if strings.Contains(txt, bad) {
			t.Errorf("%q in\n%s", bad, txt)
		}
	}
}

func TestContainerGrantsCheck(t *testing.T) {
	for _, g := range []Grants{
		{Containers: []ContainerGrant{{Name: "web;id", Actions: []string{"restart"}}}},
		{Containers: []ContainerGrant{{Name: "-rf", Actions: []string{"restart"}}}},
		{Containers: []ContainerGrant{{Name: "web", Actions: []string{"exec"}}}},
		{Containers: []ContainerGrant{{Name: "web", Actions: []string{"logs"}}, {Name: "web", Actions: []string{"stop"}}}},
	} {
		if _, err := g.check(); err == nil {
			t.Errorf("accepted %+v", g.Containers)
		}
	}
	out, err := Grants{Containers: []ContainerGrant{{Name: "b", Actions: []string{"restart", "logs"}}, {Name: "a", Actions: nil}}}.check()
	if err != nil || len(out.Containers) != 1 || out.Containers[0].Name != "b" || strings.Join(out.Containers[0].Actions, ",") != "logs,restart" {
		t.Fatalf("check = %+v, %v", out.Containers, err)
	}
}

// The file as the server has it reads back as the same containers; a
// container whose name holds a placeholder word stays itself.
func TestParseCurrentContainers(t *testing.T) {
	g := Grants{
		Services:   []ServiceGrant{{Unit: "web.service", Actions: []string{"restart"}}},
		Containers: []ContainerGrant{{Name: "SYSTEMCTL-app", Actions: []string{"logs", "stop"}}, {Name: "db", Actions: []string{"restart"}}},
	}
	// What the server's sed does: each placeholder where it stands.
	file := strings.NewReplacer("NOPASSWD: SYSTEMCTL ", "NOPASSWD: /usr/bin/systemctl ", "NOPASSWD: DOCKER ", "NOPASSWD: /usr/bin/docker ").Replace(sudoersText("hood", g))
	if !strings.Contains(file, "/usr/bin/docker stop SYSTEMCTL-app\n") {
		t.Fatalf("name changed:\n%s", file)
	}
	var out strings.Builder
	for _, l := range strings.Split(strings.TrimSpace(file), "\n") {
		out.WriteString("S\t" + l + "\n")
	}
	c := ParseCurrent([]byte(out.String()))
	if c.Foreign {
		t.Fatalf("own file read as foreign:\n%s", file)
	}
	if d := diff(c, g); len(d.Add) != 0 || len(d.Remove) != 0 {
		t.Errorf("round trip differs: %+v\ncurrent %+v", d, c.Grants)
	}
	for _, l := range []string{
		"hood ALL=(root) NOPASSWD: /usr/bin/docker exec web sh",
		"hood ALL=(root) NOPASSWD: /usr/bin/docker restart *",
		"hood ALL=(root) NOPASSWD: /usr/bin/docker restart web", // without the list
	} {
		if !ParseCurrent([]byte("S\t" + l + "\n")).Foreign {
			t.Errorf("%q not foreign", l)
		}
	}
}

func TestApplyLineReplacesPlaceholdersWhereTheyStand(t *testing.T) {
	line := applyLine("hood", Current{}, Grants{Containers: []ContainerGrant{{Name: "web", Actions: []string{"restart"}}}})
	for _, w := range []string{`dk=$(command -v docker) || { echo DAVISH_NO_DOCKER; exit 3; }`, `s#NOPASSWD: DOCKER #NOPASSWD: ${dk:-} #`, `visudo -cf "$t"`} {
		if !strings.Contains(line, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Contains(line, "command -v systemctl") {
		t.Error("a containers-only file needs no systemctl")
	}
}
