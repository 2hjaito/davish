//go:build integration

package users

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// gone is what must stay whatever happens to itu-hood: the other accounts
// and homes, the files it owns outside its home, and the rest of untouched.
const gone = `{ ` + untouched + `
find /home/tester -maxdepth 1 -printf '%f %s %u\n' | sort; } | grep -v -e '^# owner' -e '^# group'`

func removable(t *testing.T, s *Service, id string) {
	t.Helper()
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	g := Grants{
		Folders:  []FolderGrant{{Path: "/srv/itu/share"}, {Path: "/srv/itu-closed/inner"}},
		Services: []ServiceGrant{{Unit: "itu-dummy.service", Actions: []string{"restart"}}},
		Journal:  true, Cron: true,
	}
	gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
		t.Fatal(err)
	}
	sh(t, `su -s /bin/sh itu-hood -c 'echo work > ~/notes.txt; echo "0 3 * * * true" | crontab -'
chown itu-hood /srv/itu/owned
su -s /bin/sh itu-hood -c 'nohup sleep 300 >/dev/null 2>&1 &'
sleep 0.3`)
}

func TestRemoveOnRealServer(t *testing.T) {
	for _, drop := range []bool{false, true} {
		cleanGrants(t)
		grantTree(t)
		s, id := service(t)
		ctx := context.Background()
		before := sh(t, gone)
		removable(t, s, id)

		r, err := s.ReadRemoval(ctx, id, "itu-hood")
		if err != nil {
			t.Fatal(err)
		}
		if r.Home != "/home/itu-hood" || r.HomeFiles < 2 || !r.Crontab || !r.Davish || len(r.Processes) == 0 ||
			!slices.Contains(r.Elsewhere, "/srv/itu/owned") || len(r.Grants.Folders) != 2 || !r.Grants.Journal {
			t.Fatalf("listing %+v", r)
		}

		p, err := s.PlanRemove(ctx, id, "itu-hood", drop)
		if err != nil {
			t.Fatal(err)
		}
		kept, err := s.Remove(ctx, id, "itu-hood", drop, p.Command)
		if err != nil {
			t.Fatalf("remove (drop home %v): %v", drop, err)
		}
		if drop != (kept == "") {
			t.Errorf("drop %v kept %q", drop, kept)
		}
		home := strings.TrimSpace(sh(t, `[ -e /home/itu-hood/notes.txt ] && echo kept || echo gone`))
		if (home == "gone") != drop {
			t.Errorf("drop %v: home %s", drop, home)
		}
		if out := strings.TrimSpace(sh(t, `getent passwd itu-hood || echo no-user; getent group itu-hood || echo no-group
pgrep -u $(stat -c %u /srv/itu/owned) >/dev/null && echo running || echo stopped
ls /etc/sudoers.d/davish-u-itu-hood /etc/davish-users/itu-hood 2>/dev/null | wc -l
grep -c '^itu-hood$' /etc/cron.deny /etc/cron.allow 2>/dev/null | grep -v ':0' | wc -l
ls /var/spool/cron/crontabs/itu-hood 2>/dev/null | wc -l
getfacl -R -p /srv/itu /srv/itu-closed 2>/dev/null | grep -c 'user:itu-hood' || true`)); out != "no-user\nno-group\nstopped\n0\n0\n0\n0" {
			t.Errorf("drop %v left behind:\n%s", drop, out)
		}
		if after := sh(t, gone); after != before {
			t.Errorf("drop %v, the rest of the server changed:\n%s\n=== before\n%s\n=== after\n%s", drop, lineDiff(before, after), before, after)
		}
		if got := strings.TrimSpace(sh(t, `cat /srv/itu/owned`)); got != "owned" {
			t.Errorf("drop %v: a file outside the home changed: %q", drop, got)
		}
		sh(t, `rm -rf /home/itu-hood`)
	}
	cleanGrants(t)
}

// A home that is a link to somewhere else: removing the account with its
// home leaves the link's target alone.
func TestRemoveLeavesALinkedHome(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() {
		sh(t, `rm -rf /tmp/itu-victim /home/itu-hood`)
		cleanGrants(t)
	})
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	sh(t, `mkdir -p /tmp/itu-victim && echo keep > /tmp/itu-victim/keep && chown -R itu-hood /tmp/itu-victim
rm -rf /home/itu-hood && ln -s /tmp/itu-victim /home/itu-hood`)
	r, err := s.ReadRemoval(ctx, id, "itu-hood")
	if err != nil {
		t.Fatal(err)
	}
	if r.HomeFiles != -1 {
		t.Errorf("a linked home is counted as removable: %+v", r)
	}
	rp, _ := s.PlanRemove(ctx, id, "itu-hood", true)
	if _, err := s.Remove(ctx, id, "itu-hood", true, rp.Command); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(sh(t, `cat /tmp/itu-victim/keep`)); got != "keep" {
		t.Errorf("the link's target changed: %q", got)
	}
}

func TestRemoveRefusesTheLoginAndSystemAccounts(t *testing.T) {
	cleanGrants(t)
	s, id := service(t)
	ctx := context.Background()
	before := sh(t, others)
	if p, err := s.PlanRemove(ctx, id, "sudoer", false); err != nil {
		t.Fatal(err)
	} else if _, err := s.Remove(ctx, id, "sudoer", false, p.Command); err == nil || !strings.Contains(err.Error(), "logs in with") {
		t.Errorf("removed the login account: %v", err)
	}
	if _, err := s.ReadRemoval(ctx, id, "daemon"); err == nil || !strings.Contains(err.Error(), "system account") {
		t.Errorf("system account listed for removal: %v", err)
	}
	if after := sh(t, others); after != before {
		t.Errorf("changed:\n%s", lineDiff(before, after))
	}
}
