package deploy

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRenderUnit(t *testing.T) {
	got, err := RenderUnit(Unit{Name: "shop.service", ExecStart: "/usr/bin/node server.js", User: "www-data", WorkingDir: "/var/www/shop", Env: []string{"PORT=3000", `MSG=say "hi"`}, EnvFile: "/var/www/shop/.env"})
	if err != nil {
		t.Fatal(err)
	}
	want := `[Unit]
Description=shop (set up by Davish)
After=network.target

[Service]
Type=simple
User=www-data
WorkingDirectory=/var/www/shop
ExecStart=/usr/bin/node server.js
Environment="PORT=3000"
Environment="MSG=say \"hi\""
EnvironmentFile=/var/www/shop/.env
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`
	if got != want {
		t.Errorf("unit =\n%s", got)
	}
	for _, u := range []Unit{
		{Name: "a b", ExecStart: "/x", WorkingDir: "/a"},
		{Name: "a", ExecStart: "node x", WorkingDir: "/a"},
		{Name: "a", ExecStart: "/x\nExecStartPre=/bin/rm", WorkingDir: "/a"},
		{Name: "a", ExecStart: "/x", WorkingDir: "/a", User: "Root;"},
		{Name: "a", ExecStart: "/x", WorkingDir: "/a", Env: []string{"A"}},
	} {
		if _, err := RenderUnit(u); err == nil {
			t.Errorf("%+v accepted", u)
		}
	}
}

func TestMakeSystemd(t *testing.T) {
	p, err := Make(Spec{
		Source: SourceGit, RepoURL: "https://github.com/o/shop", Dir: "/var/www/shop", Run: RunSystemd, Port: 3000,
		Unit:    Unit{Name: "shop", ExecStart: "/usr/bin/npm start"},
		Domains: []string{"shop.example.com"}, SSL: true, Redirect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{}
	for _, s := range p.Steps {
		titles = append(titles, s.Title)
	}
	if strings.Join(titles, ",") != "clone,systemd,nginx,https" {
		t.Errorf("steps = %v", titles)
	}
	if !strings.HasPrefix(p.Steps[0].Command, `sudo install -d -o "$USER" -- /var/www/shop && git clone -- https://github.com/o/shop /var/www/shop`) {
		t.Errorf("clone = %s", p.Steps[0].Command)
	}
	if !strings.Contains(p.Steps[1].Command, "| sudo tee -- /etc/systemd/system/shop.service > /dev/null && sudo systemctl daemon-reload && sudo systemctl enable --now shop") {
		t.Errorf("systemd = %s", p.Steps[1].Command)
	}
	if !strings.Contains(p.Steps[2].File, "proxy_pass http://127.0.0.1:3000;") || !strings.HasPrefix(p.Steps[2].Command, "printf %s ") {
		t.Errorf("nginx = %+v", p.Steps[2])
	}
	if p.Steps[3].Command != "sudo certbot --nginx -d shop.example.com --redirect" {
		t.Errorf("https = %s", p.Steps[3].Command)
	}
	if !strings.HasPrefix(p.Line, "echo '▶ 1/4  clone' && { sudo install") || !strings.HasSuffix(p.Line, "|| echo '✗ Stopped: the step above failed'") {
		t.Errorf("line = %s", p.Line)
	}
	want := "sudo rm -f -- /etc/nginx/sites-available/shop.example.com /etc/nginx/sites-enabled/shop.example.com && sudo systemctl reload nginx ; " +
		"sudo certbot delete --non-interactive --cert-name shop.example.com ; sudo systemctl disable --now shop ; " +
		"sudo rm -f -- /etc/systemd/system/shop.service ; sudo systemctl daemon-reload ; sudo rm -rf -- /var/www/shop"
	if p.Uninstall != want {
		t.Errorf("uninstall =\n%s\nwant\n%s", p.Uninstall, want)
	}
}

func TestMakeContainer(t *testing.T) {
	p, err := Make(Spec{Source: SourceImage, Image: "ghost:5", Run: RunContainer, Name: "blog", Port: 2368, ContainerPort: 2368, Domains: []string{"blog.example.com"}, ConfD: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.Steps[0].Command != "docker run -d --name blog --restart unless-stopped -p 127.0.0.1:2368:2368 ghost:5" ||
		!strings.Contains(p.Uninstall, "docker rm -f blog") || !strings.Contains(p.Uninstall, "/etc/nginx/conf.d/blog.example.com.conf") {
		t.Errorf("plan = %+v", p)
	}
}

func TestMakeRejects(t *testing.T) {
	for _, s := range []Spec{
		{Source: SourceImage, Run: RunSystemd},
		{Source: SourceFolder, Dir: "rel", Run: RunStatic},
		{Source: SourceFolder, Dir: "/srv/a", Run: RunSystemd, Unit: Unit{Name: "a", ExecStart: "/x"}, Domains: []string{"a.com"}},
		{Source: SourceFolder, Dir: "/srv/a", Run: RunStatic},
	} {
		if _, err := Make(s); err == nil {
			t.Errorf("%+v accepted", s)
		}
	}
}

// The deploy line tells a Notify channel how it ended: the message for
// success after "✓ Deployed", the other after "✗ Stopped". The shell expands
// only the host name, a failed send changes nothing, and a bad channel name
// is refused.
func TestMakeNotify(t *testing.T) {
	spec := Spec{Source: SourceFolder, Dir: "/srv/blog$(touch x)", Run: RunCompose, Notify: "ops"}
	p, err := Make(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Line, `-c ops 'Deployed blog$(touch x) on '"$(hostname)"`) ||
		!strings.Contains(p.Line, `-c ops 'Deploy of blog$(touch x) stopped on '"$(hostname)"`) {
		t.Fatalf("line = %s", p.Line)
	}
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		return
	}
	// Run both messages with a davish-notify that records its arguments.
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(home, "sent")
	fake := "#!/bin/sh\nprintf '%s|%s\\n' \"$2\" \"$3\" >> " + log + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "davish-notify"), []byte(fake), 0o755); err != nil { //nolint:gosec // a test stub that runs
		t.Fatal(err)
	}
	run := func(line string) int {
		cmd := exec.Command("sh", "-c", line) //nolint:gosec // the line under test
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		cmd.Dir = home
		if err := cmd.Run(); err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return ee.ExitCode()
			}
			t.Fatal(err)
		}
		return 0
	}
	host, _ := os.Hostname()
	if code := run("true && " + notifyLine("ops", "Deployed blog$(touch x) on ")); code != 0 {
		t.Fatalf("a failed send failed the deploy: %d", code)
	}
	if code := run("false || { echo stopped; " + notifyLine("ops", "Deploy of blog stopped on ") + " }"); code != 0 {
		t.Fatalf("the stopped branch exited %d", code)
	}
	b, err := os.ReadFile(log) //nolint:gosec // the test's own temp file
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(got) != 2 || !strings.HasPrefix(got[0], "ops|Deployed blog$(touch x) on ") || !strings.HasPrefix(got[1], "ops|Deploy of blog stopped on ") {
		t.Fatalf("sent = %q", got)
	}
	if host != "" && !strings.Contains(got[0], host[:min(len(host), 4)]) {
		t.Errorf("no host name in %q", got[0])
	}
	if _, err := os.Stat(filepath.Join(home, "x")); err == nil {
		t.Fatal("the label ran a command")
	}
	if _, err := Make(Spec{Source: SourceImage, Image: "ghost:5", Run: RunContainer, Name: "b", Port: 1, ContainerPort: 1, Notify: "a b"}); err == nil {
		t.Fatal("a bad channel name was accepted")
	}
}
