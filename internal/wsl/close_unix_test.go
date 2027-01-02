//go:build unix

package wsl

import (
	"context"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Close ends the command: a watcher that stops must not leave a collector
// printing into nothing on the machine for ever.
func TestStreamCloseEndsTheCommand(t *testing.T) {
	dir := t.TempDir()
	pidFile := dir + "/pid"
	sh := testShell("Ubuntu")
	sh.stream = (&localStream{script: "echo $$ > " + pidFile + "; while :; do echo x; sleep 0.05; done"}).fn()
	st, err := sh.Stream(context.Background(), "sh -s", nil)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 8)
	if _, err := st.Read(buf); err != nil {
		t.Fatal(err)
	}
	pid := pidOf(t, pidFile)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for alive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d still running after Close", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func pidOf(t *testing.T, file string) int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, err := os.ReadFile(file) //nolint:gosec // a test's own file
		if err == nil {
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err == nil {
				return pid
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no pid in %s: %v", file, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// alive reports whether pid is still a running process.
func alive(pid int) bool {
	if process, err := os.FindProcess(pid); err == nil {
		return process.Signal(syscall.Signal(0)) == nil
	}
	return false
}
