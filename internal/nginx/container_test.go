package nginx

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

const dockerInspect = `[{
  "Id": "4f1c",
  "Name": "/web",
  "State": {"Status": "running", "Running": true},
  "Config": {"Image": "nginx:1.27-alpine"},
  "Mounts": [
    {"Type": "bind", "Source": "/srv/web/conf.d", "Destination": "/etc/nginx/conf.d", "Mode": "", "RW": true},
    {"Type": "bind", "Source": "/srv/web/nginx.conf", "Destination": "/etc/nginx/nginx.conf", "Mode": "ro", "RW": false},
    {"Type": "volume", "Name": "certs", "Source": "/var/lib/docker/volumes/certs/_data", "Destination": "/etc/letsencrypt", "RW": true},
    {"Type": "tmpfs", "Source": "", "Destination": "/var/cache/nginx"}
  ]
}]`

// Podman names the container without the slash.
const podmanInspect = `[{"Name": "web", "State": {"Running": false}, "Config": {"Image": "docker.io/library/nginx:latest"},
  "Mounts": [{"Type": "bind", "Source": "/home/me/site", "Destination": "/etc/nginx/conf.d", "RW": true}]}]`

func TestParseContainer(t *testing.T) {
	c, err := parseContainer([]byte(dockerInspect))
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "web" || c.Image != "nginx:1.27-alpine" || !c.Running || len(c.Mounts) != 4 {
		t.Errorf("docker = %+v", c)
	}
	if m := c.Mounts[2]; m.Type != "volume" || m.Source != "/var/lib/docker/volumes/certs/_data" || m.Destination != "/etc/letsencrypt" {
		t.Errorf("volume = %+v", m)
	}

	c, err = parseContainer([]byte(podmanInspect))
	if err != nil || c.Name != "web" || c.Running || c.Mounts[0].Source != "/home/me/site" {
		t.Errorf("podman = %+v, %v", c, err)
	}

	for _, bad := range []string{"", "[]", "not json", `[{"Name":"a"},{"Name":"b"}]`} {
		if _, err := parseContainer([]byte(bad)); err == nil {
			t.Errorf("parsed %q", bad)
		}
	}
}

func TestOnServer(t *testing.T) {
	c, _ := parseContainer([]byte(dockerInspect))
	nested := append(c.Mounts, mount{Type: "bind", Source: "/srv/all", Destination: "/etc/nginx"})
	for _, tc := range []struct {
		p, host string
		file    bool
	}{
		{p: "/etc/nginx/conf.d/app.conf", host: "/srv/web/conf.d/app.conf"},
		{p: "/etc/nginx/conf.d/sub/x.conf", host: "/srv/web/conf.d/sub/x.conf"},
		{p: "/etc/nginx/nginx.conf", host: "/srv/web/nginx.conf", file: true},
		{p: "/etc/letsencrypt/live/a/fullchain.pem", host: "/var/lib/docker/volumes/certs/_data/live/a/fullchain.pem"},
		{p: "/etc/nginx/conf.dx/a.conf"},
		{p: "/etc/nginx/sites-available/a"},
		{p: "/var/cache/nginx/x"},
	} {
		host, file, ok := onServer(c.Mounts, tc.p)
		if host != tc.host || file != tc.file || ok != (tc.host != "") {
			t.Errorf("onServer(%s) = %q, %v, %v", tc.p, host, file, ok)
		}
	}
	// The mount closest to the file wins.
	if host, _, _ := onServer(nested, "/etc/nginx/conf.d/a.conf"); host != "/srv/web/conf.d/a.conf" {
		t.Errorf("nested conf.d = %s", host)
	}
	if host, _, _ := onServer(nested, "/etc/nginx/mime.types"); host != "/srv/all/mime.types" {
		t.Errorf("nested mime.types = %s", host)
	}
}

func TestManagedImage(t *testing.T) {
	for image, want := range map[string]bool{
		"jc21/nginx-proxy-manager:latest":            true,
		"docker.io/jc21/nginx-proxy-manager:2.11.3":  true,
		"jc21/nginx-proxy-manager@sha256:0123abcdef": true,
		"localhost:5000/nginx-proxy-manager:1":       true,
		"nginx:latest":                               false,
		"nginxinc/nginx-unprivileged:stable":         false,
		"me/my-nginx-proxy-manager":                  false,
	} {
		if got := managedImage(image); got != want {
			t.Errorf("managedImage(%s) = %v", image, got)
		}
	}
}

