package wsl

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/platform"
	"davish/internal/sysmon"
)

// localRun is the Runner of a Shell whose wsl.exe is this machine's sh: the
// line wsl.exe would run, run with the script on stdin.
func localRun(ctx context.Context, args []string, stdin []byte) ([]byte, []byte, int, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", args[len(args)-1]) //nolint:gosec // the line is the app's own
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
		return out.Bytes(), errOut.Bytes(), -1, err
	}
	return out.Bytes(), errOut.Bytes(), code, nil
}

// localDistro is a Shell in a distribution this machine can be: every line
// goes to its sh instead of to wsl.exe. It is as far as a test can go without
// Windows — what it does prove is that Monitor's collector, its scripts and
// its parser work through the distribution shell and not only over SSH.
func localDistro(t *testing.T) *Shell {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh on this machine")
	}
	sh := testShell("Ubuntu-22.04")
	sh.run = localRun
	sh.stream = (&localStream{}).fn()
	return sh
}

// oneHost is a HostSource that answers with one distribution, Linux.
type oneHost struct{ shell *Shell }

func (h oneHost) Shell(string) (audit.Shell, error) { return h.shell, nil }

func (h oneHost) WaitPlatform(context.Context, string) platform.OS { return platform.Linux }

type eventLog struct {
	mu     sync.Mutex
	ticks  []sysmon.Tick
	status []sysmon.Status
}

func (r *eventLog) Emit(name string, payload any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case events.SysmonTick:
		r.ticks = append(r.ticks, payload.(sysmon.Tick))
	case events.SysmonStatus:
		r.status = append(r.status, payload.(sysmon.Status))
	}
}

// Monitor on a WSL host reads readings there: the collector keeps running in
// the distribution through wsl.exe, and CPU, memory, disks and interfaces
// arrive as they do from a server.
func TestMonitorReadsADistribution(t *testing.T) {
	host := oneHost{shell: localDistro(t)}
	rec := &eventLog{}
	svc := sysmon.New(host, rec, slog.New(slog.NewTextHandler(io.Discard, nil)), sysmon.Options{RetryEvery: 50 * time.Millisecond})
	t.Cleanup(svc.Close)
	svc.Watch("wsl")

	deadline := time.Now().Add(30 * time.Second)
	for {
		rec.mu.Lock()
		var tick sysmon.Tick
		n := len(rec.ticks)
		if n > 0 {
			tick = rec.ticks[n-1]
		}
		rec.mu.Unlock()
		if n > 0 {
			if tick.ServerID != "wsl" || tick.MemTotal == 0 || tick.Uptime <= 0 {
				t.Fatalf("tick = %+v", tick)
			}
			if len(tick.Mounts) == 0 || tick.Mounts[0].Path != "/" {
				t.Errorf("mounts = %+v; want the distribution's root", tick.Mounts)
			}
			if len(tick.Ifaces) == 0 {
				t.Errorf("interfaces = %+v", tick.Ifaces)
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

// The one-shot scripts behind the tabs — system details, processes, GPUs —
// go through the same shell, and their answers read as a mean stream does.
func TestTabsReadADistribution(t *testing.T) {
	host := oneHost{shell: localDistro(t)}
	svc := sysmon.New(host, discardEvents{}, slog.New(slog.NewTextHandler(io.Discard, nil)), sysmon.Options{})
	t.Cleanup(svc.Close)
	ctx := context.Background()

	info, err := svc.SystemInfo(ctx, "wsl")
	if err != nil {
		t.Fatalf("SystemInfo: %v", err)
	}
	if info.Hostname == "" || info.Kernel == "" {
		t.Errorf("info = %+v", info)
	}
	procs, err := svc.Processes(ctx, "wsl", sysmon.SortMem)
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if procs.Total == 0 || len(procs.Procs) == 0 {
		t.Errorf("processes = %+v", procs)
	}
	if _, err := svc.GPUProcesses(ctx, "wsl"); err != nil {
		t.Errorf("GPUProcesses: %v", err)
	}
}

type discardEvents struct{}

func (discardEvents) Emit(string, any) {}
