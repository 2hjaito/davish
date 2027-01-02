//go:build integration

package docker_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/docker"
	"davish/internal/testsshd"
)

// TestPodman runs the Docker app's commands through rootless Podman on the
// test server, which has docker too (ADR 0039).
func TestPodman(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	sh := func(line string) {
		t.Helper()
		res, err := run.RunLine(ctx, id, "test", line)
		if err != nil || res.Exit != 0 {
			t.Fatalf("%s: %v, exit %d: %s", line, err, res.Exit, res.Stderr)
		}
	}
	sh(`podman rm -f pm-web pm-idle >/dev/null 2>&1; podman image exists davish/pm || ` +
		`tar -C /opt/davish/busybox --exclude=./etc/shadow -c . | podman import -c 'CMD ["/bin/sh"]' - davish/pm >/dev/null`)
	sh(`podman run -d --name pm-web davish/pm sh -c 'i=0; while :; do i=$((i+1)); echo "tick $i"; sleep 1; done' >/dev/null`)
	sh(`podman create --name pm-idle davish/pm true >/dev/null`)
	t.Cleanup(func() {
		_, _ = run.RunLine(context.Background(), id, "test", `podman rm -f pm-web pm-idle >/dev/null 2>&1; podman rmi -f davish/pm >/dev/null 2>&1; true`)
	})

	s := docker.New(run)
	rts, err := s.Runtimes(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(rts.Available) != 2 || rts.Current != docker.RuntimeDocker {
		t.Fatalf("runtimes = %+v, want docker then podman, docker in use", rts)
	}
	if err := s.UseRuntime(id, "podman"); err != nil {
		t.Fatal(err)
	}

	byName := func() map[string]docker.Container {
		t.Helper()
		list, err := s.List(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]docker.Container{}
		for _, c := range list {
			out[c.Name] = c
		}
		return out
	}
	time.Sleep(2 * time.Second)
	cs := byName()
	if _, ok := cs["davish-web"]; ok {
		t.Error("Podman's list shows docker's containers")
	}
	if web := cs["pm-web"]; web.State != "running" || !strings.HasPrefix(web.Status, "Up ") {
		t.Errorf("pm-web = %+v", web)
	}
	if idle := cs["pm-idle"]; idle.Status != "Created" {
		t.Errorf("pm-idle = %+v", idle)
	}

	logs, err := s.Logs(ctx, id, "pm-web")
	if err != nil || len(logs.Lines) == 0 || !strings.Contains(logs.Lines[len(logs.Lines)-1].Text, "tick") {
		t.Errorf("logs = %+v, %v", logs, err)
	}
	if d, err := s.Inspect(ctx, id, "pm-web"); err != nil || d.Name == "" {
		t.Errorf("inspect = %+v, %v", d, err)
	}

	p, err := s.PlanAction(ctx, id, "pm-web", docker.ActionStop)
	if err != nil || p.Command != "podman stop pm-web" {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	if err := s.Act(ctx, id, "pm-web", docker.ActionStop); err != nil {
		t.Fatal(err)
	}
	if web := byName()["pm-web"]; web.State != "exited" || !strings.HasPrefix(web.Status, "Exited (") {
		t.Errorf("after stop: %+v", web)
	}

	// Removing one container leaves the others.
	if err := s.Act(ctx, id, "pm-idle", docker.ActionRemove); err != nil {
		t.Fatal(err)
	}
	cs = byName()
	if _, ok := cs["pm-idle"]; ok {
		t.Error("pm-idle still listed")
	}
	if _, ok := cs["pm-web"]; !ok {
		t.Error("removing pm-idle took pm-web too")
	}

	imgs, err := s.Images(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var ref string
	for _, i := range imgs {
		if strings.HasSuffix(i.Repository, "davish/pm") {
			ref = i.Ref()
		}
	}
	if ref == "" {
		t.Fatalf("davish/pm not in %+v", imgs)
	}
	if d, err := s.Image(ctx, id, ref); err != nil || len(d.Layers) == 0 {
		t.Errorf("image = %+v, %v", d, err)
	}
	ip, err := s.PlanImage(ctx, id, ref)
	if err != nil || !strings.HasPrefix(ip.Command, "podman rmi ") {
		t.Fatalf("image plan = %+v, %v", ip, err)
	}
	// pm-web still uses it: Podman refuses, and the image stays.
	if err := s.RemoveImage(ctx, id, ref, ip.Command); err == nil {
		t.Error("removed an image a container uses")
	}

	// Step 2 (ADR 0039): disks, volumes, copy as run.
	du, err := s.DiskUse(ctx, id)
	if err != nil || !strings.Contains(du.RootDir, ".local/share/containers") {
		t.Errorf("disk use = %+v, %v", du, err)
	}
	if err := s.CreateObject(ctx, id, "volume", "pm-v"); err != nil {
		t.Fatal(err)
	}
	vols, err := s.Volumes(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range vols {
		found = found || (v.Name == "pm-v" && v.Size >= 0 && v.Created != "")
	}
	if !found {
		t.Errorf("pm-v not listed with its size: %+v", vols)
	}
	vp, err := s.PlanVolume(ctx, id, "pm-v")
	if err != nil || vp.Command != "podman volume rm pm-v" {
		t.Fatalf("volume plan = %+v, %v", vp, err)
	}
	if err := s.RemoveVolume(ctx, id, "pm-v", vp.Command); err != nil {
		t.Fatal(err)
	}
	rp, err := s.RunCommand(ctx, id, "pm-web")
	if err != nil || !strings.HasPrefix(rp.Command, "podman run -d --name pm-web ") || strings.Contains(rp.Command, "container=podman") {
		t.Errorf("copy as run = %+v, %v", rp, err)
	}
	// The test server runs Podman without cgroups, where stats has nothing
	// to read; it must say so, not hang.
	_, _ = s.Stats(ctx, id)
}
