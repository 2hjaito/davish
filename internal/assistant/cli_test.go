package assistant

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestRecordedHelpHasEverySwitch(t *testing.T) {
	b, err := os.ReadFile("testdata/claude-2.1.280-help.txt")
	if err != nil {
		t.Fatal(err)
	}
	if m := Missing(string(b)); len(m) != 0 {
		t.Errorf("missing %v", m)
	}
	old := strings.ReplaceAll(string(b), "--strict-mcp-config", "--strict-mcp-configs")
	if m := Missing(old); !slices.Equal(m, []string{"--strict-mcp-config"}) {
		t.Errorf("a longer switch counted: %v", m)
	}
}

func TestArgsUseOnlyRequiredSwitches(t *testing.T) {
	for _, a := range Args("/x/y.json") {
		if strings.HasPrefix(a, "--") && !slices.Contains(Required, a) {
			t.Errorf("%s is not in Required, so Check does not look for it", a)
		}
	}
	args := strings.Join(Args("/x/y.json"), " ")
	for _, want := range []string{`--tools  `, "--strict-mcp-config", "--setting-sources  ", "--permission-mode dontAsk", "--allowedTools mcp__davish "} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q: %s", want, args)
		}
	}
}

func program(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("execute bits")
	}
	home := t.TempDir()
	none := func(string) (string, error) { return "", errors.New("no") }
	if _, err := Find("", home, none); !errors.Is(err, ErrNotFound) {
		t.Errorf("empty home: %v", err)
	}
	local := filepath.Join(home, ".local", "bin", "claude")
	program(t, local)
	if p, err := Find("", home, none); err != nil || p != local {
		t.Errorf("Places: %q, %v", p, err)
	}
	onPath := filepath.Join(t.TempDir(), "claude")
	program(t, onPath)
	if p, _ := Find("", home, func(string) (string, error) { return onPath, nil }); p != onPath {
		t.Errorf("PATH first: %q", p)
	}
	if _, err := Find("claude", home, none); !errors.Is(err, ErrNotFound) {
		t.Errorf("a relative override was taken: %v", err)
	}
	plain := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Find(plain, home, none); !errors.Is(err, ErrNotFound) {
		t.Errorf("a file that is not a program was taken: %v", err)
	}
}

func TestEnvDropsTheTokenAndWidensPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	env := Env([]string{"HOME=/h", "PATH=/usr/bin" + sep + "/bin", tokenEnv + "=secret"}, "/opt/claude/bin/claude", "/h")
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "secret") {
		t.Error("the token was passed on")
	}
	var path string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	parts := filepath.SplitList(path)
	if len(parts) < 2 || parts[0] != filepath.Dir("/opt/claude/bin/claude") || !slices.Contains(parts, "/usr/bin") {
		t.Errorf("PATH = %q", path)
	}
}
