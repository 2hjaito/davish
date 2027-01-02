package sysmon

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/platform"
)

// localShell is a host this machine can be: the line a real host is given,
// run by this machine's sh over a pipe. A test uses it where the app has an
// SSH server or a WSL distribution, since it has neither: what the collector
// does with the stream — read a snapshot every pace, parse it, rate it — is
// the same either way.
type localShell struct {
	// run and stream, when set, answer instead of this machine.
	run    func(ctx context.Context, line string, stdin []byte) (audit.Result, error)
	stream func(ctx context.Context, line string, stdin []byte) (*audit.Stream, error)
}

func (s localShell) Run(ctx context.Context, line string, stdin []byte) (audit.Result, error) {
	if s.run != nil {
		return s.run(ctx, line, stdin)
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", line) //nolint:gosec // the line comes from the test
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code, err = exit.ExitCode(), nil
	}
	if err != nil {
		return audit.Result{}, err
	}
	return audit.Result{Stdout: out.Bytes(), Stderr: errOut.Bytes(), Exit: code}, nil
}

func (s localShell) Stream(ctx context.Context, line string, stdin []byte) (*audit.Stream, error) {
	if s.stream != nil {
		return s.stream(ctx, line, stdin)
	}
	ctx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(ctx, "sh", "-c", line) //nolint:gosec // the line comes from the test
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	tail := audit.NewTail(4096)
	cmd.Stderr = tail
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	go func() {
		err := cmd.Wait()
		pw.CloseWithError(err) //nolint:errcheck,gosec // EOF, or why it broke
	}()
	return audit.NewStream(pr, tail, cancel), nil
}

// absentShell is a host that runs nothing and says so.
type absentShell struct{}

func (absentShell) Run(context.Context, string, []byte) (audit.Result, error) {
	return audit.Result{}, errors.New("this host runs nothing")
}

func (absentShell) Stream(context.Context, string, []byte) (*audit.Stream, error) {
	return nil, errors.New("this host runs nothing")
}

// shellHosts is a HostSource of one shell, on the OS a test says.
type shellHosts struct {
	shell audit.Shell
	os    platform.OS
}

func (h shellHosts) Shell(string) (audit.Shell, error) { return h.shell, nil }

func (h shellHosts) WaitPlatform(context.Context, string) platform.OS { return h.os }

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// shAvailable reports whether this machine has an sh for localShell to run:
// a Windows CI machine has not, and the collector scripts are POSIX.
func shAvailable(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on this machine")
	}
}

// A host reached without SSH — a WSL distribution of this computer — keeps a
// collector running through its shell, and readings arrive: memory, disks and
// interfaces parsed out of the same script a server runs.
func TestMonitorGetsReadingsFromAHostWithoutSSH(t *testing.T) {
	shAvailable(t)
	rec := &tickRecorder{}
	s := New(shellHosts{shell: localShell{}, os: platform.Linux}, rec, testLog(), Options{RetryEvery: time.Millisecond})
	defer s.Close()
	s.Watch("wsl")

	deadline := time.Now().Add(30 * time.Second)
	for {
		rec.mu.Lock()
		n := len(rec.ticks)
		var tick Tick
		if n > 0 {
			tick = rec.ticks[n-1]
		}
		rec.mu.Unlock()
		if n > 0 {
			if tick.ServerID != "wsl" || tick.MemTotal == 0 || tick.Uptime <= 0 {
				t.Fatalf("tick = %+v", tick)
			}
			if len(tick.Mounts) == 0 || tick.Mounts[0].Path != "/" || tick.Mounts[0].Size == 0 {
				t.Errorf("mounts = %+v; want this machine's root measured", tick.Mounts)
			}
			if len(tick.Ifaces) == 0 {
				t.Errorf("interfaces = %+v; want the host's", tick.Ifaces)
			}
			if tick.MemUsed == 0 || tick.MemUsed >= tick.MemTotal {
				t.Errorf("memUsed = %d of %d", tick.MemUsed, tick.MemTotal)
			}
			return
		}
		if time.Now().After(deadline) {
			rec.mu.Lock()
			t.Fatalf("no readings: ticks %d, status %+v", len(rec.ticks), rec.status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A host whose collector says nothing but an error — a distribution without
// the tools, a shell that is not there — is reported with that text, not left
// waiting for a reading that will never come.
func TestMonitorReportsTheReasonInsteadOfWaiting(t *testing.T) {
	reason := "sh: 1: systemctl: not found"
	silent := localShell{stream: func(_ context.Context, _ string, _ []byte) (*audit.Stream, error) {
		tail := audit.NewTail(1024)
		_, _ = tail.Write([]byte(reason + "\n"))
		pr, pw := io.Pipe()
		_ = pw.Close() // the command is over before it printed anything
		return audit.NewStream(pr, tail, func() {}), nil
	}}
	rec := &tickRecorder{}
	s := New(shellHosts{shell: silent, os: platform.Linux}, rec, testLog(), Options{RetryEvery: time.Millisecond})
	defer s.Close()
	s.Watch("srv")

	deadline := time.Now().Add(5 * time.Second)
	for {
		rec.mu.Lock()
		var st Status
		if len(rec.status) > 0 {
			st = rec.status[len(rec.status)-1]
		}
		rec.mu.Unlock()
		if st.ServerID == "srv" && st.State == StateError {
			if !strings.Contains(st.Message, "systemctl: not found") {
				t.Fatalf("status message = %q; want the command's own words", st.Message)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no status: %+v", rec.status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A host whose shell cannot keep a command running says that, rather than
// spawning a shell every few seconds for ever.
func TestMonitorRefusesAHostThatCannotKeepACollector(t *testing.T) {
	rec := &tickRecorder{}
	s := New(shellHosts{shell: noStreamShell{}, os: platform.Linux}, rec, testLog(), Options{RetryEvery: time.Millisecond})
	defer s.Close()
	s.Watch("srv")

	deadline := time.Now().Add(5 * time.Second)
	for {
		rec.mu.Lock()
		var st Status
		if len(rec.status) > 0 {
			st = rec.status[len(rec.status)-1]
		}
		rec.mu.Unlock()
		if st.State == StateError {
			if !strings.Contains(st.Message, "cannot keep a collector running") {
				t.Fatalf("status message = %q", st.Message)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no status: %+v", rec.status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// noStreamShell runs one-shot lines and cannot keep one running: it is a
// Shell, but not a Streamer.
type noStreamShell struct{}

func (noStreamShell) Run(context.Context, string, []byte) (audit.Result, error) {
	return audit.Result{}, nil
}