func etcTree(t *testing.T, entries ...entry) *tree {
	t.Helper()
	tr := newTree()
	if err := tr.add("/etc/nginx", tarOf(t, entries...)); err != nil {
		t.Fatal(err)
	}
	return tr
}

func byName(sites []Site) map[string]Site {
	m := map[string]Site{}
	for _, s := range sites {
		m[s.Name] = s
	}
	return m
}

// The official image: sites in conf.d, here mounted from the server.
func TestContainerSites(t *testing.T) {
	c, _ := parseContainer([]byte(dockerInspect))
	etc := etcTree(t,
		entry{name: "nginx/nginx.conf", body: "events {}\nhttp { include /etc/nginx/conf.d/*.conf; }\n"},
		entry{name: "nginx/conf.d/app.conf", body: "server { server_name app.test; }\n"},
		entry{name: "nginx/conf.d/default.conf", body: "server { listen 80; }\n"},
	)
	sites := byName(containerSites(etc, nil, c))
	if len(sites) != 2 {
		t.Fatalf("sites = %+v", sites)
	}
	app := sites["app.conf"]
	if app.Path != "/etc/nginx/conf.d/app.conf" || app.HostPath != "/srv/web/conf.d/app.conf" || app.FileMount || !app.Enabled || app.Toggleable {
		t.Errorf("app.conf = %+v", app)
	}
}

// Server blocks written straight into nginx.conf, a common way to set up
// a container; also a Debian-style layout inside the image, where sites
// are never toggled since the links live in the container.
func TestContainerSitesMainFileAndLinks(t *testing.T) {
	c := container{Name: "web", Image: "nginx", Mounts: []mount{
		{Type: "bind", Source: "/srv/nginx.conf", Destination: "/etc/nginx/nginx.conf"},
		{Type: "bind", Source: "/srv/custom", Destination: "/etc/nginx/custom"},
	}}
	etc := etcTree(t,
		entry{name: "nginx/nginx.conf", body: "events {}\nhttp {\n  server { server_name main.test; }\n}\n"},
		entry{name: "nginx/sites-available/a", body: "server { server_name a.test; }\n"},
		entry{name: "nginx/sites-available/off", body: "server { server_name off.test; }\n"},
		entry{name: "nginx/sites-enabled/a", link: "../sites-available/a"},
		entry{name: "nginx/sites-enabled/b", link: "/etc/nginx/custom/b.conf"},
		entry{name: "nginx/custom/b.conf", body: "server { server_name b.test; }\n"},
	)
	sites := byName(containerSites(etc, nil, c))

	main := sites["nginx.conf"]
	if main.Path != "/etc/nginx/nginx.conf" || main.Kind != KindConf || !main.Enabled || main.HostPath != "/srv/nginx.conf" || !main.FileMount {
		t.Errorf("nginx.conf = %+v", main)
	}
	if a := sites["a"]; !a.Enabled || a.Toggleable || a.HostPath != "" {
		t.Errorf("a = %+v", a)
	}
	if off := sites["off"]; off.Enabled || off.Toggleable {
		t.Errorf("off = %+v", off)
	}
	// Edited where the link ends, not through a link that points into the
	// container's own tree.
	if b := sites["b"]; b.Path != "/etc/nginx/sites-enabled/b" || b.HostPath != "/srv/custom/b.conf" || len(b.Servers) != 1 {
		t.Errorf("b = %+v", b)
	}
}

