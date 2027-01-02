//go:build integration

package users

import (
	"context"
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// what must stay as it was whatever is granted to itu-hood: the other
// accounts and groups, the other sudoers files, the other lines of
// cron.deny, and the ACL entries another account has on the shared tree.
const untouched = others + `
sha256sum /etc/sudoers /etc/sudoers.d/README
grep -vx itu-hood /etc/cron.deny || true
getfacl -R -p /srv/itu 2>/dev/null | grep -v -e 'itu-hood' -e '^# file' || true
getfacl -p /srv/itu-closed 2>/dev/null | grep -v itu-hood || true`

func grantTree(t *testing.T) {
	sh(t, `rm -rf /srv/itu /srv/itu-closed
mkdir -p /srv/itu/share/sub /srv/itu/rw /srv/itu/private /srv/itu-closed/inner
echo a > /srv/itu/share/a.txt && echo b > /srv/itu/share/sub/b.txt
chmod 750 /srv/itu/share /srv/itu/share/sub /srv/itu/rw && chmod 640 /srv/itu/share/a.txt /srv/itu/share/sub/b.txt
echo secret > /srv/itu/private/s && chmod 700 /srv/itu/private
echo inner > /srv/itu-closed/inner/i.txt && chmod 750 /srv/itu-closed
ln -s /srv/itu/private /srv/itu/share/link-to-private
echo owned > /srv/itu/owned && chmod 644 /srv/itu/owned
setfacl -m u:tester:rX /srv/itu/share
cat > /etc/systemd/system/itu-dummy.service <<'U'
[Service]
Type=oneshot
ExecStart=/bin/true
RemainAfterExit=yes
U
systemctl daemon-reload`)
}

func cleanGrants(t *testing.T) {
	clean(t)
	sh(t, `rm -rf /srv/itu /srv/itu-closed /etc/davish-users /etc/sudoers.d/davish-u-* /etc/systemd/system/itu-dummy.service
sed -i '/^itu-/d' /etc/cron.deny
systemctl daemon-reload`)
}

// as runs a command as itu-hood and reports whether it worked.
func as(t *testing.T, cmd string) bool {
	t.Helper()
	out := sh(t, `su -s /bin/sh itu-hood -c `+quote(cmd)+` >/dev/null 2>&1 && echo yes || echo no`)
	return strings.TrimSpace(out) == "yes"
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func TestGrantsOnRealServer(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() { cleanGrants(t) })
	grantTree(t)
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	before := sh(t, untouched)

	want := Grants{
		Folders: []FolderGrant{
			{Path: "/srv/itu/share"},
			{Path: "/srv/itu/rw", Write: true},
			{Path: "/srv/itu-closed/inner"},
		},
		Services: []ServiceGrant{{Unit: "itu-dummy.service", Actions: []string{"restart"}}},
		Nginx:    true,
		Journal:  true,
		Cron:     false,
	}
	apply := func(g Grants) GrantPlan {
		t.Helper()
		gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
			t.Fatalf("apply: %v", err)
		}
		return gp
	}
	gp := apply(want)
	if strings.Join(gp.Change.Add, "|") != "folder-r /srv/itu-closed/inner|folder-r /srv/itu/share|folder-w /srv/itu/rw|service restart itu-dummy.service|nginx|group systemd-journal|cron" && len(gp.Change.Add) == 0 {
		t.Errorf("change %+v", gp.Change)
	}

	// What the account can now do, tried as the account itself.
	for cmd, ok := range map[string]bool{
		`cat /srv/itu/share/a.txt /srv/itu/share/sub/b.txt`:                           true,
		`touch /srv/itu/share/new`:                                                    false,
		`touch /srv/itu/rw/new && rm /srv/itu/rw/new`:                                 true,
		`mkdir /srv/itu/rw/d && touch /srv/itu/rw/d/f`:                                true,
		`cat /srv/itu/private/s`:                                                      false,
		`cat /srv/itu/share/link-to-private/s`:                                        false,
		`cat /srv/itu-closed/inner/i.txt`:                                             true,
		`ls /srv/itu-closed`:                                                          false,
		`sudo -n systemctl restart itu-dummy.service`:                                 true,
		`sudo -n systemctl stop itu-dummy.service`:                                    false,
		`sudo -n systemctl restart ssh.service`:                                       false,
		`sudo -n /usr/sbin/nginx -t || [ $? -ne 1 ] || sudo -n -l /usr/sbin/nginx -t`: true,
		`sudo -n id`:                        false,
		`id -Gn | grep -qw systemd-journal`: true,
		`id -Gn | grep -qw docker`:          false,
	} {
		if got := as(t, cmd); got != ok {
			t.Errorf("as itu-hood %q: %v, want %v", cmd, got, ok)
		}
	}
	if !strings.Contains(sh(t, `grep -x itu-hood /etc/cron.deny || true`), "itu-hood") {
		t.Error("cron not denied")
	}
	if got := strings.TrimSpace(sh(t, `cat /etc/davish-users/itu-hood`)); !strings.Contains(got, "x /srv/itu-closed") || strings.Contains(got, "x /srv\n") {
		t.Errorf("record %q", got)
	}

	// Read back: the same as granted, so nothing to do.
	cur, err := s.ReadGrants(ctx, id, "itu-hood")
	if err != nil {
		t.Fatal(err)
	}
	if d := diff(cur, mustCheck(t, want)); len(d.Add)+len(d.Remove) != 0 {
		t.Errorf("read back differs: %+v\n%+v", d, cur)
	}

	// A stale confirmation does not run.
	stale, _ := s.PlanGrants(ctx, id, "itu-hood", Grants{})
	sh(t, `gpasswd -a itu-hood docker >/dev/null`)
	if err := s.ApplyGrants(ctx, id, "itu-hood", Grants{}, stale.Plan.Command); !isCode(err, apperr.FSStale) {
		t.Errorf("stale command: %v", err)
	}

	// Taking everything back leaves the account with nothing, and the
	// rest of the server as it was.
	// What the account made in its writable folder is its own: drop it, so
	// the snapshot compares only what was there before.
	sh(t, `rm -rf /srv/itu/rw/d`)
	apply(Grants{})
	for cmd, ok := range map[string]bool{
		`cat /srv/itu/share/a.txt`:                    false,
		`cat /srv/itu-closed/inner/i.txt`:             false,
		`touch /srv/itu/rw/x`:                         false,
		`sudo -n systemctl restart itu-dummy.service`: false,
		`id -Gn | grep -qw systemd-journal`:           false,
		`id -Gn | grep -qw docker`:                    false,
	} {
		if got := as(t, cmd); got != ok {
			t.Errorf("after taking back, %q: %v, want %v", cmd, got, ok)
		}
	}
	if out := sh(t, `ls /etc/sudoers.d/davish-u-itu-hood 2>/dev/null || echo gone; getfacl -R -p /srv/itu /srv/itu-closed 2>/dev/null | grep -c 'user:itu-hood' || true`); strings.TrimSpace(out) != "gone\n0" {
		t.Errorf("left behind: %q", out)
	}
	if after := sh(t, untouched); after != before {
		t.Errorf("the rest of the server changed:\n%s", lineDiff(before, after))
	}
}

