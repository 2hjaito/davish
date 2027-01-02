//go:build integration

package nginx_test

import (
	"context"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/nginx"
	"davish/internal/testsshd"
)

type engine string

func (e engine) Bin(context.Context, string) string { return string(e) }

// A busybox container standing in for an nginx one (#370): conf.d is
// mounted from the server, nginx.conf lives only in the container, and a
// script named nginx answers -t and records the -s signal.
const nginxContainer = `set -e
d=/tmp/davish-nginx-c
rm -rf "$d" && mkdir -p "$d/conf.d"
printf 'server {\n  listen 80;\n  server_name app.test;\n}\n' > "$d/conf.d/app.conf"
printf '#!/bin/sh\ncase "$1" in\n-t) echo "nginx: the configuration file /etc/nginx/nginx.conf syntax is ok" >&2; echo "nginx: configuration file /etc/nginx/nginx.conf test is successful" >&2 ;;\n-s) echo "$2" > /tmp/signal ;;\nesac\n' > "$d/nginx"
chmod +x "$d/nginx"
docker rm -f davish-nginx >/dev/null 2>&1 || true
docker run -d --name davish-nginx -v "$d/conf.d:/etc/nginx/conf.d" -v "$d/nginx:/bin/nginx:ro" davish/busybox sleep 3600 >/dev/null
docker exec davish-nginx sh -c 'printf "events {}\nhttp {\n  server { server_name main.test; }\n}\n" > /etc/nginx/nginx.conf'`

func TestNginxInContainer(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	s := nginx.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})), m, discard{})
	s.UseEngine(engine("docker"))
	testsshd.Run(t, m, id, nginxContainer)
	t.Cleanup(func() {
		testsshd.Run(t, m, id, "docker rm -f davish-nginx >/dev/null; rm -rf /tmp/davish-nginx-c")
	})

	cfg, err := s.ContainerList(ctx, id, "davish-nginx")
	if err != nil {
		t.Fatal(err)
	}
	sites := map[string]nginx.Site{}
	for _, x := range cfg.Sites {
		sites[x.Name] = x
	}
	// docker cp reads through the mount; the file is edited on the server.
	app := sites["app.conf"]
	if app.HostPath != "/tmp/davish-nginx-c/conf.d/app.conf" || len(app.Servers) != 1 || app.Servers[0].Names[0] != "app.test" {
		t.Errorf("app.conf = %+v", app)
	}
	// Only in the container: shown read-only.
	main := sites["nginx.conf"]
	if main.HostPath != "" || len(main.Servers) != 1 || main.Servers[0].Names[0] != "main.test" {
		t.Errorf("nginx.conf = %+v", main)
	}

	text, err := s.ContainerFile(ctx, id, "davish-nginx", "/etc/nginx/nginx.conf")
	if err != nil || !strings.Contains(text, "main.test") {
		t.Errorf("file = %q, %v", text, err)
	}

	if r, err := s.ContainerTest(ctx, id, "davish-nginx"); err != nil || !r.OK {
		t.Errorf("test = %+v, %v", r, err)
	}

	r, err := s.ContainerReload(ctx, id, "davish-nginx", cfg.Reload)
	if err != nil || !r.Reloaded {
		t.Fatalf("reload = %+v, %v", r, err)
	}
	if got := testsshd.Run(t, m, id, "docker exec davish-nginx cat /tmp/signal"); got != "reload" {
		t.Errorf("signal = %q", got)
	}
}