// nginx-proxy-manager keeps its hosts under /data/nginx and rewrites them
// from its database: listed, never offered for editing.
func TestContainerSitesManaged(t *testing.T) {
	c := container{Name: "npm", Image: "jc21/nginx-proxy-manager:latest", Mounts: []mount{
		{Type: "bind", Source: "/srv/npm/data", Destination: "/data"},
	}}
	etc := etcTree(t,
		entry{name: "nginx/conf.d/default.conf", body: "server { listen 80 default; }\n"},
		entry{name: "nginx/conf.d/include/", dir: true},
		entry{name: "nginx/conf.d/include/ssl.conf", body: "ssl_protocols TLSv1.2;\n"},
	)
	data := newTree()
	if err := data.add("/data/nginx", tarOf(t,
		entry{name: "nginx/proxy_host/1.conf", body: "server { server_name app.example.com; }\n"},
		entry{name: "nginx/proxy_host/2.conf.err", body: "server {"},
		entry{name: "nginx/redirection_host/1.conf", body: "server { server_name old.example.com; }\n"},
		entry{name: "nginx/dead_host/", dir: true},
		entry{name: "nginx/stream/3.conf", body: "server { listen 5432; proxy_pass db:5432; }\n"},
		entry{name: "nginx/custom/http_top.conf", body: "# mine\n"},
	)); err != nil {
		t.Fatal(err)
	}
	got := containerSites(etc, data, c)
	var names []string
	for _, s := range got {
		names = append(names, s.Name)
		if s.HostPath != "" || s.Toggleable || !s.Enabled || s.Kind != KindConf {
			t.Errorf("%s = %+v", s.Name, s)
		}
	}
	if strings.Join(names, " ") != "default.conf proxy_host/1.conf redirection_host/1.conf stream/3.conf" {
		t.Errorf("names = %v", names)
	}
	if p := byName(got)["proxy_host/1.conf"]; p.Path != "/data/nginx/proxy_host/1.conf" || p.Servers[0].Names[0] != "app.example.com" {
		t.Errorf("proxy_host/1.conf = %+v", p)
	}
}

// fakeRun answers the command lines it knows and records them all.
type fakeRun struct {
	t   *testing.T
	out map[string]audit.Result
	ran []string
}

func (f *fakeRun) Run(ctx context.Context, serverID, app string, cmd shellx.Command) (audit.Result, error) {
	return f.RunLine(ctx, serverID, app, cmd.String())
}

func (f *fakeRun) RunLine(_ context.Context, _, _, line string) (audit.Result, error) {
	f.ran = append(f.ran, line)
	if r, ok := f.out[line]; ok {
		return r, nil
	}
	f.t.Errorf("unexpected command: %s", line)
	return audit.Result{Exit: 1}, nil
}

// fakeRoot runs lines as root: from out, or with err.
type fakeRoot struct {
	out map[string]audit.Result
	err error
	ran []string
}

func (f *fakeRoot) Run(_ context.Context, _, _, line string, _ []byte) (audit.Result, error) {
	f.ran = append(f.ran, line)
	if f.err != nil {
		return audit.Result{}, f.err
	}
	return f.out[line], nil
}

type noConns struct{}

func (noConns) SFTP(string) (*sftp.Client, error) {
	return nil, apperr.New(apperr.ConnNotConnected, "not connected")
}

type engine string

func (e engine) Bin(context.Context, string) string { return string(e) }

type discard struct{}

func (discard) Emit(string, any) {}

func newFake(t *testing.T, bin string, out map[string]audit.Result) (*Service, *fakeRun) {
	run := &fakeRun{t: t, out: out}
	s := New(run, noConns{}, discard{})
	s.UseEngine(engine(bin))
	return s, run
}

func ok(stdout []byte) audit.Result { return audit.Result{Stdout: stdout} }

func failed(stderr string) audit.Result { return audit.Result{Exit: 1, Stderr: []byte(stderr)} }

const denied = "permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock: Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.47/containers/web/json\": dial unix /var/run/docker.sock: connect: permission denied"

