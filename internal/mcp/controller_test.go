package mcp

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type world struct {
	locked  error
	servers []ServerRef
}

func newController(t *testing.T, w *world) (*Controller, string, string) {
	t.Helper()
	cfgDir, sockDir := t.TempDir(), shortDir(t)
	c := NewController(Env{
		ConfigDir: cfgDir, SocketDir: sockDir,
		Locked:     func() error { return w.locked },
		Servers:    func() []ServerRef { return w.servers },
		Executable: "/Applications/Davish.app/Contents/MacOS/Davish",
		Log:        slog.New(slog.DiscardHandler),
	}, deps(nil, &fakeRun{}))
	t.Cleanup(c.Close)
	return c, cfgDir, sockDir
}

func TestOffByDefault(t *testing.T) {
	w := &world{}
	c, _, sock := newController(t, w)
	st := c.Status()
	if st.Enabled || st.Running || len(st.Servers) != 0 {
		t.Errorf("status = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(sock, SocketName)); !os.IsNotExist(err) {
		t.Error("a socket is open while MCP is off")
	}
	if _, err := c.Servers(); err == nil {
		t.Error("servers listed while off")
	}
}

func TestGate(t *testing.T) {
	w := &world{servers: []ServerRef{
		{ID: "a", Name: "web", State: "connected"},
		{ID: "b", Name: "db", State: "disconnected"},
		{ID: "c", Name: "secret", State: "connected"},
	}}
	c, cfgDir, _ := newController(t, w)
	if _, err := c.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetServers([]string{"b", "a", "a"}); err != nil {
		t.Fatal(err)
	}
	list, err := c.Servers()
	if err != nil || len(list) != 2 {
		t.Fatalf("allowed = %v, %v", list, err)
	}
	if id, err := c.Use("web"); err != nil || id != "a" {
		t.Errorf("by name = %q %v", id, err)
	}
	if _, err := c.Use("c"); err == nil {
		t.Error("a server not allowed was let through")
	}
	if _, err := c.Use("db"); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Errorf("a disconnected server = %v", err)
	}
	w.locked = errors.New("locked")
	if _, err := c.Use("a"); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("while locked = %v", err)
	}
	w.locked = nil

	// The choice is saved and read back; off closes the socket.
	b, _ := os.ReadFile(filepath.Join(cfgDir, ConfigName)) //nolint:gosec // a test folder
	if !bytes.Contains(b, []byte(`"enabled": true`)) || !bytes.Contains(b, []byte(`"a",`)) {
		t.Errorf("mcp.json = %s", b)
	}
	again := loadConfig(cfgDir, slog.New(slog.DiscardHandler))
	if !again.Enabled || len(again.Servers) != 2 {
		t.Errorf("read back = %+v", again)
	}
	if st, _ := c.SetEnabled(false); st.Running {
		t.Error("still running after off")
	}
	if _, err := c.Use("a"); err == nil {
		t.Error("used while off")
	}
}

func TestABrokenConfigStaysOff(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ConfigName), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg := loadConfig(dir, slog.New(slog.DiscardHandler)); cfg.Enabled {
		t.Error("a broken mcp.json turned MCP on")
	}
}

func TestGrantOpensOneServer(t *testing.T) {
	w := &world{servers: []ServerRef{
		{ID: "a", Name: "web", State: "connected"},
		{ID: "b", Name: "db", State: "connected"},
		{ID: "c", Name: "off", State: "disconnected"},
	}}
	c, _, sock := newController(t, w)
	// MCP stays off: a grant does not need it and does not turn it on.
	_, revoke, err := c.Grant("a")
	if err != nil {
		t.Fatal(err)
	}
	if st := c.Status(); st.Enabled || st.Running {
		t.Errorf("status = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(sock, TokenName)); !os.IsNotExist(err) {
		t.Error("a grant wrote the outside agents' token")
	}
	g := oneServer{c: c, id: "a"}
	list, err := g.Servers()
	if err != nil || len(list) != 1 || list[0].ID != "a" {
		t.Errorf("servers = %v, %v", list, err)
	}
	for _, s := range []string{"a", "web"} {
		if id, err := g.Use(s); err != nil || id != "a" {
			t.Errorf("Use(%q) = %q, %v", s, id, err)
		}
	}
	for _, s := range []string{"b", "db", "", "c"} {
		if _, err := g.Use(s); err == nil {
			t.Errorf("Use(%q) allowed", s)
		}
	}
	if _, err := (oneServer{c: c, id: "c"}).Use("c"); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Errorf("disconnected = %v", err)
	}
	w.locked = errors.New("locked")
	if _, err := g.Use("a"); err == nil {
		t.Error("used while locked")
	}
	if _, err := g.Servers(); err == nil {
		t.Error("listed while locked")
	}
	revoke()
	revoke() // twice is fine
	if _, err := os.Stat(filepath.Join(sock, SocketName)); !os.IsNotExist(err) {
		t.Error("the socket stayed open after the last grant")
	}
}
