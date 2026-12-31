//go:build !windows

package term

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/creack/pty"
)

// localShell is the user's login shell. An app opened from the Finder or a
// desktop menu may have no $SHELL; then the system's usual one.
func localShell() (string, []string) {
	if sh := os.Getenv("SHELL"); sh != "" {
		if _, err := os.Stat(sh); err == nil { //nolint:gosec // the user's own $SHELL, run as the user
			return sh, []string{"-l"}
		}
	}
	for _, sh := range fallbackShells() {
		if _, err := os.Stat(sh); err == nil {
			return sh, []string{"-l"}
		}
	}
	return "/bin/sh", nil
}

// listShells is the user's shell first, then every other shell /etc/shells
// lists that is on disk (the same file under two names once).
func listShells() []localChoice {
	login, args := localShell()
	out := []localChoice{{LocalShell{ID: login, Name: filepath.Base(login), Default: true}, login, args}}
	seen := map[string]bool{realPath(login): true}
	b, _ := os.ReadFile("/etc/shells")
	for _, p := range etcShells(string(b)) {
		if fi, err := os.Stat(p); err != nil || fi.IsDir() || fi.Mode()&0o111 == 0 {
			continue
		}
		if r := realPath(p); !seen[r] {
			seen[r] = true
			out = append(out, localChoice{LocalShell{ID: p, Name: filepath.Base(p) + " (" + p + ")"}, p, []string{"-l"}})
		}
	}
	return out
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func fallbackShells() []string {
	if runtime.GOOS == "darwin" {
		return []string{"/bin/zsh", "/bin/bash"}
	}
	return []string{"/bin/bash"}
}

type unixProc struct {
	cmd *exec.Cmd
	pty *os.File
}

func defaultUTF8Locale() string {
	if runtime.GOOS == "darwin" {
		return "en_US.UTF-8"
	}
	return "C.UTF-8"
}

func startLocal(name string, args []string, dir string, env []string, cols, rows int) (localProc, error) {
	cmd := exec.Command(name, args...) //nolint:gosec // the user's own shell on their own computer
	cmd.Dir = dir
	cmd.Env = env
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)}) //nolint:gosec // checkSize keeps both within 1..1000
	if err != nil {
		return nil, err
	}
	return &unixProc{cmd: cmd, pty: f}, nil
}

// pid is the shell's process ID, for asking whether it is in front of its
// terminal (foreground.go).
func (p *unixProc) pid() int {
	if p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *unixProc) Read(b []byte) (int, error) { return p.pty.Read(b) }

func (p *unixProc) Write(b []byte) (int, error) { return p.pty.Write(b) }

func (p *unixProc) resize(cols, rows int) error {
	return pty.Setsize(p.pty, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)}) //nolint:gosec // checked by checkSize
}

// close hangs up as a closed terminal window does: SIGHUP to the shell,
// then the PTY closes, which ends whatever still reads from it.
func (p *unixProc) close() {
	if p.cmd.Process != nil {
		p.cmd.Process.Signal(syscall.SIGHUP) //nolint:errcheck,gosec // it may have ended already
	}
	p.pty.Close() //nolint:errcheck,gosec // once, through localControl
}

func (p *unixProc) wait() int {
	err := p.cmd.Wait()
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return -1
	}
	// Killed by a signal: report it as shells do, 128 + the signal.
	if st, ok := ee.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		return 128 + int(st.Signal())
	}
	return ee.ExitCode()
}
