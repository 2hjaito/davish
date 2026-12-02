package sysmon

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"davish/internal/events"
	"davish/internal/platform"
)

// fakeLocal counts up like a computer that is a quarter busy.
type fakeLocal struct {
	reads atomic.Uint64
	fail  bool
}

func (f *fakeLocal) Snapshot() (Snapshot, error) {
	if f.fail {
		return Snapshot{}, errors.New("no counters here")
	}
	n := f.reads.Add(1)
	return Snapshot{
		CPU:    CPUTimes{User: 25 * n, Idle: 75 * n},
		Mem:    Memory{Total: 8 << 30, Available: 6 << 30},
		Uptime: float64(n),
		Ifaces: []NetCounters{{Name: "en0", Rx: 1000 * n, Tx: 10 * n}},
		Mounts: []Mount{{Path: "/", Size: 100, Used: 40, Avail: 60, Pct: 40}},
	}, nil
}

type tickRecorder struct {
	mu     sync.Mutex
	ticks  []Tick
	status []Status
}

func (r *tickRecorder) Emit(name string, payload any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch name {
	case events.SysmonTick:
		r.ticks = append(r.ticks, payload.(Tick))
	case events.SysmonStatus:
		r.status = append(r.status, payload.(Status))
	}
}

func (r *tickRecorder) count() (int, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ticks), len(r.status)
}

func newLocalService(src LocalSource, rec *tickRecorder) *Service {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	// A server-only client source: LocalID must never reach it.
	s := New(fakeClients{os: platform.Linux}, rec, log, Options{Local: src})
	s.localPace = 5 * time.Millisecond
	return s
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestWatchLocalEmitsTicks(t *testing.T) {
	src := &fakeLocal{}
	rec := &tickRecorder{}
	s := newLocalService(src, rec)
	defer s.Close()
	s.Watch(LocalID)
	waitFor(t, func() bool { n, _ := rec.count(); return n >= 3 })
	rec.mu.Lock()
	tk := rec.ticks[0]
	rec.mu.Unlock()
	// The fake has no GPU, disk or core lines, like many computers.
	b, err := json.Marshal(tk)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("a list went out as null, which the frontend cannot read: %s", b)
	}
	if tk.ServerID != LocalID || tk.CPU != 25 || tk.MemUsed != 2<<30 || tk.RxBps != 1000 || tk.DiskPct != 40 {
		t.Errorf("tick = %+v", tk)
	}
}

func TestUnwatchLocalStopsReading(t *testing.T) {
	src := &fakeLocal{}
	rec := &tickRecorder{}
	s := newLocalService(src, rec)
	defer s.Close()
	before := runtime.NumGoroutine()
	s.Watch(LocalID)
	s.Watch(LocalID) // the menu bar and a widget
	waitFor(t, func() bool { n, _ := rec.count(); return n >= 1 })
	s.Unwatch(LocalID)
	reads := src.reads.Load()
	time.Sleep(30 * time.Millisecond)
	if src.reads.Load() == reads {
		t.Fatal("one Unwatch of two stopped the readings")
	}
	s.Unwatch(LocalID)
	waitFor(t, func() bool { return runtime.NumGoroutine() <= before })
	reads = src.reads.Load()
	time.Sleep(30 * time.Millisecond)
	if got := src.reads.Load(); got != reads {
		t.Errorf("still reading after the last Unwatch: %d -> %d", reads, got)
	}
}

func TestWatchLocalUnsupported(t *testing.T) {
	for name, src := range map[string]LocalSource{"no source": nil, "failing": &fakeLocal{fail: true}} {
		rec := &tickRecorder{}
		s := newLocalService(src, rec)
		s.Watch(LocalID)
		waitFor(t, func() bool { _, n := rec.count(); return n == 1 })
		rec.mu.Lock()
		st := rec.status[0]
		rec.mu.Unlock()
		if st.ServerID != LocalID || st.State != StateUnsupported {
			t.Errorf("%s: status = %+v", name, st)
		}
		s.Close()
	}
}

func TestLocalPaceFollowsIdle(t *testing.T) {
	s := New(fakeClients{}, &tickRecorder{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{})
	if got := s.localEvery(); got != activeEvery*time.Second {
		t.Errorf("active pace = %v", got)
	}
	s.SetIdle(true)
	if got := s.localEvery(); got != idleEvery*time.Second {
		t.Errorf("idle pace = %v", got)
	}
}
