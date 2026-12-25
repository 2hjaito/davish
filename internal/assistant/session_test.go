package assistant

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/events"
	"davish/internal/lock"
)

// The test binary stands in for Claude Code when fakeEnv is set: it answers
// --version and --help, writes its arguments and MCP config to fakeLog, and
// plays a turn for every question on stdin.
const (
	fakeEnv = "DAVISH_FAKE_CLAUDE"
	fakeLog = "DAVISH_FAKE_LOG"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeEnv); mode != "" {
		os.Exit(fakeClaude(mode))
	}
	os.Exit(m.Run())
}

func fakeClaude(mode string) int {
	switch os.Args[1] {
	case "--version":
		fmt.Println("9.9.9 (Claude Code)")
		return 0
	case "--help":
		if mode == "old" {
			fmt.Println("--print --tools")
			return 0
		}
		fmt.Println(strings.Join(Required, "\n"))
		return 0
	}
	cfgPath := os.Args[slices.Index(os.Args, "--mcp-config")+1]
	cfg, _ := os.ReadFile(cfgPath) //nolint:gosec // the test's own file
	cwd, _ := os.Getwd()
	record, _ := json.Marshal(map[string]any{"args": os.Args[1:], "config": string(cfg), "cwd": cwd, "env": os.Environ()})
	_ = os.WriteFile(os.Getenv(fakeLog), record, 0o600) //nolint:gosec // the test's own file
	out := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Println(string(b))
	}
	tools := []string{"mcp__davish__list_servers"}
	if mode == "bash" {
		tools = append(tools, "Bash")
	}
	if mode == "hang" {
		time.Sleep(time.Minute)
		return 0
	}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(nil, 1<<20)
	// Like Claude Code, it says what it has once the first question arrives.
	for first := true; sc.Scan(); first = false {
		if first {
			out(map[string]any{"type": "system", "subtype": "init", "tools": tools})
		}
		var q struct {
			Message struct{ Content string } `json:"message"`
		}
		_ = json.Unmarshal(sc.Bytes(), &q)
		out(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "you asked: " + q.Message.Content},
		}}})
		out(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "ok"})
	}
	if mode == "fail" {
		fmt.Fprintln(os.Stderr, "Error: not logged in · Please run /login")
		return 1
	}
	return 0
}

type fakeGrant struct {
	mu      sync.Mutex
	granted []string
	revoked int
}

func (g *fakeGrant) Grant(serverID string) (string, func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.granted = append(g.granted, serverID)
	var once sync.Once
	return "tok-" + serverID, func() {
		once.Do(func() {
			g.mu.Lock()
			g.revoked++
			g.mu.Unlock()
		})
	}, nil
}

type recorder struct {
	mu sync.Mutex
	ev []Event
	ch chan Event
}

func (r *recorder) emit(e Event) {
	r.mu.Lock()
	r.ev = append(r.ev, e)
	r.mu.Unlock()
	r.ch <- e
}