func TestContainerList(t *testing.T) {
	expires := time.Now().Add(60 * 24 * time.Hour).Truncate(time.Second)
	etc := tarOf(t,
		entry{name: "nginx/nginx.conf", body: "events {}\n"},
		entry{name: "nginx/conf.d/app.conf", body: "server {\n  listen 443 ssl;\n  server_name app.test;\n" +
			"  ssl_certificate /etc/nginx/ssl/app.pem;\n  ssl_certificate /etc/letsencrypt/live/app/fullchain.pem;\n" +
			"  ssl_certificate /opt/elsewhere.pem;\n}\n"},
		entry{name: "nginx/ssl/app.pem", body: string(selfSigned(t, expires))},
	)
	s, run := newFake(t, "docker", map[string]audit.Result{
		"docker inspect --type container web": ok([]byte(dockerInspect)),
		"docker cp web:/etc/nginx -":          ok(etc),
	})
	cfg, err := s.ContainerList(context.Background(), "s1", "web")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Container != "web" || cfg.Image != "nginx:1.27-alpine" || cfg.Managed {
		t.Errorf("config = %+v", cfg)
	}
	if cfg.Test != "docker exec web nginx -t" || cfg.Reload != "docker exec web nginx -t && docker exec web nginx -s reload" {
		t.Errorf("commands = %q, %q", cfg.Test, cfg.Reload)
	}
	if len(cfg.Sites) != 1 || cfg.Sites[0].HostPath != "/srv/web/conf.d/app.conf" {
		t.Fatalf("sites = %+v", cfg.Sites)
	}
	certs := cfg.Sites[0].Certs
	if len(certs) != 3 {
		t.Fatalf("certs = %+v", certs)
	}
	// In the copy: read. On the server: read there, which fails here as
	// the fake has no SFTP. Neither: unreadable.
	if certs[0].Path != "/etc/nginx/ssl/app.pem" || certs[0].NotAfter != expires.Unix() || certs[0].Error != "" {
		t.Errorf("copied cert = %+v", certs[0])
	}
	if certs[1].Error != "unreadable" || certs[2].Error != "unreadable" {
		t.Errorf("other certs = %+v", certs[1:])
	}
	if len(run.ran) != 2 {
		t.Errorf("ran %v", run.ran)
	}
}

func TestContainerListPodman(t *testing.T) {
	s, _ := newFake(t, "podman", map[string]audit.Result{
		"podman inspect --type container web": ok([]byte(podmanInspect)),
		"podman cp web:/etc/nginx -":          ok(tarOf(t, entry{name: "nginx/conf.d/a.conf", body: "server {}"})),
	})
	cfg, err := s.ContainerList(context.Background(), "s1", "web")
	if err != nil || cfg.Test != "podman exec web nginx -t" || len(cfg.Sites) != 1 || cfg.Sites[0].HostPath != "/home/me/site/a.conf" {
		t.Errorf("config = %+v, %v", cfg, err)
	}
}

func TestContainerListManaged(t *testing.T) {
	inspect := `[{"Name": "/npm", "State": {"Running": true}, "Config": {"Image": "jc21/nginx-proxy-manager:latest"}, "Mounts": []}]`
	data := tarOf(t, entry{name: "nginx/proxy_host/1.conf", body: "server { server_name a.test; }"})
	s, run := newFake(t, "docker", map[string]audit.Result{
		"docker inspect --type container npm": ok([]byte(inspect)),
		"docker cp npm:/etc/nginx -":          ok(tarOf(t, entry{name: "nginx/nginx.conf", body: "events {}"})),
		"docker cp npm:/data/nginx -":         ok(data),
	})
	cfg, err := s.ContainerList(context.Background(), "s1", "npm")
	if err != nil || !cfg.Managed || len(cfg.Sites) != 1 || cfg.Sites[0].Name != "proxy_host/1.conf" {
		t.Errorf("config = %+v, %v", cfg, err)
	}

	// No /data/nginx yet: the hosts are simply not there.
	run.out["docker cp npm:/data/nginx -"] = failed("Error response from daemon: Could not find the file /data/nginx in container npm")
	if cfg, err = s.ContainerList(context.Background(), "s1", "npm"); err != nil || len(cfg.Sites) != 0 {
		t.Errorf("without /data/nginx = %+v, %v", cfg, err)
	}
}

func TestContainerListErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := New(&fakeRun{t: t}, noConns{}, discard{}).ContainerList(ctx, "s1", "-rf"); codeOf(err) != apperr.InvalidInput {
		t.Errorf("bad name = %v", err)
	}

	s, _ := newFake(t, "docker", map[string]audit.Result{
		"docker inspect --type container web": failed("Error: No such container: web"),
	})
	if _, err := s.ContainerList(ctx, "s1", "web"); codeOf(err) != apperr.NotFound {
		t.Errorf("gone = %v", err)
	}

	s, _ = newFake(t, "docker", map[string]audit.Result{
		"docker inspect --type container web": ok([]byte(dockerInspect)),
		"docker cp web:/etc/nginx -":          failed("Error response from daemon: Could not find the file /etc/nginx in container web"),
	})
	if _, err := s.ContainerList(ctx, "s1", "web"); codeOf(err) != apperr.NotFound {
		t.Errorf("no /etc/nginx = %v", err)
	}

	s, _ = newFake(t, "docker", map[string]audit.Result{
		"docker inspect --type container web": failed("Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?"),
	})
	if _, err := s.ContainerList(ctx, "s1", "web"); codeOf(err) != apperr.DockerDown {
		t.Errorf("daemon down = %v", err)
	}
}

