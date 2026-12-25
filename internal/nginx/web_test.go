package nginx

import (
	"reflect"
	"testing"

	"davish/internal/audit"
)

func TestParseApacheTest(t *testing.T) {
	ok := parseApacheTest("AH00558: apache2: Could not reliably determine the server's fully qualified domain name, using 172.17.0.2. Set the 'ServerName' directive globally to suppress this message\nSyntax OK", 0)
	if !ok.OK || ok.NeedsRoot || len(ok.Issues) != 1 || ok.Issues[0].Level != "warn" {
		t.Errorf("ok = %+v", ok)
	}

	bad := parseApacheTest("AH00526: Syntax error on line 3 of /etc/apache2/sites-enabled/shop.conf:\nInvalid command 'Bogus', perhaps misspelled or defined by a module not included in the server configuration\nAction '-t' failed.\nThe Apache error log may have more information.", 1)
	want := Issue{Level: "error", Message: "Invalid command 'Bogus', perhaps misspelled or defined by a module not included in the server configuration", File: "/etc/apache2/sites-enabled/shop.conf", Line: 3}
	if bad.OK || bad.NeedsRoot || len(bad.Issues) < 1 || !reflect.DeepEqual(bad.Issues[0], want) {
		t.Errorf("bad = %+v", bad)
	}

	root := parseApacheTest("AH00526: Syntax error on line 5 of /etc/apache2/sites-enabled/tls.conf:\nSSLCertificateKeyFile: file '/etc/ssl/private/k.pem' does not exist or is empty: Permission denied\nAction '-t' failed.", 1)
	if !root.NeedsRoot {
		t.Errorf("root = %+v", root)
	}
}

func TestParseCaddyTest(t *testing.T) {
	ok := parseCaddyTest(`{"level":"info","msg":"using config from file"}`+"\nValid configuration", 0)
	if !ok.OK || len(ok.Issues) != 0 {
		t.Errorf("ok = %+v", ok)
	}
	bad := parseCaddyTest(`{"level":"info","msg":"using config from file"}`+"\nError: adapting config using caddyfile: /etc/caddy/Caddyfile:4: unrecognized directive: bogus", 1)
	if bad.OK || bad.NeedsRoot || len(bad.Issues) != 1 || bad.Issues[0].File != "/etc/caddy/Caddyfile" || bad.Issues[0].Line != 4 {
		t.Errorf("bad = %+v", bad)
	}
	root := parseCaddyTest("Error: loading new config: open /var/lib/caddy/.local/share/caddy/locks: permission denied", 1)
	if !root.NeedsRoot {
		t.Errorf("root = %+v", root)
	}
}

func TestWebReloadLine(t *testing.T) {
	if got := apacheDebianWeb.reloadLine(); got != "apache2ctl -t && systemctl reload apache2" {
		t.Errorf("apache = %q", got)
	}
	if got := caddyWeb.reloadLine(); got != "caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile && systemctl reload caddy" {
		t.Errorf("caddy = %q", got)
	}
	if got := apacheRHELWeb.reloadSudo(); got != "sudo apachectl -t && sudo systemctl reload httpd" {
		t.Errorf("sudo = %q", got)
	}
}

func TestWebReadReload(t *testing.T) {
	w := apacheDebianWeb
	r, err := w.readReload(audit.Result{Stderr: []byte("Syntax OK\n"), Exit: 0})
	if err != nil || !r.Reloaded {
		t.Errorf("ok = %+v %v", r, err)
	}
	r, err = w.readReload(audit.Result{Stderr: []byte("Syntax OK\nFailed to reload apache2.service: Interactive authentication required."), Exit: 1})
	if err != nil || r.Reloaded || !r.NeedsRoot || !r.Test.OK {
		t.Errorf("auth = %+v %v", r, err)
	}
	r, err = w.readReload(audit.Result{Stderr: []byte("AH00526: Syntax error on line 1 of /x.conf:\nBad\nAction '-t' failed."), Exit: 1})
	if err != nil || r.Reloaded || r.Test.OK || len(r.Test.Issues) == 0 {
		t.Errorf("bad = %+v %v", r, err)
	}
	if _, err := w.readReload(audit.Result{Exit: 127}); codeOf(err) != "CMD_MISSING" {
		t.Errorf("missing = %v", err)
	}
}
