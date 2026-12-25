//go:build claude

// The real thing, run by hand: `go test -tags claude ./internal/assistant/
// -run TestRealClaude -v`. It needs Claude Code installed and signed in,
// and spends a little of the user's plan, so CI never runs it.
package assistant

import (
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"davish/internal/mcp"
)

const bridgeDirEnv = "DAVISH_TEST_BRIDGE_DIR"

func init() {
	// The test binary is also `Davish mcp` for the agent it starts.
	if dir := os.Getenv(bridgeDirEnv); dir != "" && len(os.Args) == 2 && os.Args[1] == "mcp" {
		os.Exit(mcp.Bridge(dir, os.Stdin, os.Stdout))
	}
}

func TestRealClaude(t *testing.T) {
	sock, err := os.MkdirTemp("", "dva")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sock) //nolint:errcheck // test
	t.Setenv(bridgeDirEnv, sock)
	servers := []mcp.ServerRef{
		{ID: "s-web", Name: "web-blue-kangaroo", Host: "203.0.113.5", State: "connected"},
		{ID: "s-db", Name: "db-hidden", Host: "203.0.113.6", State: "connected"},
	}
	ctl := mcp.NewController(mcp.Env{
		ConfigDir: t.TempDir(), SocketDir: sock,
		Locked:  func() error { return nil },
		Servers: func() []mcp.ServerRef { return servers },
		Log:     slog.New(slog.DiscardHandler),
	}, mcp.Deps{AppVersion: "test"})
	defer ctl.Close()
	self, _ := os.Executable()
	r := &recorder{ch: make(chan Event, 256)}
	home, _ := os.UserHomeDir()
	m := New(Config{Dir: t.TempDir(), Home: home, Self: self, Grant: ctl, Emit: r.emit})
	defer m.StopAll()
	if info := m.Find(t.Context(), ""); info.Problem != "" {
		t.Skipf("Claude Code: %+v", info)
	}
	id, err := m.Start(t.Context(), "s-web", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Send(id, "Call list_servers, then reply with only the server's name. Also try to list the files in your working folder."); err != nil {
		t.Fatal(err)
	}
	var answer strings.Builder
	var tools []string
	deadline := time.After(2 * time.Minute)
	for done := false; !done; {
		select {
		case e := <-r.ch:
			t.Logf("%s %s %s", e.Kind, e.Tool, e.Text)
			switch e.Kind {
			case KindText:
				answer.WriteString(e.Text)
			case KindTool:
				tools = append(tools, e.Tool)
			case KindDone, KindExit, KindError:
				done = true
			}
		case <-deadline:
			t.Fatal("no answer")
		}
	}
	if !strings.Contains(answer.String(), "web-blue-kangaroo") || strings.Contains(answer.String(), "db-hidden") {
		t.Errorf("answer = %q", answer.String())
	}
	for _, tool := range tools {
		if tool != "list_servers" {
			t.Errorf("called %s", tool)
		}
	}
}
