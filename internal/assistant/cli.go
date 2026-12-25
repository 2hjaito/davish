// Package assistant runs the user's own Claude Code CLI as the Assistant
// app's agent (ADR 0049): no API key, no provider of Davish's own. The agent
// gets no built-in tool, only Davish's read-only MCP tools for the one
// server of the conversation, through a token the app grants.
package assistant

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ErrNotFound means no Claude Code program was found.
var ErrNotFound = errors.New("assistant: Claude Code is not installed")

// ErrUnsupported means the program found lacks a switch Davish needs to
// keep the agent read-only; Davish refuses to run it rather than run it
// with fewer limits.
var ErrUnsupported = errors.New("assistant: this Claude Code is too old")

// Required are the switches Args relies on; Check refuses a program whose
// help does not list every one.
var Required = []string{
	"--print", "--input-format", "--output-format", "--verbose", "--tools",
	"--mcp-config", "--strict-mcp-config", "--allowedTools", "--permission-mode",
	"--setting-sources", "--no-session-persistence", "--disable-slash-commands",
	"--append-system-prompt",
}

// Places is where Claude Code installs, besides PATH: an app opened from
// the Finder or the Start menu does not have the login shell's PATH.
func Places(home, goos string) []string {
	if goos == "windows" {
		appData := os.Getenv("APPDATA")
		return []string{
			filepath.Join(home, ".local", "bin", "claude.exe"),
			filepath.Join(home, ".claude", "local", "claude.exe"),
			filepath.Join(appData, "npm", "claude.cmd"),
		}
	}
	return []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
		filepath.Join(home, ".npm-global", "bin", "claude"),
		"/usr/bin/claude",
	}
}

// Find returns the program to run: override when given (it must be an
// absolute path to a program), else claude on PATH, else the first of
// Places that is a program.
func Find(override, home string, lookPath func(string) (string, error)) (string, error) {
	if override != "" {
		if !filepath.IsAbs(override) || !isProgram(override) {
			return "", fmt.Errorf("%w: %s is not a program", ErrNotFound, override)
		}
		return override, nil
	}
	if p, err := lookPath("claude"); err == nil && filepath.IsAbs(p) && isProgram(p) {
		return p, nil
	}
	for _, p := range Places(home, runtime.GOOS) {
		if isProgram(p) {
			return p, nil
		}
	}
	return "", ErrNotFound
}

func isProgram(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	return runtime.GOOS == "windows" || fi.Mode().Perm()&0o111 != 0
}

// checkTimeout bounds `claude --help` and `--version`.
const checkTimeout = 15 * time.Second

// Check runs the program's --version and --help, returning its version
// line, and ErrUnsupported when a switch in Required is missing.
func Check(ctx context.Context, exe string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	run := func(arg string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, exe, arg) //nolint:gosec // the user's own Claude Code, constant argument
		cmd.Env = env
		hide(cmd)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		return out.Bytes(), err
	}
	ver, err := run("--version")
	if err != nil {
		return "", fmt.Errorf("assistant: %s --version: %w", filepath.Base(exe), err)
	}
	help, err := run("--help")
	if err != nil {
		return "", fmt.Errorf("assistant: %s --help: %w", filepath.Base(exe), err)
	}
	version := firstLine(string(ver))
	if missing := Missing(string(help)); len(missing) > 0 {
		return version, fmt.Errorf("%w (%s lacks %s)", ErrUnsupported, version, strings.Join(missing, ", "))
	}
	return version, nil
}

// Missing lists the switches of Required that help does not mention.
func Missing(help string) []string {
	var out []string
	for _, f := range Required {
		if !hasFlag(help, f) {
			out = append(out, f)
		}
	}
	return out
}

// hasFlag finds f as a whole switch, so --tools does not match --toolsx.
func hasFlag(help, f string) bool {
	for i := 0; ; {
		j := strings.Index(help[i:], f)
		if j < 0 {
			return false
		}
		end := i + j + len(f)
		if end == len(help) || !isFlagChar(help[end]) {
			return true
		}
		i = end
	}
}

func isFlagChar(c byte) bool {
	return c == '-' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

// Env is the agent's environment: the app's, with the program's own folder
// and the usual install folders on PATH, so a Claude Code installed through
// npm finds node.
func Env(base []string, exe, home string) []string {
	extra := []string{filepath.Dir(exe)}
	if runtime.GOOS != "windows" {
		extra = append(extra, filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin")
	}
	out := make([]string, 0, len(base)+1)
	path := ""
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		switch {
		case strings.EqualFold(k, "PATH"):
			path = v
		case k == tokenEnv:
			// never passed on: the token goes only to the MCP bridge
		default:
			out = append(out, kv)
		}
	}
	parts := append(extra, filepath.SplitList(path)...)
	return append(out, "PATH="+strings.Join(parts, string(os.PathListSeparator)))
}
