//go:build windows

package conn

import (
	"errors"
	"io"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// The Windows agent's pipe answers ERROR_PIPE_BUSY to every client but one,
// and Connect all asks four times at once. That is a queue to wait in, not a
// failure to report (#666).
func TestAgentDialWaitsOutABusyPipe(t *testing.T) {
	oldDial, oldPause := agentDial, agentBusyPause
	agentBusyPause = 0
	t.Cleanup(func() { agentDial, agentBusyPause = oldDial, oldPause })

	var tries int
	agentDial = func() (io.ReadWriteCloser, error) {
		tries++
		if tries < 3 {
			// The error os.Open hands back for a pipe with no free instance.
			return nil, &os.PathError{Op: "open", Path: `\\.\pipe\openssh-ssh-agent`, Err: windows.ERROR_PIPE_BUSY}
		}
		return nil, errors.New("no agent in this test")
	}
	if _, err := agentDialWaited(); err == nil || pipeBusy(err) {
		t.Fatalf("err = %v; want the last non-busy error", err)
	}
	if tries != 3 {
		t.Fatalf("dialed %d times; want 3 — a busy pipe is retried, another error is not", tries)
	}

	// A pipe that is not there at all is not worth waiting five seconds for.
	tries = 0
	agentDial = func() (io.ReadWriteCloser, error) {
		tries++
		return nil, &os.PathError{Op: "open", Path: `\\.\pipe\openssh-ssh-agent`, Err: windows.ERROR_FILE_NOT_FOUND}
	}
	if _, err := agentDialWaited(); err == nil {
		t.Fatal("want an error")
	}
	if tries != 1 {
		t.Fatalf("dialed %d times; want 1", tries)
	}
}
