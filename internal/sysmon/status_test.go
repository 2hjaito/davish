package sysmon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/platform"
)

// fakeHosts answers with a shell that runs nothing: the paths under test
// decide by OS and never start a collector. While gate is open (non-nil and
// not closed) the OS is still being detected, as right after a connect.
type fakeHosts struct {
	os   platform.OS
	gate chan struct{}
}

func (f fakeHosts) Shell(string) (audit.Shell, error) { return absentShell{}, nil }

func (f fakeHosts) WaitPlatform(ctx context.Context, _ string) platform.OS {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return platform.Unknown
		}
	}
	return f.os
}

type recorder struct {
	mu     sync.Mutex
	status []Status
}

func (r *recorder) Emit(name string, payload any) {
	if name != events.SysmonStatus {
		return
	}
	r.mu.Lock()
	r.status = append(r.status, payload.(Status))
	r.mu.Unlock()
}

func (r *recorder) all() []Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Status(nil), r.status...)
}

func newTestService(os platform.OS, rec *recorder) *Service {
	return newGatedService(fakeHosts{os: os}, rec)
}

func newGatedService(c fakeHosts, rec *recorder) *Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(c, rec, log, Options{RetryEvery: time.Millisecond})
}

func waitStatus(t *testing.T, rec *recorder, n int) []Status {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := rec.all(); len(got) >= n {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected %d status events, got %v", n, rec.all())
	return nil
}

func TestUnsupportedServerReportsInsteadOfWaiting(t *testing.T) {
	for _, os := range []platform.OS{platform.Darwin} {
		t.Run(string(os), func(t *testing.T) {
			rec := &recorder{}
			s := newTestService(os, rec)
			defer s.Close()
			s.Watch("srv")
			got := waitStatus(t, rec, 1)[0]
			want := Status{ServerID: "srv", State: StateUnsupported, OS: os}
			if got != want {
				t.Fatalf("status = %+v, want %+v", got, want)
			}
		})
	}
}

// Right after a connect the OS is still being detected. A collector started
// then would take the Linux scripts for a Windows server, so nothing runs
// and nothing is reported until the answer is in.
func TestNothingStartsWhileTheOSIsBeingDetected(t *testing.T) {
	rec := &recorder{}
	gate := make(chan struct{})
	s := newGatedService(fakeHosts{os: platform.Darwin, gate: gate}, rec)
	defer s.Close()
	s.Watch("srv")

	time.Sleep(100 * time.Millisecond)
	if got := rec.all(); len(got) != 0 {
		t.Fatalf("status before the OS was known: %v", got)
	}
	close(gate)
	got := waitStatus(t, rec, 1)[0]
	if got.State != StateUnsupported || got.OS != platform.Darwin {
		t.Fatalf("status = %+v, want unsupported darwin", got)
	}
}

func TestWatchReplaysStatusToALaterWindow(t *testing.T) {
	rec := &recorder{}
	s := newTestService(platform.Darwin, rec)
	defer s.Close()
	s.Watch("srv")
	waitStatus(t, rec, 1)
	before := len(rec.all())
	// A second Monitor window opens after the event was emitted.
	s.Watch("srv")
	if got := rec.all(); len(got) <= before {
		t.Fatalf("second Watch did not replay the status: %v", got)
	}
}

func TestUnsupportedServerHasNoScripts(t *testing.T) {
	for _, os := range []platform.OS{platform.Darwin} {
		if _, ok := targetFor(os); ok {
			t.Errorf("targetFor(%s) should be unsupported", os)
		}
	}
	for _, os := range []platform.OS{platform.Linux, platform.Windows, platform.FreeBSD, platform.Unknown, ""} {
		tg, ok := targetFor(os)
		if !ok || tg.collect == "" || tg.procs == "" || tg.info == "" {
			t.Errorf("targetFor(%q) = %+v, %v", os, tg, ok)
		}
	}
}

// The script travels as one quoted word and nothing goes in on stdin: a host
// reached through wsl.exe relays a stream's stdin, and the fewer things
// between Davish and the distribution's sh the better. What the two shells
// then read has to be the script exactly as written, quotes and all.
func TestPosixLaunchCarriesTheScriptAsOneWord(t *testing.T) {
	script := `every=2
for d in /sys/block 'two words'; do echo "$d"; echo 'x\y'; done
`
	cmd, stdin := posixLaunch(script)
	if stdin != "" {
		t.Errorf("stdin = %q, want none", stdin)
	}
	if !strings.HasPrefix(cmd, "sh -c ") {
		t.Fatalf("command = %q, want sh -c and the script", cmd)
	}
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no sh on this machine")
	}
	out, err := exec.Command("sh", "-c", cmd).Output() //nolint:gosec // the command is the app's own
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	want := "/sys/block\nx\\y\ntwo words\nx\\y\n"
	if string(out) != want {
		t.Errorf("script ran as %q, want %q", out, want)
	}
}

// Windows scripts end every line with CRLF; the stream must still split.
func TestReaderAcceptsCRLF(t *testing.T) {
	in := strings.NewReader("@@alpha\r\none\r\ntwo\r\n@@beta\r\nthree\r\n@@end\r\n@@alpha\r\nfour\r\n@@end\r\n")
	r := NewReader(in)
	got, err := r.sections()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got["alpha"], "|") != "one|two" || strings.Join(got["beta"], "|") != "three" {
		t.Fatalf("sections = %q", got)
	}
	got, err = r.sections()
	if err != nil || strings.Join(got["alpha"], "|") != "four" {
		t.Fatalf("second snapshot = %q, %v", got, err)
	}
}

func TestSetStatusClearsOnlyWhatIsSet(t *testing.T) {
	rec := &recorder{}
	s := newTestService(platform.Darwin, rec)
	// A watcher without a collector goroutine, so nothing sets a status behind the test.
	s.watchers["srv"] = &watcher{refs: 1}

	s.setStatus("srv", nil) // nothing to clear: no event, no change
	s.setStatus("srv", &Status{ServerID: "srv", State: StateError})
	if got := s.watchers["srv"].status; got == nil || got.State != StateError {
		t.Fatalf("status not kept: %+v", got)
	}
	s.setStatus("srv", nil)
	if got := s.watchers["srv"].status; got != nil {
		t.Fatalf("status not cleared: %+v", got)
	}
	if got := rec.all(); len(got) != 1 {
		t.Fatalf("events = %v, want only the error", got)
	}
}

// cancelledHosts answers Unknown once the wait is cancelled, like the real
// detector, and counts the shells asked for.
type cancelledHosts struct{ asked *atomic.Int32 }

func (c cancelledHosts) Shell(string) (audit.Shell, error) {
	c.asked.Add(1)
	return nil, errors.New("no shell")
}

func (c cancelledHosts) WaitPlatform(ctx context.Context, _ string) platform.OS {
	<-ctx.Done()
	return platform.Unknown
}

// Closing while the OS is still being detected must not start a collector
// with the Linux scripts that Unknown takes.
func TestCloseDuringDetectionStartsNothing(t *testing.T) {
	c := cancelledHosts{asked: &atomic.Int32{}}
	s := New(c, &recorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{RetryEvery: time.Millisecond})
	s.Watch("srv")
	time.Sleep(10 * time.Millisecond)
	s.Close()
	if n := c.asked.Load(); n != 0 {
		t.Fatalf("asked for a client %d times after the watcher was gone", n)
	}
}
