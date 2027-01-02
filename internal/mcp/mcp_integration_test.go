//go:build integration

package mcp_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/cron"
	"davish/internal/disk"
	"davish/internal/docker"
	"davish/internal/mcp"
	"davish/internal/nginx"
	"davish/internal/ports"
	"davish/internal/svc"
	"davish/internal/testsshd"
)

type discard struct{}

func (discard) Emit(string, any) {}

// The whole path an agent takes, on the test sshd: the bridge, the socket,
// the token, the gate and each read-only tool; every command it caused is
// in the command log as "mcp", and nothing else was run.
func TestAgentReadsTheTestServer(t *testing.T) {
	m, id := testsshd.Connect(t)
	log := audit.New(discard{})
	lab := mcp.Labeled{R: audit.NewRunner(audit.SSHSource(m), log)}
	d := docker.New(lab)
	d.UseConns(m)

	dir, err := os.MkdirTemp("", "dvm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	c := mcp.NewController(mcp.Env{
		ConfigDir: dir, SocketDir: dir,
		Locked: func() error { return nil },
		Servers: func() []mcp.ServerRef {
			return []mcp.ServerRef{
				{ID: id, Name: "test", Host: "127.0.0.1", State: string(m.State(id))},
				{ID: "other", Name: "not-allowed", State: string(conn.StateConnected)},
			}
		},
		Executable: "Davish", Log: slog.New(slog.DiscardHandler),
	}, mcp.Deps{
		Run: lab, Docker: d, Services: svc.New(lab), Disk: disk.New(lab, nil),
		Ports: ports.NewLister(lab), Cron: cron.New(lab, m), Nginx: nginx.New(lab, m, discard{}),
		AppVersion: "test",
	})
	t.Cleanup(c.Close)
	if _, err := c.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetServers([]string{id}); err != nil {
		t.Fatal(err)
	}

	calls := []struct{ name, args, want string }{
		{"list_servers", `{}`, `"name":"test"`},
		{"server_overview", `{"server":"test"}`, "MemTotal"},
		{"top_processes", `{"server":"test","sort":"mem","limit":5}`, "PID"},
		{"disk_usage", `{"server":"test"}`, `"`},
		{"containers", `{"server":"test"}`, ""},
		{"service_status", `{"server":"test"}`, "ssh"},
		{"service_status", `{"server":"test","unit":"ssh.service"}`, "active"},
		{"journal", `{"server":"test","unit":"ssh.service","lines":5}`, ""},
		{"nginx_sites", `{"server":"test"}`, ""},
		{"listening_ports", `{"server":"test"}`, "22"},
		{"cron_jobs", `{"server":"test"}`, ""},
		{"disk_usage", `{"server":"not-allowed"}`, "not a server the user allowed"},
	}
	var in bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n")
	for i, c := range calls {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": i + 1, "method": "tools/call",
			"params": map[string]any{"name": c.name, "arguments": json.RawMessage(c.args)}})
		in.Write(append(b, '\n'))
	}
	var out bytes.Buffer
	if code := mcp.Bridge(dir, &in, &out); code != 0 {
		t.Fatalf("bridge exit %d", code)
	}
	answers := map[int]string{}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var r struct {
			ID     int `json:"id"`
			Result struct {
				Content []struct{ Text string } `json:"content"`
				IsError bool                    `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(l), &r); err != nil {
			t.Fatalf("answer: %s", l)
		}
		if len(r.Result.Content) > 0 {
			answers[r.ID] = r.Result.Content[0].Text
		}
		if r.ID > 0 && r.ID < len(calls) && r.Result.IsError {
			t.Errorf("%s failed: %s", calls[r.ID-1].name, l)
		}
	}
	for i, c := range calls {
		got := answers[i+1]
		if !strings.Contains(got, c.want) {
			t.Errorf("%s %s = %.300s, want %q in it", c.name, c.args, got, c.want)
		}
	}
	entries := log.Entries()
	if len(entries) == 0 {
		t.Fatal("nothing in the command log")
	}
	for _, e := range entries {
		if e.App != mcp.App || e.ServerID != id || e.Mutating {
			t.Errorf("log entry = %+v", e)
		}
	}
}
