//go:build integration

package users

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/nginx"
	"davish/internal/sudo"
	"davish/internal/svc"
	"davish/internal/testsshd"
)

func plainAs(t *testing.T, user string) (*Service, string) {
	t.Helper()
	m, id := testsshd.ConnectAs(t, user)
	s := New(nil)
	s.UsePlain(audit.NewRunner(audit.SSHSource(m), audit.New(discardLog{})))
	return s, id
}

func TestCapsOnRealServer(t *testing.T) {
	ctx := context.Background()
	s, id := plainAs(t, testsshd.User)
	c, err := s.ReadCaps(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Root || c.Sudo != SudoNone || !slices.Contains(c.Groups, "docker") {
		t.Errorf("tester: %+v", c)
	}
	s, id = plainAs(t, testsshd.Sudoer)
	if c, err = s.ReadCaps(ctx, id); err != nil || c.Sudo != SudoUnknown || !slices.Contains(c.Groups, "sudo") {
		t.Errorf("sudoer: %+v %v", c, err)
	}
}

// An account given one service by the Users app: sudo lists exactly that.
func TestCapsListGrantedCommands(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() { cleanGrants(t) })
	grantTree(t)
	root, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := root.PlanCreate(ctx, id, sp)
	if err := root.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	g := Grants{Services: []ServiceGrant{{Unit: "itu-dummy.service", Actions: []string{"restart"}}}}
	gp, err := root.PlanGrants(ctx, id, "itu-hood", g)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
		t.Fatal(err)
	}
	out := sh(t, `su -s /bin/sh itu-hood -c 'id -u; id -Gn; echo DAVISH_SUDO; LC_ALL=C sudo -n -l 2>&1; echo "DAVISH_RC $?"'`)
	c := ParseCaps(out)
	if c.Sudo != SudoSome || len(c.Commands) != 1 || c.Commands[0] != "/usr/bin/systemctl restart itu-dummy.service" {
		t.Errorf("granted: %+v\n%s", c, out)
	}
}

// The rule the Users app writes is usable from Davish itself: logged in as
// the account, the Services restart button (svc.Act through sudo.Keeper)
// runs, and stop, which was not granted, is refused.
func TestGrantedServiceWorksFromDavish(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() {
		sh(t, `rm -f /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)
		cleanGrants(t)
	})
	grantTree(t)
	root, id := service(t)
	ctx := context.Background()
	pub, err := os.ReadFile(filepath.Join(testsshd.Root(), "test", "sshd", "keys", "client_ed25519.pub"))
	if err != nil {
		t.Fatal(err)
	}
	sp := Spec{Name: "itu-hood", Key: strings.TrimSpace(string(pub))}
	p, _ := root.PlanCreate(ctx, id, sp)
	if err := root.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	g := Grants{Services: []ServiceGrant{{Unit: "itu-dummy.service", Actions: []string{"restart"}}}}
	gp, _ := root.PlanGrants(ctx, id, "itu-hood", g)
	if err := root.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
		t.Fatal(err)
	}
	sh(t, `echo 'AllowUsers itu-hood tester sudoer' > /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)

	m, hid := testsshd.ConnectAs(t, "itu-hood")
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discardLog{}))
	services := svc.New(run)
	services.UseRoot(sudo.New(run))
	before := strings.TrimSpace(sh(t, `systemctl show -p ActiveEnterTimestampMonotonic --value itu-dummy.service`))
	if err := services.Act(ctx, hid, "itu-dummy.service", "restart"); err != nil {
		t.Fatalf("granted restart from Davish: %v", err)
	}
	after := strings.TrimSpace(sh(t, `systemctl show -p ActiveEnterTimestampMonotonic --value itu-dummy.service`))
	if after == before {
		t.Error("the unit did not restart")
	}
	if err := services.Act(ctx, hid, "itu-dummy.service", "stop"); err == nil {
		t.Error("stop, not granted, ran")
	}
	if strings.TrimSpace(sh(t, `systemctl is-active itu-dummy.service || true`)) != "active" {
		t.Error("the unit is not active after a refused stop")
	}
}

// The nginx right is usable from Davish's Nginx window: logged in as an
// account granted only "test and reload nginx", Reload tests and reloads.
func TestGrantedNginxWorksFromDavish(t *testing.T) {
	cleanGrants(t)
	t.Cleanup(func() {
		sh(t, `rm -f /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)
		cleanGrants(t)
	})
	root, id := service(t)
	ctx := context.Background()
	pub, err := os.ReadFile(filepath.Join(testsshd.Root(), "test", "sshd", "keys", "client_ed25519.pub"))
	if err != nil {
		t.Fatal(err)
	}
	sp := Spec{Name: "itu-hood", Key: strings.TrimSpace(string(pub))}
	p, _ := root.PlanCreate(ctx, id, sp)
	if err := root.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	g := Grants{Nginx: true}
	gp, _ := root.PlanGrants(ctx, id, "itu-hood", g)
	if err := root.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
		t.Fatal(err)
	}
	sh(t, `echo 'AllowUsers itu-hood tester sudoer' > /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)

	m, hid := testsshd.ConnectAs(t, "itu-hood")
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discardLog{}))
	ng := nginx.New(run, m, nil)
	ng.UseRoot(sudo.New(run))
	r, err := ng.Reload(ctx, hid)
	if err != nil || !r.Reloaded || r.NeedsRoot {
		t.Fatalf("reload from Davish: %+v %v", r, err)
	}
	if strings.TrimSpace(sh(t, `systemctl is-active nginx`)) != "active" {
		t.Error("nginx is not active after the reload")
	}
	// A unit the account was not given stays refused.
	services := svc.New(run)
	services.UseRoot(sudo.New(run))
	if err := services.Act(ctx, hid, "nginx.service", "restart"); err == nil {
		t.Error("restart of nginx, not granted, ran")
	}
}
