package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// shortDir is a temp folder with a path short enough for a unix socket
// (macOS allows 104 bytes; t.TempDir can be longer).
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "dvm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func startHost(t *testing.T) (*Host, string) {
	t.Helper()
	dir := shortDir(t)
	h := NewHost(dir, anyGate, slog.New(slog.DiscardHandler))
	if err := h.Start(nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Stop)
	return h, dir
}

func TestBridgeReachesTheApp(t *testing.T) {
	_, dir := startHost(t)
	if runtime.GOOS != "windows" {
		for _, name := range []string{SocketName, TokenName} {
			fi, err := os.Stat(filepath.Join(dir, name))
			if err != nil || fi.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s: %v, mode %v", name, err, fi.Mode())
			}
		}
	}
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"x":"y"}}}` + "\n")
	var out bytes.Buffer
	if code := Bridge(dir, in, &out); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(out.String(), `{\"x\":\"y\"}`) {
		t.Errorf("answer = %s", out.String())
	}
}

func TestWrongTokenIsClosed(t *testing.T) {
	_, dir := startHost(t)
	c, err := net.Dial("unix", filepath.Join(dir, SocketName))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close() //nolint:errcheck // test
	_, _ = c.Write([]byte(`{"token":"guess"}` + "\n" + `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n"))
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, _ := io.ReadAll(c)
	if len(b) != 0 {
		t.Errorf("answered without the token: %s", b)
	}
}

func TestBridgeWithoutTheApp(t *testing.T) {
	dir := shortDir(t)
	in := strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"initialize"}` + "\n" + `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	var out bytes.Buffer
	if code := Bridge(dir, in, &out); code != 1 {
		t.Errorf("exit %d", code)
	}
	sc := bufio.NewScanner(&out)
	var n int
	for sc.Scan() {
		n++
		var m map[string]any
		_ = json.Unmarshal(sc.Bytes(), &m)
		if e, _ := m["error"].(map[string]any); e == nil || e["message"] != NotRunning || m["id"] != float64(7) {
			t.Errorf("answer = %s", sc.Text())
		}
	}
	if n != 1 {
		t.Errorf("%d answers, want 1", n)
	}
}

func TestStopRemovesTheSocketAndToken(t *testing.T) {
	h, dir := startHost(t)
	h.Stop()
	for _, name := range []string{SocketName, TokenName} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", name, err)
		}
	}
	if h.Running() {
		t.Error("still running")
	}
	if err := h.Start(nil); err != nil { // and starts again, with a new token
		t.Fatal(err)
	}
}

func TestSecondHostIsBusy(t *testing.T) {
	_, dir := startHost(t)
	other := NewHost(dir, anyGate, slog.New(slog.DiscardHandler))
	if err := other.Start(nil); !errors.Is(err, ErrBusy) {
		t.Errorf("second start = %v", err)
	}
}

// anyGate builds the test server whatever the gate.
func anyGate(Gate) *Server { return testServer() }

// ask sends one tools/list through the bridge with token and says whether it was answered.
func ask(t *testing.T, dir, token string) bool {
	t.Helper()
	t.Setenv(TokenEnv, token)
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n")
	var out bytes.Buffer
	return Bridge(dir, in, &out) == 0 && strings.Contains(out.String(), `"tools"`)
}

func TestGrantWithoutTheFeature(t *testing.T) {
	dir := shortDir(t)
	h := NewHost(dir, anyGate, slog.New(slog.DiscardHandler))
	token, revoke, err := h.Grant(nil)
	if err != nil {
		t.Fatal(err)
	}
	if h.Running() {
		t.Error("a grant let outside agents in")
	}
	if !ask(t, dir, token) {
		t.Fatal("the granted token was refused")
	}
	if ask(t, dir, "guess") {
		t.Error("a wrong token was answered")
	}
	revoke()
	if ask(t, dir, token) {
		t.Error("a revoked token was answered")
	}
}

func TestStopKeepsGrants(t *testing.T) {
	h, dir := startHost(t)
	token, revoke, err := h.Grant(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	h.Stop()
	if _, err := os.Stat(filepath.Join(dir, TokenName)); !os.IsNotExist(err) {
		t.Error("the token file stayed")
	}
	if !ask(t, dir, token) {
		t.Error("stopping outside agents ended the grant")
	}
}

func TestGateFollowsTheToken(t *testing.T) {
	dir := shortDir(t)
	var got []Gate
	var mu sync.Mutex
	h := NewHost(dir, func(g Gate) *Server {
		mu.Lock()
		got = append(got, g)
		mu.Unlock()
		return testServer()
	}, slog.New(slog.DiscardHandler))
	outside := oneServer{id: "outside"}
	if err := h.Start(outside); err != nil {
		t.Fatal(err)
	}
	defer h.Stop()
	token, revoke, err := h.Grant(oneServer{id: "granted"})
	if err != nil {
		t.Fatal(err)
	}
	defer revoke()
	if !ask(t, dir, token) || !ask(t, dir, "") {
		t.Fatal("not answered")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0].(oneServer).id != "granted" || got[1].(oneServer).id != "outside" {
		t.Errorf("gates = %v", got)
	}
}
