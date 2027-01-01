//go:build integration

package users

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/docker"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

// ADR 0060 end to end, with the test server's real Docker: an account
// granted one container logs in over SSH, and Davish's Docker window,
// through sudo.Keeper as in the app, lists the containers, reads the
// granted one's logs and restarts it, and is refused everything else. A
// second container of this test must come out as it went in.
func TestContainerGrantsWithRealDocker(t *testing.T) {
	cleanGrants(t)
	rm := `docker rm -f itu-web itu-other >/dev/null 2>&1 || true
rm -f /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh`
	t.Cleanup(func() {
		sh(t, rm)
		cleanGrants(t)
	})
	sh(t, rm+`
docker run -d --name itu-web davish/busybox sh -c 'echo hello-from-web; exec sleep 3600' >/dev/null
docker run -d --name itu-other davish/busybox sleep 3600 >/dev/null
echo 'AllowUsers itu-hood' > /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)
	// Only this test's own containers: the Docker package's tests may be
	// restarting davish-web at the same time.
	state := `docker inspect -f '{{.Name}} {{.State.Status}} {{.State.StartedAt}}' itu-other`
	before := sh(t, state)
	startedWeb := sh(t, `docker inspect -f '{{.State.StartedAt}}' itu-web`)

	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	pub, err := os.ReadFile(testsshd.KeyPath() + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := addKey(t, s, id, "itu-hood", strings.TrimSpace(string(pub))); err != nil {
		t.Fatal(err)
	}
	g := Grants{Containers: []ContainerGrant{{Name: "itu-web", Actions: []string{"logs", "restart"}}}}
	gp, err := s.PlanGrants(ctx, id, "itu-hood", g)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyGrants(ctx, id, "itu-hood", g, gp.Plan.Command); err != nil {
		t.Fatalf("apply: %v", err)
	}

	// The Docker window as itu-hood, wired as internal/app wires it.
	m, hid := testsshd.ConnectAs(t, "itu-hood")
	runner := audit.NewRunner(m, audit.New(discardLog{}))
	ds := docker.New(runner)
	ds.UseRoot(sudo.New(runner))

	list, err := ds.List(ctx, hid)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !slices.ContainsFunc(list, func(c docker.Container) bool { return c.Name == "itu-web" }) {
		t.Fatalf("itu-web not listed: %+v", list)
	}
	logs, err := ds.Logs(ctx, hid, "itu-web")
	if err != nil {
		t.Fatalf("Logs: %v", err)
	}
	if !slices.ContainsFunc(logs.Lines, func(l docker.LogLine) bool { return strings.Contains(l.Text, "hello-from-web") }) {
		t.Errorf("logs = %+v", logs)
	}
	if err := ds.Act(ctx, hid, "itu-web", docker.ActionRestart); err != nil {
		t.Fatalf("restart: %v", err)
	}
	if now := sh(t, `docker inspect -f '{{.State.StartedAt}}' itu-web`); now == startedWeb {
		t.Error("itu-web was not restarted")
	}

	// Refused: an action not granted, another container, and what is root.
	for _, c := range []struct{ name, action string }{
		{"itu-web", docker.ActionStop},
		{"itu-other", docker.ActionRestart},
		{"itu-web", docker.ActionRemove},
	} {
		if err := ds.Act(ctx, hid, c.name, c.action); err == nil {
			t.Errorf("%s %s was allowed", c.action, c.name)
		}
	}
	if _, err := ds.Logs(ctx, hid, "itu-other"); err == nil {
		t.Error("the logs of a container not granted were read")
	}
	if out := testsshd.Run(t, m, hid, `sudo -n docker inspect itu-web >/dev/null 2>&1 && echo yes || echo no`); strings.TrimSpace(out) != "no" {
		t.Error("inspect was allowed")
	}

	if after := sh(t, state); after != before {
		t.Errorf("other containers changed:\n%s---\n%s", before, after)
	}
}