// next waits for an event of kind.
func (r *recorder) next(t *testing.T, kind string) Event {
	t.Helper()
	for {
		select {
		case e := <-r.ch:
			if e.Kind == kind {
				return e
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no %s event", kind)
		}
	}
}

type fixture struct {
	m     *Manager
	g     *fakeGrant
	r     *recorder
	dir   string
	log   string
	exe   string
	start func(server string) string
}

func newFixture(t *testing.T, mode string) *fixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Claude Code is the test binary run by path")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{g: &fakeGrant{}, r: &recorder{ch: make(chan Event, 64)}, dir: t.TempDir(), exe: exe}
	f.log = filepath.Join(t.TempDir(), "run.json")
	f.m = New(Config{
		Dir: f.dir, Home: t.TempDir(), Self: "/Applications/Davish.app/Contents/MacOS/Davish",
		Grant: f.g, Emit: f.r.emit,
		Environ: func() []string {
			return append(os.Environ(), fakeEnv+"="+mode, fakeLog+"="+f.log, tokenEnv+"=leaked")
		},
	})
	t.Cleanup(f.m.StopAll)
	f.start = func(server string) string {
		t.Helper()
		id, err := f.m.Start(t.Context(), server, exe)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	return f
}

func (f *fixture) record(t *testing.T) (args []string, config, cwd string, env []string) {
	t.Helper()
	var rec struct {
		Args   []string
		Config string
		Cwd    string
		Env    []string
	}
	b, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	return rec.Args, rec.Config, rec.Cwd, rec.Env
}

func TestConversation(t *testing.T) {
	f := newFixture(t, "ok")
	id := f.start("srv-1")
	question := `why "slow"? $(rm -rf /) ; reboot`
	if err := f.m.Send(id, question); err != nil {
		t.Fatal(err)
	}
	text := f.r.next(t, KindText)
	if text.Session != id || !strings.Contains(text.Text, question) || !strings.Contains(text.Text, `"srv-1"`) {
		t.Errorf("first answer = %+v", text)
	}
	f.r.next(t, KindDone)
	if err := f.m.Send(id, "and now?"); err != nil {
		t.Fatal(err)
	}
	if second := f.r.next(t, KindText); strings.Contains(second.Text, "srv-1") {
		t.Errorf("the server was named again: %q", second.Text)
	}

	args, config, cwd, env := f.record(t)
	if !slices.Equal(args, Args(args[slices.Index(args, "--mcp-config")+1])) {
		t.Errorf("args = %q", args)
	}
	if strings.Contains(strings.Join(args, " "), "slow") {
		t.Error("the question reached the command line")
	}
	if !strings.Contains(config, `"DAVISH_MCP_TOKEN":"tok-srv-1"`) || !strings.Contains(config, `"args":["mcp"]`) {
		t.Errorf("config = %s", config)
	}
	if resolved, _ := filepath.EvalSymlinks(filepath.Join(f.dir, "work")); cwd != resolved && cwd != filepath.Join(f.dir, "work") {
		t.Errorf("cwd = %s", cwd)
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, tokenEnv+"=") {
			t.Errorf("the agent got %s", kv)
		}
	}
	cfgFile := filepath.Join(f.dir, id+".mcp.json")
	if fi, err := os.Stat(cfgFile); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("config file: %v %v", fi, err)
	}

	f.m.Stop(id)
	if e := f.r.next(t, KindExit); e.Failed {
		t.Errorf("exit = %+v", e)
	}
	if _, err := os.Stat(cfgFile); !os.IsNotExist(err) {
		t.Error("the config with the token stayed")
	}
	if f.g.revoked != 1 || !slices.Equal(f.g.granted, []string{"srv-1"}) {
		t.Errorf("grants %v, revoked %d", f.g.granted, f.g.revoked)
	}
	if err := f.m.Send(id, "again"); err == nil {
		t.Error("sent to an ended conversation")
	}
}

func TestQuestionLimits(t *testing.T) {
	f := newFixture(t, "ok")
	id := f.start("s")
	for _, q := range []string{"", "   ", strings.Repeat("x", MaxQuestion+1)} {
		if err := f.m.Send(id, q); err == nil {
			t.Errorf("sent %d bytes", len(q))
		}
	}
}

func TestOtherToolsStopTheAgent(t *testing.T) {
	f := newFixture(t, "bash")
	if err := f.m.Send(f.start("s"), "hi"); err != nil {
		t.Fatal(err)
	}
	if e := f.r.next(t, KindError); !strings.Contains(e.Text, "Bash") {
		t.Errorf("error = %+v", e)
	}
	f.r.next(t, KindExit)
	if f.g.revoked != 1 {
		t.Error("the grant outlived the agent")
	}
}

func TestStopKillsAHungAgent(t *testing.T) {
	f := newFixture(t, "hang")
	id := f.start("s")
	began := time.Now()
	f.m.Stop(id)
	if time.Since(began) > stopWait+5*time.Second {
		t.Error("Stop waited too long")
	}
	f.r.next(t, KindExit)
}

func TestFailedExitSaysWhy(t *testing.T) {
	f := newFixture(t, "fail")
	id := f.start("s")
	if err := f.m.Send(id, "hi"); err != nil {
		t.Fatal(err)
	}
	f.r.next(t, KindReady)
	f.m.Stop(id)
	if e := f.r.next(t, KindExit); !e.Failed || !strings.Contains(e.Text, "/login") {
		t.Errorf("exit = %+v", e)
	}
}

func TestLockEndsEveryConversation(t *testing.T) {
	f := newFixture(t, "ok")
	f.start("a")
	f.start("b")
	f.m.Observe(events.LockState, lock.State{Locked: false})
	f.m.Observe(events.ConnStatus, nil)
	f.m.Observe(events.LockState, lock.State{Locked: true})
	f.r.next(t, KindExit)
	f.r.next(t, KindExit)
	if f.g.revoked != 2 {
		t.Errorf("revoked %d", f.g.revoked)
	}
}

func TestOldClaudeIsRefused(t *testing.T) {
	f := newFixture(t, "old")
	if _, err := f.m.Start(t.Context(), "s", f.exe); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Errorf("start = %v", err)
	}
	if len(f.g.granted) != 0 {
		t.Error("a grant was made for a refused program")
	}
	if info := f.m.Find(t.Context(), f.exe); info.Problem != "unsupported" || info.Version != "9.9.9 (Claude Code)" {
		t.Errorf("info = %+v", info)
	}
}
