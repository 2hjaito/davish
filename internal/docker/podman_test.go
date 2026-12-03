package docker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"davish/internal/audit"
)

// The podman-* fixtures are the real output of Podman 4.9.3 on Ubuntu
// 24.04 for the commands the Docker app runs (ADR 0039).

func TestParsePSPodman(t *testing.T) {
	now := time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	list, err := parsePS(read(t, "podman-ps.jsonl"), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 {
		t.Fatalf("got %d containers", len(list))
	}
	byName := map[string]Container{}
	for _, c := range list {
		byName[c.Name] = c
	}
	web := byName["web"]
	if web.Image != "docker.io/library/nginx:alpine" || web.Ports != "0.0.0.0:8080->80/tcp" ||
		web.Command != "nginx -g daemon off;" || web.Status != "Created" || !strings.HasSuffix(web.RunningFor, " ago") {
		t.Errorf("web = %+v", web)
	}
	idle := byName["idle"]
	if !strings.HasPrefix(idle.Status, "Exited (1) ") || idle.Ports != "" {
		t.Errorf("idle = %+v", idle)
	}
	// podman-compose writes docker compose's labels too.
	app := byName["proj_app_1"]
	if app.Project != "proj" || app.Service != "app" || app.ProjectDir != "/proj" || app.ProjectFile != "compose.yml" {
		t.Errorf("compose container = %+v", app)
	}
	if web.Created == "" {
		t.Error("created should be written as docker writes it")
	}
}

func TestParseImagesPodman(t *testing.T) {
	now := time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	imgs, counted, err := parseImages(read(t, "podman-images.jsonl"), now)
	if err != nil {
		t.Fatal(err)
	}
	if !counted || len(imgs) != 2 {
		t.Fatalf("counted %v, %d images", counted, len(imgs))
	}
	// Newest first, as with docker.
	nginx := imgs[0]
	if nginx.Repository != "docker.io/library/nginx" || nginx.Tag != "alpine" || nginx.Size != 69876264 ||
		nginx.Containers != 1 || nginx.Dangling || nginx.CreatedAgo == "" || nginx.Created == "" {
		t.Errorf("nginx = %+v", nginx)
	}
	if imgs[1].Containers != 3 {
		t.Errorf("alpine = %+v", imgs[1])
	}
}

func TestParseImageDetailPodman(t *testing.T) {
	d, err := parseImageDetail(read(t, "podman-image-detail.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Layers) == 0 || d.Layers[len(d.Layers)-1].Size == 0 || len(d.Cmd) == 0 || d.Cmd[0] != "nginx" {
		t.Errorf("detail = %+v", d)
	}
}

func TestParseRuntimes(t *testing.T) {
	for _, tc := range []struct {
		out  string
		want []Runtime
	}{
		{"Docker version 27.3.1, build ce12230\n#\n", []Runtime{RuntimeDocker}},
		{"#\npodman\n", []Runtime{RuntimePodman}},
		{"Docker version 27.3.1\n#\npodman\n", []Runtime{RuntimeDocker, RuntimePodman}},
		// podman-docker: "docker" is Podman, and podman itself is there too.
		{"podman version 4.9.3\n#\npodman\n", []Runtime{RuntimePodman}},
		// Only the podman-docker wrapper on the PATH.
		{"podman version 4.9.3\n#\n", []Runtime{RuntimeDockerPodman}},
		{"#\n", []Runtime{}},
	} {
		got := parseRuntimes(tc.out)
		if len(got) != len(tc.want) {
			t.Errorf("%q: got %v, want %v", tc.out, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%q: got %v, want %v", tc.out, got, tc.want)
			}
		}
	}
}

func TestPick(t *testing.T) {
	both := []Runtime{RuntimeDocker, RuntimePodman}
	if pick(both, "") != RuntimeDocker || pick(both, "podman") != RuntimePodman {
		t.Error("pick between both")
	}
	if pick([]Runtime{RuntimePodman}, "docker") != RuntimePodman {
		t.Error("a choice the server lacks falls back to what it has")
	}
	if pick(nil, "podman") != RuntimeDocker {
		t.Error("no runtime is docker, so errors say docker is missing")
	}
}

func TestPlansUseTheRuntime(t *testing.T) {
	p, err := planAction(RuntimePodman, "web", ActionRestart)
	if err != nil || p.Command != "podman restart web" || p.Sudo != "sudo podman restart web" {
		t.Errorf("plan = %+v, %v", p, err)
	}
	ip, err := planImage(RuntimePodman, "docker.io/library/nginx:alpine")
	if err != nil || ip.Command != "podman rmi docker.io/library/nginx:alpine" {
		t.Errorf("image plan = %+v, %v", ip, err)
	}
	vp, err := planVolume(RuntimePodman, "pmvol")
	if err != nil || vp.Command != "podman volume rm pmvol" {
		t.Errorf("volume plan = %+v, %v", vp, err)
	}
	if pl, err := pullCommand(RuntimePodman, "docker.io/library/nginx:alpine"); err != nil || pl != "podman pull docker.io/library/nginx:alpine" {
		t.Errorf("pull = %q, %v", pl, err)
	}
	rp, err := planRun(RuntimePodman, RunSpec{Name: "web", Image: "nginx:alpine", Restart: "always"})
	if err != nil || !strings.HasPrefix(rp.Command, "podman run -d --name web --restart always ") {
		t.Errorf("run = %+v, %v", rp, err)
	}
}

func TestHumanDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                    "Less than a second",
		time.Second:          "1 second",
		45 * time.Second:     "45 seconds",
		90 * time.Second:     "About a minute",
		10 * time.Minute:     "10 minutes",
		time.Hour:            "About an hour",
		5 * time.Hour:        "5 hours",
		72 * time.Hour:       "3 days",
		21 * 24 * time.Hour:  "3 weeks",
		90 * 24 * time.Hour:  "3 months",
		800 * 24 * time.Hour: "2 years",
	} {
		if got := humanDuration(d); got != want {
			t.Errorf("humanDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestPodmanStatus(t *testing.T) {
	now := time.Unix(100_000, 0)
	for _, tc := range []struct {
		state           string
		code            int
		started, exited int64
		want            string
	}{
		{"running", 0, 100_000 - 3*3600, 0, "Up 3 hours"},
		{"paused", 0, 100_000 - 120, 0, "Up 2 minutes (Paused)"},
		{"exited", 137, 0, 100_000 - 30, "Exited (137) 30 seconds ago"},
		{"created", 0, 0, 0, "Created"},
		{"removing", 0, 0, 0, "Removing"},
	} {
		if got := podmanStatus(tc.state, tc.code, tc.started, tc.exited, now); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.state, got, tc.want)
		}
	}
}

func TestShapesReadBothForms(t *testing.T) {
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	if textOrList(raw(`"a,b"`), ",") != "a,b" || textOrList(raw(`["a","b"]`), ",") != "a,b" || textOrList(raw(`null`), ",") != "" {
		t.Error("textOrList")
	}
	l := labelsOf(raw(`"com.docker.compose.project=web,com.docker.compose.project.config_files=a.yml,b.yml"`))
	if l["com.docker.compose.project"] != "web" || l["com.docker.compose.project.config_files"] != "a.yml" {
		t.Errorf("docker labels = %v", l)
	}
	if labelsOf(raw(`{"k":"v"}`))["k"] != "v" || len(labelsOf(raw(`null`))) != 0 {
		t.Error("podman labels")
	}
	if got := portsOf(raw(`[{"host_ip":"127.0.0.1","container_port":9000,"host_port":19000,"range":2,"protocol":"udp"}]`)); got != "127.0.0.1:19000-19001->9000-9001/udp" {
		t.Errorf("ports = %q", got)
	}
	if sizeOf(raw(`"69.9MB"`)) != 69_900_000 || sizeOf(raw(`1024`)) != 1024 {
		t.Error("sizeOf")
	}
	if n, ok := countOf(raw(`"N/A"`)); ok || n != 0 {
		t.Error("countOf N/A")
	}
	if _, ok := timeOf(raw(`"0001-01-01T00:00:00Z"`)); ok {
		t.Error("Podman's zero time is no time")
	}
}

func TestComposeCommandPodman(t *testing.T) {
	// podman-compose takes neither --project-directory nor a project
	// without its file, and writes the file relative to the folder.
	got, err := composeCommand(RuntimePodman, "stk", "/srv/stk", "compose.yml", "up")
	if err != nil || got != "cd /srv/stk && podman compose -p stk -f compose.yml up -d" {
		t.Errorf("up = %q, %v", got, err)
	}
	got, err = composeCommand(RuntimePodman, "stk", "/srv/stk", "", "down")
	if err != nil || got != "cd /srv/stk && podman compose -p stk down" {
		t.Errorf("down = %q, %v", got, err)
	}
	if _, err := composeCommand(RuntimePodman, "stk", "", "", "down"); err == nil {
		t.Error("Podman's compose needs the project's folder")
	}
	if _, err := composeCommand(RuntimePodman, "stk", "/srv/stk", "-o evil", "up"); err == nil {
		t.Error("a file that reads as an option went into the line")
	}
}

func TestParsePodmanVolumes(t *testing.T) {
	list, err := parsePodmanVolumes(read(t, "podman-volumes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("volumes = %+v", list)
	}
	v := list[0]
	if v.Name != "pmvol" || v.Driver != "local" || v.Containers != 1 || v.Size != 0 || v.Created == "" || v.Mountpoint == "" {
		t.Errorf("pmvol = %+v", v)
	}
}

func TestParsePodmanStats(t *testing.T) {
	out := "abc123\t1.50%\t12.5MB / 2.08GB\t3\nnot a line\n\ndef456\t0.00%\t1.2kB / 512MB\t1\n"
	got := parsePodmanStats([]byte(out))
	if len(got) != 2 || got[0].ID != "abc123" || got[0].CPU != 1.5 || got[0].MemUsed != 12_500_000 || got[0].MemLimit != 2_080_000_000 || got[0].PIDs != 3 {
		t.Errorf("stats = %+v", got)
	}
}

func TestSpecFromPodmanInspect(t *testing.T) {
	ctr := read(t, "podman-inspect-ctr.json")
	img := `{"Env":["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"],"Cmd":["/bin/sh"]}`
	spec, err := specFromInspect([]byte(string(ctr) + "\n" + recreateSep + "\n" + img))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Name != "pm-vol" || spec.Restart != "unless-stopped" || spec.Network != "" {
		t.Errorf("spec = %+v", spec)
	}
	// Podman's own container=podman and HOME=/root are not the user's.
	if len(spec.Env) != 1 || spec.Env[0] != "FOO=bar" {
		t.Errorf("env = %v", spec.Env)
	}
	if len(spec.Ports) != 1 || spec.Ports[0].HostPort != 18080 || spec.Ports[0].ContainerPort != 80 {
		t.Errorf("ports = %+v", spec.Ports)
	}
}

// Bin is the CLI other apps reach into containers with: what the server
// has, and the one the user picked when it has both.
func TestBin(t *testing.T) {
	ctx := context.Background()
	s := New(&plainRunner{res: audit.Result{Stdout: []byte("Docker version 27.3.1\n#\npodman\n")}})
	if got := s.Bin(ctx, "s1"); got != "docker" {
		t.Errorf("both = %s", got)
	}
	if err := s.UseRuntime("s1", "podman"); err != nil {
		t.Fatal(err)
	}
	if got := s.Bin(ctx, "s1"); got != "podman" {
		t.Errorf("chosen = %s", got)
	}
	only := New(&plainRunner{res: audit.Result{Stdout: []byte("#\npodman\n")}})
	if got := only.Bin(ctx, "s1"); got != "podman" {
		t.Errorf("podman only = %s", got)
	}
}
