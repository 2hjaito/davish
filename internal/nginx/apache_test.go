package nginx

import (
	"reflect"
	"testing"
)

func TestParseApache(t *testing.T) {
	src := `# A comment <VirtualHost *:1>
<VirtualHost *:80>
    ServerName shop.test
    ServerAlias www.shop.test "alt.shop.test"
    DocumentRoot /var/www/shop
    ProxyPass /api/ http://127.0.0.1:3000/ retry=0
    ProxyPass /static !
    <Location /admin>
        ProxyPass http://127.0.0.1:4000/
    </Location>
</VirtualHost>

<Proxy "balancer://app">
    BalancerMember http://10.0.0.1:8080
</Proxy>

<VirtualHost 192.0.2.1:443 [2001:db8::1]:443>
    ServerName shop.test
    SSLEngine on
    SSLCertificateFile \
        /etc/letsencrypt/live/shop.test/fullchain.pem
</VirtualHost>
DocumentRoot /outside/any/host
`
	p := ParseApache(src)
	want := []Server{
		{
			Names: []string{"shop.test", "www.shop.test", "alt.shop.test"}, Listen: []string{"*:80"},
			Root: "/var/www/shop", Certs: []string{}, ProxyPass: []string{"http://127.0.0.1:3000/", "http://127.0.0.1:4000/"}, Line: 2,
		},
		{
			Names: []string{"shop.test"}, Listen: []string{"192.0.2.1:443", "[2001:db8::1]:443"}, SSL: true,
			Certs: []string{"/etc/letsencrypt/live/shop.test/fullchain.pem"}, ProxyPass: []string{}, Line: 17,
		},
	}
	if !reflect.DeepEqual(p.Servers, want) {
		t.Errorf("servers =\n%+v\nwant\n%+v", p.Servers, want)
	}
	if !reflect.DeepEqual(p.Upstreams, []string{"app"}) {
		t.Errorf("upstreams = %v", p.Upstreams)
	}
}

func TestParseApacheEmpty(t *testing.T) {
	p := ParseApache("ServerRoot /etc/httpd\nProxyPass\n")
	if p.Servers == nil || p.Upstreams == nil || len(p.Servers) != 0 {
		t.Errorf("parsed = %+v", p)
	}
}

// Debian's layout reads like nginx's but nothing is toggleable from
// Davish; RHEL's has only always-on files.
func TestListApacheLayouts(t *testing.T) {
	tr := newTree()
	if err := tr.add("/etc/apache2", tarOf(t,
		entry{name: "apache2/sites-available/000-default.conf", body: "<VirtualHost *:80>\nServerName a.test\n</VirtualHost>\n"},
		entry{name: "apache2/sites-available/off.conf", body: "<VirtualHost *:80>\nServerName off.test\n</VirtualHost>\n"},
		entry{name: "apache2/sites-enabled/000-default.conf", link: "../sites-available/000-default.conf"},
	)); err != nil {
		t.Fatal(err)
	}
	got := listLayout(tr, layout{available: ApacheAvailable, enabled: ApacheEnabled, parse: ParseApache})
	if len(got) != 2 || !got[0].Enabled || got[1].Enabled || got[0].Toggleable || got[1].Toggleable {
		t.Fatalf("sites = %+v", got)
	}
	if got[0].Servers[0].Names[0] != "a.test" {
		t.Errorf("default = %+v", got[0])
	}

	rh := newTree()
	if err := rh.add("/etc/httpd", tarOf(t,
		entry{name: "httpd/conf.d/shop.conf", body: "<VirtualHost *:80>\nServerName shop.test\n</VirtualHost>\n"},
		entry{name: "httpd/conf.d/README", body: "not a site"},
		entry{name: "httpd/conf/httpd.conf", body: "Listen 80\n"},
	)); err != nil {
		t.Fatal(err)
	}
	got = listLayout(rh, layout{confDirs: []string{ApacheConfD}, files: []string{ApacheMain}, parse: ParseApache})
	if len(got) != 2 || got[0].Path != ApacheMain || got[1].Path != ApacheConfD+"/shop.conf" || !got[0].Enabled || got[1].Kind != KindConf {
		t.Fatalf("sites = %+v", got)
	}
}
