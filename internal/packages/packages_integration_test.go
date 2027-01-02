//go:build integration

package packages_test

import (
	"context"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/packages"
	"davish/internal/testsshd"
)

type discard struct{}

func (discard) Emit(string, any) {}

func TestInventoryMatchesDpkg(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := packages.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})), discard{})
	ctx := context.Background()

	inv, err := s.Inventory(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Manager != packages.Apt || len(inv.Installed) < 50 {
		t.Fatalf("manager %q with %d packages", inv.Manager, len(inv.Installed))
	}
	want := ""
	for _, l := range strings.Split(testsshd.Run(t, m, id, "dpkg -s nginx"), "\n") {
		if v, ok := strings.CutPrefix(l, "Version: "); ok {
			want = strings.TrimSpace(v)
		}
	}
	var got string
	for _, p := range inv.Installed {
		if p.Name == "nginx" {
			got = p.Version
		}
	}
	if got == "" || got != want {
		t.Errorf("nginx version = %q, dpkg -s says %q", got, want)
	}
	// The image drops apt's lists, so a fresh container never fetched them;
	// a container that ran "apt-get update" since (another test, a manual
	// check) has an age instead.
	fetched := testsshd.Run(t, m, id, "ls /var/lib/apt/lists/ | grep -c _InRelease || true") != "0"
	if (!fetched && inv.ListsAge != -1) || (fetched && inv.ListsAge < 0) {
		t.Errorf("listsAge = %d, lists fetched: %v", inv.ListsAge, fetched)
	}
	if err := s.CheckSecurity(ctx, id); err != nil {
		t.Error(err)
	}
}

func TestAppsFindsNginx(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := packages.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})), discard{})
	apps, err := s.Apps(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var nginx *packages.App
	for i := range apps {
		if apps[i].ID == "nginx" {
			nginx = &apps[i]
		}
	}
	want := strings.TrimPrefix(strings.Fields(testsshd.Run(t, m, id, "/usr/sbin/nginx -v 2>&1"))[2], "nginx/")
	if nginx == nil || nginx.Version != want || len(nginx.Configs) == 0 || nginx.Path != "/usr/sbin/nginx" {
		t.Errorf("nginx = %+v (nginx -v says %s); all: %+v", nginx, want, apps)
	}
}

func TestSetupWithoutSudo(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := packages.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})), discard{})

	// tester is in no sudo group and the image has no sudo at all.
	// certbot is a tool the image lacks (PostgreSQL is installed for M71).
	got, err := s.Setup(context.Background(), id, packages.ToolCertbot)
	if err != nil {
		t.Fatal(err)
	}
	want := "sudo apt-get update && sudo apt-get install certbot python3-certbot-nginx"
	if got.Manager != packages.Apt || got.Command != want || got.CanInstall || got.Relogin || got.Installed {
		t.Errorf("setup = %+v", got)
	}
	if mgr, root, err := s.DetectLogin(context.Background(), id); err != nil || mgr != packages.Apt || root {
		t.Errorf("login = %q, root %v, %v", mgr, root, err)
	}
	if got, err := s.Setup(context.Background(), id, packages.ToolNginx); err != nil || !got.Installed {
		t.Errorf("nginx setup = %+v, %v", got, err)
	}
}
