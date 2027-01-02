//go:build integration

package nginx_test

import (
	"context"
	"testing"

	"davish/internal/audit"
	"davish/internal/nginx"
	"davish/internal/testsshd"
)

// Apache, Caddy and OpenLiteSpeed are found by their folders and read file by file. The
// test server holds their configs (test/sshd/webservers) but not the
// servers, and the test only reads.
func TestApacheAndCaddyAreRead(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := nginx.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})), m, discard{})
	ctx := context.Background()

	kinds, err := s.Kinds(ctx, id)
	if err != nil || len(kinds) != 4 || kinds[0] != nginx.WebNginx || kinds[1] != nginx.WebApache || kinds[2] != nginx.WebCaddy || kinds[3] != nginx.WebLiteSpeed {
		t.Fatalf("Kinds = %v, %v", kinds, err)
	}

	ap, err := s.ListApache(ctx, id)
	if err != nil || len(ap) != 2 {
		t.Fatalf("ListApache = %+v, %v", ap, err)
	}
	if ap[0].Name != "off.conf" || ap[0].Enabled || ap[1].Name != "shop.conf" || !ap[1].Enabled || !ap[1].Toggleable {
		t.Errorf("apache sites = %+v", ap)
	}
	if srv := ap[1].Servers; len(srv) != 1 || srv[0].Names[0] != "shop.test" || srv[0].ProxyPass[0] != "http://127.0.0.1:3000/" {
		t.Errorf("shop = %+v", srv)
	}

	cd, err := s.ListCaddy(ctx, id)
	if err != nil || len(cd) != 2 {
		t.Fatalf("ListCaddy = %+v, %v", cd, err)
	}
	if cd[0].Path != nginx.Caddyfile || cd[0].Servers[0].Names[0] != "main.test" || cd[0].Servers[0].ProxyPass[0] != "127.0.0.1:8080" {
		t.Errorf("Caddyfile = %+v", cd[0])
	}
	if cd[1].Name != "sites/blog" || cd[1].Servers[0].Root != "/srv/blog" {
		t.Errorf("import = %+v", cd[1])
	}

	ls, err := s.ListLiteSpeed(ctx, id)
	if err != nil || len(ls) != 2 {
		t.Fatalf("ListLiteSpeed = %+v, %v", ls, err)
	}
	// idle has no config file on the server and no listener maps it.
	if ls[0].Name != "idle" || ls[0].Enabled || ls[0].Error != "unreadable" {
		t.Errorf("idle = %+v", ls[0])
	}
	if shop := ls[1]; shop.Name != "shop" || !shop.Enabled || shop.Path != "/usr/local/lsws/conf/vhosts/shop/vhconf.conf" ||
		shop.Servers[0].Names[1] != "www.shop.test" || shop.Servers[0].Root != "/srv/shop/html/" || shop.Servers[0].ProxyPass[0] != "127.0.0.1:3000" {
		t.Errorf("shop = %+v", shop)
	}
}
