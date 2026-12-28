package database

import (
	"context"
	"slices"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
)

func TestPGImage(t *testing.T) {
	for _, img := range []string{
		"postgres", "postgres:15", "postgres:16-alpine", "library/postgres:15",
		"docker.io/library/postgres:15", "registry.local:5000/postgres:15",
		"postgis/postgis:16-3.4", "postgres@sha256:" + strings.Repeat("a", 64),
	} {
		if !pgImage.MatchString(img) {
			t.Errorf("%q not taken for PostgreSQL", img)
		}
	}
	for _, img := range []string{
		"bitnami/postgresql:15", "postgres-exporter", "prometheuscommunity/postgres-exporter",
		"mysql:8", "pgadmin4", "dpage/pgadmin4", "timescale/timescaledb:latest-pg16", "my postgres",
	} {
		if pgImage.MatchString(img) {
			t.Errorf("%q taken for PostgreSQL", img)
		}
	}
}

func TestParsePGContainers(t *testing.T) {
	via, names := parsePGContainers("DOCKER\ncrm-postgres\tpostgres:15\nweb\tnginx:1\nexporter\tprometheuscommunity/postgres-exporter\nbad name\tpostgres\n")
	if !slices.Equal(via, []string{"docker"}) || !slices.Equal(names, []string{"crm-postgres"}) {
		t.Errorf("via %v names %v", via, names)
	}
	if via, names := parsePGContainers("HOSTUSER\n"); via != nil || names != nil {
		t.Errorf("a postgres user on the host: via %v names %v", via, names)
	}
	// docker did not answer: nothing printed after the user check.
	if via, names := parsePGContainers(""); via != nil || names != nil {
		t.Errorf("no docker: via %v names %v", via, names)
	}
}

func TestContainerOf(t *testing.T) {
	p := []string{"docker", "exec", "-i", "-e", "PGUSER=app", "db"}
	if containerOf(p) != "db" {
		t.Errorf("containerOf = %q", containerOf(p))
	}
	for _, q := range [][]string{nil, viaRoot, {"runuser", "-u", "postgres", "--"}, {"sudo", "-n", "-u", "postgres"}} {
		if containerOf(q) != "" {
			t.Errorf("%v named a container", q)
		}
	}
	if got := containerClient(p); got != "docker exec -it -e PGUSER=app db psql" {
		t.Errorf("client = %q", got)
	}
}

// pgInDocker answers like a Debian host with psql installed but no
// postgres user, and PostgreSQL in one container (#676).
func pgInDocker(containers, pgUser string) *fakeRun {
	return &fakeRun{reply: func(line string) audit.Result {
		switch {
		case line == pgContainerProbe:
			return audit.Result{Stdout: []byte("DOCKER\n" + containers)}
		case strings.Contains(line, "printenv POSTGRES_USER"):
			if pgUser == "" {
				return audit.Result{Exit: 1}
			}
			return audit.Result{Stdout: []byte(pgUser + "\n")}
		case strings.HasPrefix(line, "docker exec -i -e "):
			return audit.Result{Stdout: []byte("8192\x1fcrm\x00")}
		case strings.HasPrefix(line, "USER") || strings.HasPrefix(line, "echo USER"):
			return audit.Result{Stdout: []byte("USER\nno\nPORT\n1\n")}
		case strings.HasPrefix(line, "runuser"):
			return audit.Result{Exit: 1, Stderr: []byte("runuser: user postgres does not exist")}
		case strings.HasPrefix(line, "sudo -n -u postgres"):
			return audit.Result{Exit: 1, Stderr: []byte("sudo: unknown user postgres")}
		default:
			return audit.Result{Exit: 127}
		}
	}}
}

func pgEngine(t *testing.T, es []Engine) Engine {
	t.Helper()
	for _, e := range es {
		if e.Kind == Postgres {
			return e
		}
	}
	t.Fatal("no postgres engine")
	return Engine{}
}

func TestListReachesPostgresInAContainer(t *testing.T) {
	f := pgInDocker("crm-websms-postgres\tpostgres:15\nweb\tnginx\n", "crm")
	s := New(f)
	es, err := s.List(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	e := pgEngine(t, es)
	if !e.Installed || e.NeedsRoot || e.Container || len(e.DBs) != 1 || e.DBs[0].Name != "crm" {
		t.Fatalf("postgres = %+v", e)
	}
	if e.Via != "crm-websms-postgres" || e.Client != "docker exec -it -e PGUSER=crm crm-websms-postgres psql" {
		t.Errorf("via %q client %q", e.Via, e.Client)
	}
	ran := ""
	for i, l := range f.lines {
		if strings.HasPrefix(l, "docker exec -i ") {
			ran = l
			if f.inputs[i] != listSQL[Postgres] {
				t.Errorf("SQL not on stdin: %q", f.inputs[i])
			}
		}
		if strings.HasPrefix(l, "runuser") || strings.HasPrefix(l, "sudo -n -u postgres") {
			t.Errorf("tried the host's postgres user: %s", l)
		}
	}
	if !strings.HasPrefix(ran, "docker exec -i -e PGUSER=crm crm-websms-postgres psql -X ") {
		t.Errorf("ran %q", ran)
	}

	// Only reads there: dump, restore, create and drop are refused, and
	// nothing reaches the container for them.
	before := len(f.lines)
	if _, err := s.Create(context.Background(), "srv", Postgres, "shop", "shop"); codeOf(err) != apperr.InvalidInput {
		t.Errorf("create: %v", err)
	}
	if err := s.Drop(context.Background(), "srv", Postgres, "crm", `DROP DATABASE "crm";`); codeOf(err) != apperr.InvalidInput {
		t.Errorf("drop: %v", err)
	}
	if len(f.lines) != before {
		t.Errorf("ran %v", f.lines[before:])
	}
	if _, err := s.Dump(context.Background(), "srv", Postgres, "crm"); codeOf(err) != apperr.InvalidInput {
		t.Errorf("dump: %v", err)
	}
	if _, err := s.RestoreCommand(context.Background(), "srv", Postgres, "crm", "/home/u/db-backups/crm-1.sql"); codeOf(err) != apperr.InvalidInput {
		t.Errorf("restore: %v", err)
	}
}

func TestPostgresContainerUserDefaultsToPostgres(t *testing.T) {
	s := New(pgInDocker("db\tpostgres:16\n", ""))
	es, err := s.List(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	if e := pgEngine(t, es); !strings.Contains(e.Client, "PGUSER=postgres db") {
		t.Errorf("client %q", e.Client)
	}
}

// Two PostgreSQL containers: Davish does not pick one; it says the engine
// runs in a container, as before, and offers no sudo.
func TestTwoPostgresContainersAreNotPicked(t *testing.T) {
	f := pgInDocker("a\tpostgres:15\nb\tpostgis/postgis:16-3.4\n", "x")
	es, err := New(f).List(context.Background(), "srv")
	if err != nil {
		t.Fatal(err)
	}
	e := pgEngine(t, es)
	if !e.Container || e.NeedsRoot || e.Via != "" || e.Client != "" {
		t.Errorf("postgres = %+v", e)
	}
	for _, l := range f.lines {
		if strings.HasPrefix(l, "docker exec") {
			t.Errorf("ran in a container: %s", l)
		}
	}
}

// A role name that is not a plain name is not passed on.
func TestOddPostgresUserIsRefused(t *testing.T) {
	f := pgInDocker("db\tpostgres:16\n", "x; rm -rf /")
	if p := New(f).containerWay(context.Background(), "srv"); p != nil {
		t.Errorf("way = %v", p)
	}
}
