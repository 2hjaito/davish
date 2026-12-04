package nginx

import (
	"fmt"
	"testing"
)

// The rules of List, on a copy: a site in sites-available is on when
// sites-enabled links to it; anything else in sites-enabled is a site of
// its own; conf.d holds *.conf files that are always on.
func TestListSites(t *testing.T) {
	tr := newTree()
	if err := tr.add("/etc/nginx", tarOf(t,
		entry{name: "nginx/sites-available/shop", body: "server { server_name shop.test; }\nupstream app { server 127.0.0.1:3000; }\n"},
		entry{name: "nginx/sites-available/old", body: "server { server_name old.test; }\n"},
		entry{name: "nginx/sites-enabled/shop", link: "../sites-available/shop"},
		entry{name: "nginx/sites-enabled/direct", body: "server { server_name direct.test; }\n"},
		entry{name: "nginx/sites-enabled/elsewhere", link: "/srv/elsewhere.conf"},
		entry{name: "nginx/conf.d/api.conf", body: "server { server_name api.test; }\n"},
		entry{name: "nginx/conf.d/README", body: "not a site"},
	)); err != nil {
		t.Fatal(err)
	}

	got := listSites(tr)
	want := []string{
		"api.conf conf /etc/nginx/conf.d/api.conf on fixed",
		"direct site /etc/nginx/sites-enabled/direct on fixed",
		"elsewhere site /etc/nginx/sites-enabled/elsewhere on fixed unreadable",
		"old site /etc/nginx/sites-available/old off toggle",
		"shop site /etc/nginx/sites-available/shop on toggle",
	}
	if len(got) != len(want) {
		t.Fatalf("sites = %+v", got)
	}
	for i, s := range got {
		line := fmt.Sprintf("%s %s %s %s %s", s.Name, s.Kind, s.Path, onOff(s.Enabled), map[bool]string{true: "toggle", false: "fixed"}[s.Toggleable])
		if s.Error != "" {
			line += " " + s.Error
		}
		if line != want[i] {
			t.Errorf("site %d = %q, want %q", i, line, want[i])
		}
	}
	shop := got[4]
	if len(shop.Servers) != 1 || shop.Servers[0].Names[0] != "shop.test" || len(shop.Upstreams) != 1 || shop.Upstreams[0] != "app" {
		t.Errorf("shop = %+v", shop)
	}
	if got[2].Servers == nil || got[2].Upstreams == nil || got[2].Certs == nil {
		t.Errorf("an unreadable site has nil lists: %+v", got[2])
	}
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
