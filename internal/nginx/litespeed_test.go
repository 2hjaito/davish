package nginx

import (
	"errors"
	"reflect"
	"testing"
)

// As OpenLiteSpeed writes it, with a second virtual host no listener maps.
const liteMain = `serverName
user                      nobody
# virtualhost commented {
virtualhost shop {
  vhRoot                  /home/shop.test
  configFile              $SERVER_ROOT/conf/vhosts/$VH_NAME/vhost.conf
  allowSymbolLink         1
}

virtualhost Example {
  vhRoot                  $SERVER_ROOT/Example/
  configFile              $SERVER_ROOT/conf/vhosts/$VH_NAME/vhconf.conf
}

virtualhost inline {
  vhRoot                  /srv/inline
}

listener Default {
  address                 *:80
  secure                  0
  map                     shop shop.test, www.shop.test
  map                     inline *
}

listener SSL {
  address                 *:443
  secure                  1
  keyFile                 $SERVER_ROOT/admin/conf/webadmin.key
  certFile                $SERVER_ROOT/admin/conf/webadmin.crt
  map                     shop shop.test
}

module cache {
  param <<<END_param
enableCache 0
END_param
}
`

func TestParseLiteMain(t *testing.T) {
	m := ParseLiteMain(liteMain)
	want := []LiteVhost{
		{Name: "shop", Root: "/home/shop.test", Config: "/usr/local/lsws/conf/vhosts/shop/vhost.conf", Line: 4},
		{Name: "Example", Root: "/usr/local/lsws/Example/", Config: "/usr/local/lsws/conf/vhosts/Example/vhconf.conf", Line: 10},
		{Name: "inline", Root: "/srv/inline", Line: 15},
	}
	if !reflect.DeepEqual(m.Vhosts, want) {
		t.Fatalf("vhosts = %+v", m.Vhosts)
	}
	shop := m.Maps["shop"]
	if shop == nil || !reflect.DeepEqual(shop.Domains, []string{"shop.test", "www.shop.test"}) ||
		!reflect.DeepEqual(shop.Listen, []string{"*:80", "*:443"}) || !shop.SSL ||
		!reflect.DeepEqual(shop.Certs, []string{"/usr/local/lsws/admin/conf/webadmin.crt"}) {
		t.Errorf("shop map = %+v", shop)
	}
	if m.Maps["Example"] != nil {
		t.Errorf("Example is mapped by no listener: %+v", m.Maps["Example"])
	}
	// "*" catches every domain: no name to show.
	if in := m.Maps["inline"]; in == nil || len(in.Domains) != 0 || in.SSL {
		t.Errorf("inline map = %+v", in)
	}
}

// As CyberPanel writes a site, with a proxy and a PHP app beside it.
const liteVhost = `docRoot                   $VH_ROOT/public_html
vhDomain                  $VH_NAME

extprocessor shop-php {
  type                    lsapi
  address                 UDS://tmp/lshttpd/shop.sock
}

extprocessor node {
  type                    proxy
  address                 127.0.0.1:3000
}

context / {
  type                    proxy
  handler                 node
}

vhssl  {
  keyFile                 /etc/letsencrypt/live/shop.test/privkey.pem
  certFile                /etc/letsencrypt/live/shop.test/fullchain.pem
}
`

func TestParseLiteVhost(t *testing.T) {
	got := ParseLiteVhost(liteVhost)
	want := LiteVhostConf{
		DocRoot: "$VH_ROOT/public_html",
		Certs:   []string{"/etc/letsencrypt/live/shop.test/fullchain.pem"},
		Proxies: []string{"127.0.0.1:3000"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestLiteSites(t *testing.T) {
	fsys := memFS{files: map[string]string{
		"/usr/local/lsws/conf/vhosts/shop/vhost.conf": liteVhost,
	}}
	sites := liteSites(fsys, ParseLiteMain(liteMain))
	if len(sites) != 3 {
		t.Fatalf("sites = %+v", sites)
	}
	byName := map[string]Site{}
	for _, s := range sites {
		byName[s.Name] = s
	}

	shop := byName["shop"]
	srv := shop.Servers[0]
	if !shop.Enabled || shop.Error != "" || srv.Root != "/home/shop.test/public_html" ||
		!reflect.DeepEqual(srv.ProxyPass, []string{"127.0.0.1:3000"}) || !srv.SSL ||
		// Its own certificate, not the listener's.
		!reflect.DeepEqual(srv.Certs, []string{"/etc/letsencrypt/live/shop.test/fullchain.pem"}) {
		t.Errorf("shop = %+v", shop)
	}

	ex := byName["Example"]
	if ex.Enabled || ex.Error != "unreadable" || ex.Path != "/usr/local/lsws/conf/vhosts/Example/vhconf.conf" {
		t.Errorf("Example = %+v", ex)
	}

	in := byName["inline"]
	if !in.Enabled || in.Path != LiteSpeedConfig || in.Servers[0].Line != 15 || in.Servers[0].Root != "/srv/inline" {
		t.Errorf("inline = %+v", in)
	}
}

func TestLiteVars(t *testing.T) {
	for _, c := range []struct{ in, name, root, want string }{
		{"$SERVER_ROOT/conf/vhosts/$VH_NAME/vhconf.conf", "a", "", "/usr/local/lsws/conf/vhosts/a/vhconf.conf"},
		{"$VH_ROOT/html/", "a", "/home/a/", "/home/a/html/"},
		{"$VH_ROOT/html", "a", "", "$VH_ROOT/html"},
	} {
		if got := liteVars(c.in, c.name, c.root); got != c.want {
			t.Errorf("liteVars(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// memFS holds files by path; it has no folders or links.
type memFS struct{ files map[string]string }

func (memFS) names(string) []string           { return nil }
func (memFS) isLink(string) (bool, error)     { return false, nil }
func (memFS) readLink(string) (string, error) { return "", nil }
func (f memFS) read(p string) (string, error) {
	if text, ok := f.files[p]; ok {
		return text, nil
	}
	return "", errNotFound
}

var errNotFound = errors.New("not found")
