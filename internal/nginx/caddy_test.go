package nginx

import (
	"reflect"
	"testing"
)

func TestParseCaddy(t *testing.T) {
	src := `{
	email admin@example.com
}

(common) {
	encode gzip
	reverse_proxy snippet:1
}

# The shop
shop.test, www.shop.test {
	import common
	root * /var/www/shop
	file_server
	reverse_proxy /api/* 127.0.0.1:3000 127.0.0.1:3001
	handle_path /admin/* {
		reverse_proxy {
			to 127.0.0.1:4000
			lb_policy first
		}
	}
	header X-Note "{http.request.host}" # a placeholder, not a block
}

http://plain.test {
	respond "hi"
}

:8080 {
	reverse_proxy @api localhost:5000
}

own.test {
	tls /etc/ssl/own.pem /etc/ssl/own.key
}

import sites/*
`
	p := ParseCaddy(src)
	want := []Server{
		{Names: []string{"shop.test", "www.shop.test"}, Listen: []string{"shop.test", "www.shop.test"}, SSL: true, Root: "/var/www/shop",
			Certs: []string{}, ProxyPass: []string{"127.0.0.1:3000", "127.0.0.1:3001", "127.0.0.1:4000"}, Line: 11},
		{Names: []string{"plain.test"}, Listen: []string{"http://plain.test"}, Certs: []string{}, ProxyPass: []string{}, Line: 25},
		{Names: []string{}, Listen: []string{":8080"}, Certs: []string{}, ProxyPass: []string{"localhost:5000"}, Line: 29},
		{Names: []string{"own.test"}, Listen: []string{"own.test"}, SSL: true, Certs: []string{"/etc/ssl/own.pem"}, ProxyPass: []string{}, Line: 33},
	}
	if !reflect.DeepEqual(p.Servers, want) {
		t.Errorf("servers =\n%+v\nwant\n%+v", p.Servers, want)
	}
	if got := CaddyImports(src); !reflect.DeepEqual(got, []string{"sites/*"}) {
		t.Errorf("imports = %v", got)
	}
}

// The short form: the first line is the address and the file is one site.
func TestParseCaddyWithoutBraces(t *testing.T) {
	p := ParseCaddy("localhost:2015\n\nroot /srv\nreverse_proxy 127.0.0.1:9000\n")
	want := []Server{{Names: []string{"localhost"}, Listen: []string{"localhost:2015"}, SSL: true, Root: "/srv",
		Certs: []string{}, ProxyPass: []string{"127.0.0.1:9000"}, Line: 1}}
	if !reflect.DeepEqual(p.Servers, want) {
		t.Errorf("servers = %+v", p.Servers)
	}
	if e := ParseCaddy("# nothing\n\n"); e.Servers == nil || len(e.Servers) != 0 {
		t.Errorf("empty = %+v", e)
	}
}

func TestCaddyHost(t *testing.T) {
	for addr, want := range map[string]struct {
		host  string
		https bool
	}{
		"example.com":         {"example.com", true},
		"example.com:80":      {"example.com", false},
		"http://example.com":  {"example.com", false},
		"https://a.test:8443": {"a.test", true},
		":443":                {"", false},
		"[::1]:8080":          {"::1", true},
		"*.example.com/api/*": {"*.example.com", true},
	} {
		h, s := caddyHost(addr)
		if h != want.host || s != want.https {
			t.Errorf("caddyHost(%q) = %q %v, want %q %v", addr, h, s, want.host, want.https)
		}
	}
}
