package access

import (
	"strings"
	"testing"
	"time"
)

func TestCheckFolder(t *testing.T) {
	for _, f := range []string{"/var/www/site", "/srv/app/logs", "/opt/app", "/home/deploy/app", "/var/log/nginx", "/data with space"} {
		if err := CheckFolder(f); err != nil {
			t.Errorf("%q refused: %v", f, err)
		}
	}
	for _, f := range []string{
		"", "relative", "/", "/etc", "/root", "/home", "/var", "/root/x", "/etc/ssh", "/etc/ssh/keys", "/proc/1",
		"/var/www/../../etc", "/var//www", "/var/www/", "/var/www;rm", "/var/$(x)", "/var/`x`", "/var/www\nx",
		"/etc/ssl/private/k", "/var/lib/docker/volumes", "/" + strings.Repeat("a", 600),
	} {
		if err := CheckFolder(f); err == nil {
			t.Errorf("%q accepted", f)
		}
	}
}

func spec() UserSpec {
	return UserSpec{Name: "davish-intern", Server: server, Folders: []string{"/var/www/site", "/var/log/nginx"}}
}

func TestPlanUser(t *testing.T) {
	p, err := PlanUser(spec(), false)
	if err != nil {
		t.Fatal(err)
	}
	c := p.Create.Command
	for _, want := range []string{
		"useradd --create-home --shell /bin/bash --user-group",
		"usermod -p", "id -Gn", "setfacl -R -P -m", "cron.deny", "at.deny", "hard nproc 256",
		"disable-linger", "DAVISH_CREATED", "davish-intern@" + server,
	} {
		if !strings.Contains(c, want) {
			t.Errorf("create lacks %q", want)
		}
	}
	// The principal file comes last, so the account is unreachable until
	// everything else worked.
	if strings.LastIndex(c, "setfacl -R -P -m") > strings.Index(c, `"$t" `+Principals+"/davish-intern") {
		t.Error("the principal is written before the ACLs")
	}
	// D3: no group beyond its own unless journal is chosen.
	if strings.Contains(c, "systemd-journal") || strings.Contains(c, " -G ") {
		t.Error("an extra group without journal")
	}
	j := spec()
	j.Journal = true
	j.Expires = time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	pj, err := PlanUser(j, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pj.Create.Command, "-G systemd-journal") || !strings.Contains(pj.Create.Command, "chage -E 2027-01-31") {
		t.Error("journal or expiry missing")
	}
	if strings.Contains(pj.Create.Command, "sudo") {
		t.Error("the root form uses sudo")
	}
	for _, w := range []string{"pkill -KILL", "setfacl -R -P -x", "userdel", "diff -rq /etc/skel", "--one-file-system"} {
		if !strings.Contains(p.Remove.Command, w) {
			t.Errorf("remove lacks %q", w)
		}
	}
	if strings.Contains(p.Remove.Command, "userdel -r") || strings.Contains(p.Remove.Command, "rm -rf") {
		t.Error("D12: remove deletes wholesale")
	}
	// List and remove read the same paths (rule 1 of INCIDENT-296).
	for _, path := range []string{Principals + `/"$n"`, grants + `/"$n"`, "/etc/cron.deny", "/etc/at.deny", `/etc/security/limits.d/50-"$n".conf`} {
		if !strings.Contains(p.List.Command, path) || !strings.Contains(p.Remove.Command, path) {
			t.Errorf("list and remove differ on %s", path)
		}
	}
}

func TestPlanUserRefuses(t *testing.T) {
	bad := []func(*UserSpec){
		func(u *UserSpec) { u.Name = "root" },
		func(u *UserSpec) { u.Name = "davish-X" },
		func(u *UserSpec) { u.Server = "nope" },
		func(u *UserSpec) { u.Folders = []string{"/etc"} },
		func(u *UserSpec) { u.Folders = []string{"/var/www", "/var/www"} },
		func(u *UserSpec) { u.Folders = make([]string, 21) },
	}
	for i, edit := range bad {
		u := spec()
		edit(&u)
		if _, err := PlanUser(u, false); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}

func TestParseScanAndRemoval(t *testing.T) {
	sc := ParseScan([]byte("--secrets--\n/var/www/site/.env\n/srv/app/key.pem\n--homes--\n/home/old\n--hidepid--\n--acl--\n/usr/bin/setfacl\n--cronallow--\n"))
	if len(sc.Secrets) != 2 || len(sc.Homes) != 1 || sc.Hidepid || !sc.ACL {
		t.Errorf("%+v", sc)
	}
	r := ParseRemoval([]byte("--account--\ndavish-intern:/home/davish-intern\n--principal--\n" + Principals + "/davish-intern\n--grants--\n/var/www/site\n--processes--\n123 bash\n--deny--\n/etc/cron.deny\n--limits--\n/etc/security/limits.d/50-davish-intern.conf\n--home--\nused\n"))
	if !r.Account || !r.Principal || len(r.Folders) != 1 || len(r.Processes) != 1 || len(r.Deny) != 1 || !r.Limits || r.Home != "used" {
		t.Errorf("%+v", r)
	}
}