// Outside the docker group, each command runs again as root, as in the
// Docker app; sudo's own answer reaches the UI.
func TestContainerListThroughSudo(t *testing.T) {
	ctx := context.Background()
	out := map[string]audit.Result{
		"docker inspect --type container web": failed(denied),
		"docker cp web:/etc/nginx -":          failed(denied),
	}
	s, _ := newFake(t, "docker", out)
	root := &fakeRoot{out: map[string]audit.Result{
		"docker inspect --type container web": ok([]byte(dockerInspect)),
		"docker cp web:/etc/nginx -":          ok(tarOf(t, entry{name: "nginx/conf.d/a.conf", body: "server {}"})),
	}}
	s.UseRoot(root)
	if cfg, err := s.ContainerList(ctx, "s1", "web"); err != nil || len(cfg.Sites) != 1 || len(root.ran) != 2 {
		t.Errorf("through sudo = %+v, %v, root ran %v", cfg, err, root.ran)
	}

	s, _ = newFake(t, "docker", out)
	s.UseRoot(&fakeRoot{err: apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")})
	if _, err := s.ContainerList(ctx, "s1", "web"); codeOf(err) != apperr.SudoPasswordRequired {
		t.Errorf("password = %v", err)
	}

	s, _ = newFake(t, "docker", out)
	if _, err := s.ContainerList(ctx, "s1", "web"); codeOf(err) != apperr.CmdNeedsRoot {
		t.Errorf("no sudo = %v", err)
	}
}

func TestContainerFile(t *testing.T) {
	ctx := context.Background()
	s, _ := newFake(t, "docker", map[string]audit.Result{
		"docker cp web:/etc/nginx/nginx.conf -": ok(tarOf(t, entry{name: "nginx.conf", body: "events {}\n"})),
		"docker cp web:/etc/nginx/gone.conf -":  failed("Error response from daemon: Could not find the file /etc/nginx/gone.conf in container web"),
	})
	if text, err := s.ContainerFile(ctx, "s1", "web", "/etc/nginx/nginx.conf"); err != nil || text != "events {}\n" {
		t.Errorf("file = %q, %v", text, err)
	}
	if _, err := s.ContainerFile(ctx, "s1", "web", "/etc/nginx/gone.conf"); codeOf(err) != apperr.NotFound {
		t.Errorf("gone = %v", err)
	}
	for _, p := range []string{"etc/nginx/nginx.conf", "/etc/nginx/../shadow", "/etc/nginx/a\nb", "/", ""} {
		if _, err := s.ContainerFile(ctx, "s1", "web", p); codeOf(err) != apperr.InvalidInput {
			t.Errorf("ContainerFile(%q) = %v", p, err)
		}
	}
}

const testFailed = "nginx: [emerg] unknown directive \"servr\" in /etc/nginx/conf.d/app.conf:3\n" +
	"nginx: configuration file /etc/nginx/nginx.conf test failed\n"

const testPassed = "nginx: the configuration file /etc/nginx/nginx.conf syntax is ok\n" +
	"nginx: configuration file /etc/nginx/nginx.conf test is successful\n"

func TestContainerTest(t *testing.T) {
	ctx := context.Background()
	out := map[string]audit.Result{
		"docker inspect --type container web": ok([]byte(dockerInspect)),
		"docker exec web nginx -t":            {Exit: 1, Stderr: []byte(testFailed)},
	}
	s, _ := newFake(t, "docker", out)
	r, err := s.ContainerTest(ctx, "s1", "web")
	if err != nil {
		t.Fatal(err)
	}
	if r.OK || len(r.Issues) != 1 {
		t.Fatalf("result = %+v", r)
	}
	// Opened where the user can change it.
	if is := r.Issues[0]; is.File != "/etc/nginx/conf.d/app.conf" || is.Line != 3 || is.HostPath != "/srv/web/conf.d/app.conf" {
		t.Errorf("issue = %+v", is)
	}

	out["docker exec web nginx -t"] = audit.Result{Stderr: []byte(testPassed)}
	if r, err = s.ContainerTest(ctx, "s1", "web"); err != nil || !r.OK || len(r.Issues) != 0 {
		t.Errorf("passed = %+v, %v", r, err)
	}

	out["docker exec web nginx -t"] = audit.Result{Exit: 127, Stderr: []byte(`OCI runtime exec failed: exec failed: unable to start container process: exec: "nginx": executable file not found in $PATH: unknown`)}
	if _, err = s.ContainerTest(ctx, "s1", "web"); codeOf(err) != apperr.CmdMissing {
		t.Errorf("no nginx = %v", err)
	}

	// Stopped: said so, nothing run in it.
	out["docker inspect --type container web"] = ok([]byte(podmanInspect))
	s, run := newFake(t, "docker", out)
	if _, err = s.ContainerTest(ctx, "s1", "web"); codeOf(err) != apperr.CmdFailed || len(run.ran) != 1 {
		t.Errorf("stopped = %v, ran %v", err, run.ran)
	}
}

func TestContainerReload(t *testing.T) {
	ctx := context.Background()
	line := "docker exec web nginx -t && docker exec web nginx -s reload"
	out := map[string]audit.Result{
		"docker inspect --type container web": ok([]byte(dockerInspect)),
		line:                                  {Stderr: []byte(testPassed)},
	}
	s, run := newFake(t, "docker", out)

	if _, err := s.ContainerReload(ctx, "s1", "web", "docker exec web nginx -s reload"); codeOf(err) != apperr.FSStale {
		t.Errorf("other command = %v", err)
	}
	if len(run.ran) != 0 {
		t.Errorf("ran %v for a stale command", run.ran)
	}

	r, err := s.ContainerReload(ctx, "s1", "web", line)
	if err != nil || !r.Reloaded || !r.Test.OK {
		t.Errorf("reload = %+v, %v", r, err)
	}
	if r.Sudo != "sudo docker exec web nginx -t && sudo docker exec web nginx -s reload" {
		t.Errorf("sudo = %s", r.Sudo)
	}

	out[line] = audit.Result{Exit: 1, Stderr: []byte(testFailed)}
	r, err = s.ContainerReload(ctx, "s1", "web", line)
	if err != nil || r.Reloaded || r.Test.OK || r.Test.Issues[0].HostPath != "/srv/web/conf.d/app.conf" {
		t.Errorf("test failed = %+v, %v", r, err)
	}

	// The test passed, the signal did not.
	out[line] = audit.Result{Exit: 1, Stderr: []byte(testPassed + "nginx: [error] open() \"/run/nginx.pid\" failed (2: No such file or directory)\n")}
	if r, err = s.ContainerReload(ctx, "s1", "web", line); codeOf(err) != apperr.CmdFailed || r.Reloaded || !r.Test.OK {
		t.Errorf("signal failed = %+v, %v", r, err)
	}

	// Outside the docker group without sudo: a terminal with sudo.
	out["docker inspect --type container web"] = failed(denied)
	if r, err = s.ContainerReload(ctx, "s1", "web", line); err != nil || !r.NeedsRoot || r.Reloaded {
		t.Errorf("no sudo = %+v, %v", r, err)
	}
}

func TestDockerFailed(t *testing.T) {
	for stderr, want := range map[string]apperr.Code{
		denied:                          apperr.CmdNeedsRoot,
		"Error: No such container: web": apperr.NotFound,
		`Error: no container with name or ID "web" found: no such container`:                                apperr.NotFound,
		"Error response from daemon: container 4f1c is not running":                                         apperr.CmdFailed,
		"Error: can only create exec sessions on running containers: container state improper":              apperr.CmdFailed,
		"Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?": apperr.DockerDown,
	} {
		if err := dockerFailed(failed(stderr)); codeOf(err) != want {
			t.Errorf("dockerFailed(%q) = %v, want %s", stderr, err, want)
		}
	}
	if err := dockerFailed(failed(testFailed)); err != nil {
		t.Errorf("nginx's own failure taken for docker's: %v", err)
	}
}
