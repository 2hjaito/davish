package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/cron"
	"davish/internal/disk"
	"davish/internal/docker"
	"davish/internal/nginx"
	"davish/internal/ports"
	"davish/internal/svc"
)

type fakeGate struct{ err error }

func (g fakeGate) Servers() ([]ServerRef, error) {
	if g.err != nil {
		return nil, g.err
	}
	return []ServerRef{{ID: "s1", Name: "web", Host: "web.example", State: "connected"}}, nil
}

func (g fakeGate) Use(server string) (string, error) {
	if g.err != nil {
		return "", g.err
	}
	if server == "s1" || server == "web" {
		return "s1", nil
	}
	return "", errors.New("not an allowed server")
}

type fakeRun struct{ lines []string }

func (f *fakeRun) RunLine(_ context.Context, id, app, line string) (audit.Result, error) {
	f.lines = append(f.lines, id+"|"+app+"|"+line)
	return audit.Result{Stdout: []byte("out")}, nil
}

type fakeServices struct{}

func (fakeServices) List(context.Context, string) ([]docker.Container, error) {
	return []docker.Container{{Name: "db", State: "running"}}, nil
}

func (fakeServices) Logs(context.Context, string, string) (docker.Logs, error) {
	var l docker.Logs
	for i := range 300 {
		l.Lines = append(l.Lines, docker.LogLine{Time: "t", Text: fmt.Sprint(i)})
	}
	return l, nil
}

type fakeUnits struct{}

func (fakeUnits) List(context.Context, string) ([]svc.Unit, error) { return []svc.Unit{{}}, nil }
func (fakeUnits) Status(context.Context, string, string) (svc.Status, error) {
	return svc.Status{}, nil
}

func (fakeUnits) Journal(context.Context, string, string) (svc.Journal, error) {
	var j svc.Journal
	for i := range 300 {
		j.Lines = append(j.Lines, fmt.Sprint(i))
	}
	return j, nil
}

type fakeMisc struct{}

func (fakeMisc) Mounts(context.Context, string) ([]disk.Mount, error) { return nil, nil }

type fakePorts struct{}

func (fakePorts) List(context.Context, string) (ports.List, error) { return ports.List{}, nil }

type fakeCron struct{}

func (fakeCron) List(context.Context, string) (cron.Table, error) { return cron.Table{}, nil }

type fakeNginx struct{}

func (fakeNginx) List(context.Context, string) ([]nginx.Site, error) { return nil, nil }

func deps(g Gate, r *fakeRun) Deps {
	return Deps{Gate: g, Run: r, Docker: fakeServices{}, Services: fakeUnits{}, Disk: fakeMisc{},
		Ports: fakePorts{}, Cron: fakeCron{}, Nginx: fakeNginx{}, AppVersion: "1.0.0"}
}

func call(t *testing.T, s *Server, name, args string) (string, error) {
	t.Helper()
	for _, tool := range s.Tools {
		if tool.Name == name {
			return tool.Call(context.Background(), json.RawMessage(args))
		}
	}
	t.Fatalf("no tool %s", name)
	return "", nil
}

func TestEveryToolIsListedWithASchema(t *testing.T) {
	s := NewServer(deps(fakeGate{}, &fakeRun{}))
	want := []string{"list_servers", "server_overview", "top_processes", "disk_usage", "containers",
		"container_logs", "service_status", "journal", "nginx_sites", "listening_ports", "cron_jobs"}
	if len(s.Tools) != len(want) {
		t.Fatalf("%d tools", len(s.Tools))
	}
	for i, tool := range s.Tools {
		if tool.Name != want[i] || tool.Description == "" || tool.Schema["type"] != "object" {
			t.Errorf("tool %d = %+v", i, tool)
		}
	}
}

// A refusal from the app (locked, off, not allowed) reaches no service.
func TestGateRefusesBeforeAnythingRuns(t *testing.T) {
	r := &fakeRun{}
	s := NewServer(deps(fakeGate{err: errors.New("Davish is locked")}, r))
	for _, tool := range s.Tools {
		if _, err := tool.Call(context.Background(), json.RawMessage(`{"server":"web","name":"db","unit":"x.service"}`)); err == nil || err.Error() != "Davish is locked" {
			t.Errorf("%s: %v", tool.Name, err)
		}
	}
	if len(r.lines) != 0 {
		t.Errorf("ran %v", r.lines)
	}
	s = NewServer(deps(fakeGate{}, r))
	if _, err := call(t, s, "disk_usage", `{"server":"other"}`); err == nil {
		t.Error("a server that is not allowed was read")
	}
}

func TestCommandsAreFixedAndLabelled(t *testing.T) {
	r := &fakeRun{}
	s := NewServer(deps(fakeGate{}, r))
	if _, err := call(t, s, "top_processes", `{"server":"web","sort":"mem; rm -rf /","limit":999}`); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t, s, "server_overview", `{"server":"web"}`); err != nil {
		t.Fatal(err)
	}
	if len(r.lines) != 2 {
		t.Fatalf("lines = %v", r.lines)
	}
	ps := r.lines[0]
	if !strings.HasPrefix(ps, "s1|mcp|ps ") || strings.Contains(ps, "rm") || !strings.Contains(ps, "--sort=-pcpu") || !strings.Contains(ps, "head -n 51") {
		t.Errorf("ps = %s", ps)
	}
	if !strings.HasPrefix(r.lines[1], "s1|mcp|uname -sr;") {
		t.Errorf("overview = %s", r.lines[1])
	}
}

func TestLogsAreCut(t *testing.T) {
	s := NewServer(deps(fakeGate{}, &fakeRun{}))
	out, err := call(t, s, "container_logs", `{"server":"web","name":"db"}`)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "\n"); n != defaultLines || !strings.HasSuffix(out, "t 299\n") {
		t.Errorf("%d lines, ending %q", n, out[len(out)-10:])
	}
	out, _ = call(t, s, "journal", `{"server":"web","unit":"x.service","lines":1000}`)
	if n := len(strings.Split(out, "\n")); n != maxLines || !strings.HasPrefix(out, "100\n") {
		t.Errorf("journal: %d lines from %q", n, out[:8])
	}
}

func TestBadArgumentsAreRefused(t *testing.T) {
	s := NewServer(deps(fakeGate{}, &fakeRun{}))
	if _, err := call(t, s, "containers", `[1,2]`); err == nil {
		t.Error("a list was taken as arguments")
	}
}
