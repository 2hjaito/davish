//go:build integration

package nginx_test

import (
	"context"
	"strings"
	"testing"

	"davish/internal/nginx"
	"davish/internal/testsshd"
)

// Turning an Apache site off removes its link in sites-enabled and nothing
// else: the site's file, the other site and any other link stay (#296).
// The test and the reload then run for real, on Apache's 8081.
func TestApacheToggleTestReload(t *testing.T) {
	s, m, id := setup(t)
	ctx := context.Background()
	testsshd.Run(t, m, id, "ln -sf ../sites-available/off.conf /etc/apache2/sites-enabled/keep.conf")
	t.Cleanup(func() {
		testsshd.Run(t, m, id, "rm -f /etc/apache2/sites-enabled/keep.conf; ln -sf ../sites-available/shop.conf /etc/apache2/sites-enabled/shop.conf && systemctl reload apache2")
	})

	plan, err := s.WebPlanToggle(ctx, id, nginx.WebApache, "shop.conf", false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Command != "rm -- /etc/apache2/sites-enabled/shop.conf" {
		t.Errorf("plan = %+v", plan)
	}
	if err := s.WebToggle(ctx, id, nginx.WebApache, "shop.conf", false, plan.Command); err != nil {
		t.Fatal(err)
	}
	left := testsshd.Run(t, m, id, "ls /etc/apache2/sites-available /etc/apache2/sites-enabled")
	for _, want := range []string{"shop.conf", "off.conf", "keep.conf"} {
		if !strings.Contains(left, want) {
			t.Errorf("%s is gone:\n%s", want, left)
		}
	}
	if got := testsshd.Run(t, m, id, "test -e /etc/apache2/sites-enabled/shop.conf && echo there || echo gone"); got != "gone" {
		t.Errorf("link: %s", got)
	}
	if err := s.WebToggle(ctx, id, nginx.WebApache, "shop.conf", false, plan.Command); err == nil {
		t.Error("the same plan ran twice")
	}

	cmd, err := s.WebReloadCommand(ctx, id, nginx.WebApache)
	if err != nil || cmd != "apache2ctl -t && systemctl reload apache2" {
		t.Fatalf("command = %q, %v", cmd, err)
	}
	r, err := s.WebReload(ctx, id, nginx.WebApache, cmd)
	if err != nil || !r.Test.OK || !r.Reloaded {
		t.Fatalf("reload = %+v, %v", r, err)
	}

	plan, err = s.WebPlanToggle(ctx, id, nginx.WebApache, "shop.conf", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WebToggle(ctx, id, nginx.WebApache, "shop.conf", true, plan.Command); err != nil {
		t.Fatal(err)
	}
	if r, err := s.WebReload(ctx, id, nginx.WebApache, cmd); err != nil || !r.Reloaded {
		t.Fatalf("reload = %+v, %v", r, err)
	}
}

// A broken Apache config is reported with its file and line, and the
// reload does not happen.
func TestBrokenApacheIsNotReloaded(t *testing.T) {
	s, m, id := setup(t)
	ctx := context.Background()
	testsshd.Run(t, m, id, "printf '<VirtualHost *:8081>\\n  Bogus on\\n</VirtualHost>\\n' > /etc/apache2/sites-enabled/davish-broken.conf")
	t.Cleanup(func() { testsshd.Run(t, m, id, "rm -f /etc/apache2/sites-enabled/davish-broken.conf") })

	tr, err := s.WebTest(ctx, id, nginx.WebApache)
	if err != nil || tr.OK || len(tr.Issues) == 0 {
		t.Fatalf("test = %+v, %v", tr, err)
	}
	if is := tr.Issues[0]; is.File != "/etc/apache2/sites-enabled/davish-broken.conf" || is.Line != 2 {
		t.Errorf("issue = %+v", is)
	}
	cmd, _ := s.WebReloadCommand(ctx, id, nginx.WebApache)
	r, err := s.WebReload(ctx, id, nginx.WebApache, cmd)
	if err != nil || r.Reloaded || r.Test.OK {
		t.Fatalf("reload = %+v, %v", r, err)
	}
	if active := testsshd.Run(t, m, id, "systemctl is-active apache2"); active != "active" {
		t.Errorf("apache2 is %s", active)
	}
}

// Caddy has no sites to turn on or off; its Caddyfile is tested and
// reloaded.
func TestCaddyTestReload(t *testing.T) {
	s, _, id := setup(t)
	ctx := context.Background()
	if _, err := s.WebPlanToggle(ctx, id, nginx.WebCaddy, "Caddyfile", false); err == nil {
		t.Error("Caddy got a toggle plan")
	}
	tr, err := s.WebTest(ctx, id, nginx.WebCaddy)
	if err != nil || !tr.OK {
		t.Fatalf("test = %+v, %v", tr, err)
	}
	cmd, err := s.WebReloadCommand(ctx, id, nginx.WebCaddy)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := s.WebReload(ctx, id, nginx.WebCaddy, cmd); err != nil || !r.Reloaded {
		t.Fatalf("reload = %+v, %v", r, err)
	}
	if _, err := s.WebReload(ctx, id, nginx.WebCaddy, cmd+" ; reboot"); err == nil {
		t.Error("a changed command ran")
	}
}