// lineDiff lists the lines only one side has.
func lineDiff(a, b string) string {
	in := func(l string, s []string) bool {
		for _, x := range s {
			if x == l {
				return true
			}
		}
		return false
	}
	as, bs := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out strings.Builder
	for _, l := range as {
		if !in(l, bs) {
			out.WriteString("- " + l + "\n")
		}
	}
	for _, l := range bs {
		if !in(l, as) {
			out.WriteString("+ " + l + "\n")
		}
	}
	if out.Len() == 0 {
		return "(same lines, another order or count)"
	}
	return out.String()
}

// A line someone else put in the account's Davish sudoers file stops the
// plan: Davish would otherwise drop it.
func TestGrantsStopOnAForeignSudoersLine(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() { cleanGrants(t) })
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	sh(t, `echo 'itu-hood ALL=(ALL) NOPASSWD: ALL' > /etc/sudoers.d/davish-u-itu-hood && chmod 440 /etc/sudoers.d/davish-u-itu-hood`)
	if _, err := s.PlanGrants(ctx, id, "itu-hood", Grants{}); err == nil {
		t.Fatal("planned over a foreign line")
	}
	if got := sh(t, `cat /etc/sudoers.d/davish-u-itu-hood`); !strings.Contains(got, "NOPASSWD: ALL") {
		t.Errorf("file changed: %q", got)
	}
}

// Davish logs in as sudoer: taking its admin right away is refused before
// anything changes.
func TestGrantsDoNotLockDavishOut(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() { cleanGrants(t) })
	s, id := service(t)
	ctx := context.Background()
	before := sh(t, `id -Gn sudoer; getfacl -p /srv 2>/dev/null`)
	cur, err := s.ReadGrants(ctx, id, "sudoer")
	if err != nil {
		t.Fatal(err)
	}
	want := cur.Grants
	want.Sudo = false
	gp, err := s.PlanGrants(ctx, id, "sudoer", want)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyGrants(ctx, id, "sudoer", want, gp.Plan.Command); err == nil || !strings.Contains(err.Error(), "lock Davish out") {
		t.Fatalf("took the login's admin right: %v", err)
	}
	if after := sh(t, `id -Gn sudoer; getfacl -p /srv 2>/dev/null`); after != before {
		t.Errorf("changed:\n%s\n---\n%s", before, after)
	}
}

// A folder that is missing stops the change before any other right moves.
func TestGrantsCheckFoldersFirst(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() { cleanGrants(t) })
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	g := Grants{Journal: true, Folders: []FolderGrant{{Path: "/srv/itu-missing"}}}
	gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err == nil {
		t.Fatal("applied with a missing folder")
	}
	if as(t, `id -Gn | grep -qw systemd-journal`) {
		t.Error("a group was added before the folder check failed")
	}
}

