//go:build integration

package packages_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/packages"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

// batches keeps what the window was told while a change ran, and when.
type batches struct {
	mu    sync.Mutex
	lines []string
	first time.Time
}

func (b *batches) Emit(name string, payload any) {
	p, ok := payload.(packages.Progress)
	if name != events.PackagesLine || !ok {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.first.IsZero() {
		b.first = time.Now()
	}
	b.lines = append(b.lines, p.Lines...)
}

func (b *batches) got() ([]string, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.lines...), b.first
}

// The whole chain a change on a WSL distribution takes — the service, sudo, the
// stream, the host — with a real SSH server standing in for the distribution,
// which is the same seam (audit.Shell and audit.Streamer). What the panel shows
// is what the window was told while the command ran, and the outcome says the
// same at the end, with the exit code.
func TestALiveChangeReportsWhileItRuns(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	log := audit.New(discard{})
	runner := audit.NewRunner(audit.SSHSource(m), log)
	said := &batches{}
	s := packages.New(runner, said)
	keeper := sudo.New(runner)
	keeper.UseStream(runner)
	s.UseRoot(keeper)
	if err := keeper.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	out, err := s.RunLive(ctx, id, packages.Apt, packages.OpInstall, []string{"davish-nothing"}, false)
	if err != nil {
		t.Fatalf("the change did not run: %v", err)
	}
	ended := time.Since(start)

	// A package that does not exist: apt says so and exits 100.
	if out.Exit == 0 {
		t.Errorf("exit = 0; apt installed a package that does not exist")
	}
	if !strings.Contains(out.Stderr, "Unable to locate package davish-nothing") {
		t.Errorf("stderr = %q; want apt's own words", out.Stderr)
	}
	if out.Stopped != nil {
		t.Errorf("stopped = %+v; nothing stopped this change", out.Stopped)
	}
	lines, first := said.got()
	if len(lines) == 0 {
		t.Fatal("the window was told nothing while the change ran")
	}
	// The lines arrived before the change ended, which is the whole point.
	if !first.Before(start.Add(ended)) {
		t.Errorf("the first lines arrived after the change ended (%v)", ended)
	}
	if strings.Join(lines, "\n") != out.Stdout {
		t.Errorf("the window was told %q; the outcome says %q", lines, out.Stdout)
	}
	// And it is in the command log with its exit, as every command is.
	found := false
	for _, e := range log.Entries() {
		if e.App == "packages" && e.Exit == out.Exit && strings.Contains(e.Command, "davish-nothing") {
			found = true
		}
	}
	if !found {
		t.Error("the change is not in the command log")
	}
}