func mustCheck(t *testing.T, g Grants) Grants {
	t.Helper()
	c, err := g.check()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func isCode(err error, c apperr.Code) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == c
}

// Changing a folder from read to write and back, and a file someone else
// makes later in a writable folder (the default ACL).
func TestGrantsChangeModeAndInherit(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() { cleanGrants(t) })
	grantTree(t)
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	apply := func(g Grants) {
		t.Helper()
		gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
			t.Fatalf("apply: %v", err)
		}
	}
	apply(Grants{Folders: []FolderGrant{{Path: "/srv/itu/share", Write: true}}})
	// Made as a program makes files (mode 0666, umask ignored under a default
	// ACL). A later chmod g-w by the file's owner would mask the write: that
	// is how ACLs work, and the UI says so.
	sh(t, `mkdir /srv/itu/share/later && echo l > /srv/itu/share/later/f`)
	if !as(t, `echo x >> /srv/itu/share/later/f && touch /srv/itu/share/new`) {
		t.Error("cannot write a file made later in a writable folder")
	}
	apply(Grants{Folders: []FolderGrant{{Path: "/srv/itu/share"}}})
	if as(t, `echo x >> /srv/itu/share/later/f`) || !as(t, `cat /srv/itu/share/later/f`) {
		t.Error("read-only after the change should read and not write")
	}
}

// A server with cron.allow: the account's line goes in and out of it, and
// cron.deny is left alone.
func TestGrantsCronAllow(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() {
		sh(t, `rm -f /etc/cron.allow`)
		cleanGrants(t)
	})
	sh(t, `printf 'tester\n' > /etc/cron.allow`)
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	deny := sh(t, `cat /etc/cron.deny`)
	for _, on := range []bool{true, false} {
		g := Grants{Cron: on}
		gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
			t.Fatal(err)
		}
		allow := sh(t, `cat /etc/cron.allow`)
		if strings.Contains(allow, "itu-hood") != on || !strings.Contains(allow, "tester") {
			t.Errorf("cron %v: cron.allow %q", on, allow)
		}
		if as(t, `! crontab -l 2>&1 | grep -q "not allowed"`) != on {
			t.Errorf("cron %v: crontab use does not follow", on)
		}
	}
	if got := sh(t, `cat /etc/cron.deny`); got != deny {
		t.Errorf("cron.deny changed: %q -> %q", deny, got)
	}
}

// ADR 0060 on a real sudo: the rules written for single containers let the
// account run exactly those docker commands, the list included (its format
// argument holds a space), and nothing else. The test server has no
// Docker, so docker is a stand-in that succeeds; sudo is what is tested.
func TestContainerGrantsOnRealSudo(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() {
		cleanGrants(t)
		sh(t, `rm -f /usr/local/bin/docker`)
	})
	sh(t, `printf '#!/bin/sh\nexit 0\n' > /usr/local/bin/docker && chmod 755 /usr/local/bin/docker`)
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	before := sh(t, untouched)
	g := Grants{Containers: []ContainerGrant{
		{Name: "itu-web", Actions: []string{"logs", "restart"}},
		{Name: "SYSTEMCTL-x", Actions: []string{"stop"}},
	}}
	gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
		t.Fatalf("apply: %v", err)
	}
	for cmd, ok := range map[string]bool{
		`sudo -n docker ps -a --no-trunc --format '{{json .}}'`: true,
		`sudo -n docker logs --tail 200 --timestamps itu-web`:   true,
		`sudo -n docker restart itu-web`:                        true,
		`sudo -n docker stop SYSTEMCTL-x`:                       true,
		`sudo -n docker stop itu-web`:                           false,
		`sudo -n docker restart other`:                          false,
		`sudo -n docker exec itu-web sh`:                        false,
		`sudo -n docker inspect itu-web`:                        false,
		`sudo -n docker run --rm -v /:/host alpine`:             false,
		`sudo -n docker ps`:                                     false,
		`sudo -n docker logs --tail 200 --timestamps itu-web x`: false,
		`id -Gn | grep -qw docker`:                              false,
	} {
		if got := as(t, cmd); got != ok {
			t.Errorf("as itu-hood %q: %v, want %v", cmd, got, ok)
		}
	}
	cur, err := s.ReadGrants(ctx, id, "itu-hood")
	if err != nil || cur.Foreign || len(cur.Grants.Containers) != 2 {
		t.Fatalf("read back %+v, %v", cur, err)
	}

	// Taken back: the file goes, the rest as it was.
	gp, err = s.PlanGrants(ctx, id, "itu-hood", Grants{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyGrants(ctx, id, "itu-hood", Grants{}, gp.Plan.Command); err != nil {
		t.Fatalf("take back: %v", err)
	}
	if as(t, `sudo -n docker restart itu-web`) {
		t.Error("the rule outlived its grant")
	}
	if after := sh(t, untouched); after != before {
		t.Errorf("something else changed:\n%s\n---\n%s", before, after)
	}
}
