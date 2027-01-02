// Package sysmon collects system metrics by keeping a collector script running
// on the host — over SSH on a server, through wsl.exe in a WSL distribution —
// and reading the snapshots it prints, and lists processes and system details
// on request.
package sysmon

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/platform"
)

//go:embed collect.sh
var collectScript string

//go:embed collect.ps1
var collectWinScript string

//go:embed collect_freebsd.sh
var collectFreeBSDScript string

//go:embed procs_freebsd.sh
var procsFreeBSDScript string

//go:embed info_freebsd.sh
var infoFreeBSDScript string

//go:embed procs.ps1
var procsWinScript string

//go:embed gpuprocs.ps1
var gpuProcsWinScript string

//go:embed info.ps1
var infoWinScript string

// HostSource hands out the way commands run on a server and tells what OS it
// runs. Shell is the seam audit.Runner runs on, so Monitor reads an SSH server
// and a WSL distribution of this computer without knowing which it is; what a
// host cannot do (keep a collector running, say) is reported where it is
// asked for. WaitPlatform waits (a few seconds at most) for the detection that
// follows a connect: starting a collector before the OS is known would pick
// the Linux scripts for a Windows server.
type HostSource interface {
	Shell(serverID string) (audit.Shell, error)
	WaitPlatform(ctx context.Context, serverID string) platform.OS
}

// Emitter pushes events to the frontend.
type Emitter interface {
	Emit(name string, payload any)
}

// Options tunes the service; zero values take the defaults.
type Options struct {
	// RetryEvery is how long to wait before collecting again after the
	// server was unreachable or the collector ended.
	RetryEvery time.Duration
	// Thresholds trigger notify:new.
	Thresholds Thresholds
	// Local reads the computer Davish runs on, for Watch(LocalID); nil
	// reports it as unsupported.
	Local LocalSource
}

// Service runs one collector per watched server.
type Service struct {
	hosts HostSource
	emit  Emitter
	log   *slog.Logger
	opts  Options

	// mu guards watchers.
	mu       sync.Mutex
	watchers map[string]*watcher
	wg       sync.WaitGroup

	// procsMu guards procs and gpuProcs, the last process sample per
	// server for the Processes and GPU tabs. Each tab measures CPU load
	// since its own previous call.
	procsMu  sync.Mutex
	procs    map[string]procSample
	gpuProcs map[string]procSample
	// gpuEngines is the same for the busy time AMD and Intel processes
	// report, which is measured against the previous call as well.
	gpuEngines map[string]engineSample

	// alertsMu guards alerts and opts.Thresholds. Alerts outlive watchers
	// so that watching a server again does not repeat a notification.
	alertsMu sync.Mutex
	alerts   map[string]*alerter

	// idle slows every collector down while nobody looks at Davish; the
	// alerts still need readings. paceMu guards paced, closed and
	// replaced when idle changes so running collectors restart.
	idle   atomic.Bool
	paceMu sync.Mutex
	paced  chan struct{}

	// localPace replaces the pace of LocalID's readings in tests.
	localPace time.Duration
}

// Collection pace: every 2s while Davish is on screen, every 30s while it
// is hidden or locked, with failed units and restarts read every 30s either
// way.
const (
	activeEvery = 2
	idleEvery   = 30
	healthSecs  = 30
)

// errRepace ends a collector so it restarts at the new pace.
var errRepace = errors.New("pace changed")

// A collector that ends this many times in a row without one readable
// snapshot is reported as an error instead of being retried in silence.
const maxFailures = 3

type watcher struct {
	refs   int
	cancel context.CancelFunc
	// status is why the server has no readings, or nil. A Monitor window
	// opened later asks for it again through Watch.
	status *Status
}

// New creates the service; call Close on shutdown. hosts is where the
// collector is kept running for each server: an SSH host or a WSL
// distribution, whichever the server is.
func New(hosts HostSource, emit Emitter, log *slog.Logger, opts Options) *Service {
	if opts.RetryEvery <= 0 {
		opts.RetryEvery = 3 * time.Second
	}
	if opts.Thresholds == (Thresholds{}) {
		opts.Thresholds = DefaultThresholds
	}
	return &Service{
		hosts: hosts, emit: emit, log: log, opts: opts,
		watchers: map[string]*watcher{}, procs: map[string]procSample{},
		gpuProcs:   map[string]procSample{},
		gpuEngines: map[string]engineSample{},
		alerts:     map[string]*alerter{}, paced: make(chan struct{}),
	}
}

// SetIdle slows collection down while Davish is hidden or locked, and
// brings it back to full speed when it is seen again.
func (s *Service) SetIdle(idle bool) {
	if s.idle.Swap(idle) == idle {
		return
	}
	s.paceMu.Lock()
	close(s.paced)
	s.paced = make(chan struct{})
	s.paceMu.Unlock()
}

// script is the collector at the current pace, as the command to start and
// the stdin to give it.
func (s *Service) script(tg target) (command, stdin string, repace <-chan struct{}) {
	every := activeEvery
	if s.idle.Load() {
		every = idleEvery
	}
	s.paceMu.Lock()
	ch := s.paced
	s.paceMu.Unlock()
	command, stdin = tg.launch(tg.vars(every, max(1, healthSecs/every)) + tg.collect)
	return command, stdin, ch
}

// setStatus remembers and announces why a server has no readings; nil
// clears it.
func (s *Service) setStatus(serverID string, st *Status) {
	s.mu.Lock()
	w, ok := s.watchers[serverID]
	if ok {
		if st == nil && w.status == nil {
			s.mu.Unlock()
			return
		}
		w.status = st
	}
	s.mu.Unlock()
	if st != nil {
		s.emit.Emit(events.SysmonStatus, *st)
	}
}

// SetThresholds changes when RAM and disk readings notify, for every
// server, from the next tick on (Settings → Cảnh báo).
func (s *Service) SetThresholds(th Thresholds) {
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	s.opts.Thresholds = th
	for _, a := range s.alerts {
		a.th = th
	}
}

// Watch starts emitting sysmon:tick for serverID until every Watch has a
// matching Unwatch. The menu bar and each Monitor window watch separately.
func (s *Service) Watch(serverID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.watchers[serverID]; ok {
		w.refs++
		if w.status != nil {
			// Events are not replayed: tell the new window what the others know.
			st := *w.status
			defer s.emit.Emit(events.SysmonStatus, st)
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.watchers[serverID] = &watcher{refs: 1, cancel: cancel}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if serverID == LocalID {
			s.runLocal(ctx)
			return
		}
		s.run(ctx, serverID)
	}()
}

// Unwatch drops one Watch; the collector stops with the last one.
func (s *Service) Unwatch(serverID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.watchers[serverID]
	if !ok {
		return
	}
	if w.refs--; w.refs == 0 {
		w.cancel()
		delete(s.watchers, serverID)
	}
}

// Close stops every collector and waits for them.
func (s *Service) Close() {
	s.mu.Lock()
	for id, w := range s.watchers {
		w.cancel()
		delete(s.watchers, id)
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// run keeps a collector going while ctx lives. The host may be unreachable or
// come back later; retrying picks its shell up again after a reconnect.
func (s *Service) run(ctx context.Context, serverID string) {
	fails := 0
	for {
		wait := s.opts.RetryEvery
		// The OS first, then the shell: a reconnect during the wait must not
		// leave a closed shell in hand.
		os := s.hosts.WaitPlatform(ctx, serverID)
		if ctx.Err() != nil {
			// A cancelled wait answers Unknown, which takes the Linux
			// scripts: no collector for a watcher that is gone.
			return
		}
		if shell, err := s.hosts.Shell(serverID); err == nil {
			if tg, ok := targetFor(os); !ok {
				s.setStatus(serverID, &Status{ServerID: serverID, State: StateUnsupported, OS: os})
				wait = 10 * s.opts.RetryEvery // nothing to try until the OS is known to be another
			} else {
				good, err := s.collect(ctx, serverID, shell, tg)
				if errors.Is(err, errRepace) {
					continue
				}
				if good > 0 {
					fails = 0
				} else {
					fails++
				}
				if err != nil && ctx.Err() == nil {
					s.log.Warn("sysmon collector ended", "server", serverID, "err", err)
				}
				if fails >= maxFailures && ctx.Err() == nil {
					msg := "collector produced no readings"
					if err != nil {
						msg = err.Error()
					}
					s.setStatus(serverID, &Status{ServerID: serverID, State: StateError, OS: os, Message: msg})
					wait = 5 * s.opts.RetryEvery // do not start a shell every 3s for ever
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// errNoStream is what a host whose shell cannot keep a command running ends
// with, so Monitor says why it has no readings instead of waiting for ever.
var errNoStream = errors.New("this host cannot keep a collector running, so no readings can be taken")

// collect runs the collector in one stream and emits a tick per snapshot after
// the first, until the command ends or ctx is cancelled. It returns how many
// snapshots it could read, so the caller can tell a collector that worked and
// dropped from one that never produced anything; the error then carries what
// the command itself said, which is usually the reason ("sh: 1: …",
// "systemctl: not found", a distribution with no shell at all).
func (s *Service) collect(ctx context.Context, serverID string, shell audit.Shell, tg target) (good int, _ error) {
	streamer, ok := shell.(audit.Streamer)
	if !ok {
		return 0, errNoStream
	}
	// The script goes in on stdin, so the user's login shell (fish, csh…)
	// does not matter, and the reading pace lives in the script.
	command, stdin, repace := s.script(tg)
	st, err := streamer.Stream(ctx, command, []byte(stdin))
	if err != nil {
		return 0, err
	}
	// Closing ends the command wherever it runs, and never waits for it.
	defer st.Close()                                      //nolint:errcheck // closed either way
	stop := context.AfterFunc(ctx, func() { st.Close() }) //nolint:errcheck,gosec // ends the command with the watcher
	defer stop()
	var repaced atomic.Bool
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-repace:
			repaced.Store(true)
			st.Close() //nolint:errcheck,gosec // restarts at the new pace
		case <-done:
		}
	}()

	// why adds the command's own error text to err: a collector that reads
	// nothing is explained there, and an empty card explains nothing.
	why := func(err error) error {
		if tail := st.Err.String(); tail != "" {
			return fmt.Errorf("%w: %s", err, tail)
		}
		return err
	}

	s.resumeAlerts(serverID)
	r := NewReader(st)
	var prev *Snapshot
	bad := 0
	for {
		snap, err := r.Next()
		if err != nil && repaced.Load() {
			return good, errRepace
		}
		if errors.Is(err, io.EOF) {
			return good, why(errors.New("collector output ended"))
		}
		if errors.Is(err, ErrMalformed) {
			s.log.Warn("sysmon snapshot skipped", "server", serverID, "err", err)
			prev = nil
			// A host this collector cannot read (no /proc) prints empty
			// snapshots for ever; give up rather than skip them in silence.
			if bad++; good == 0 && bad >= maxFailures {
				st.Close() //nolint:errcheck,gosec // nothing more will come
				return good, why(fmt.Errorf("no readable snapshot: %w", err))
			}
			continue
		}
		if err != nil {
			return good, why(err)
		}
		good++
		if snap.Health != nil {
			for _, a := range s.checkHealth(serverID, snap.Uptime, snap.Health) {
				s.emit.Emit(events.NotifyNew, a)
			}
		}
		if prev != nil {
			tick := Rate(serverID, *prev, snap)
			s.setStatus(serverID, nil)
			s.emit.Emit(events.SysmonTick, tick)
			for _, a := range s.checkAlerts(tick) {
				s.emit.Emit(events.NotifyNew, a)
			}
		}
		prev = &snap
	}
}

// resumeAlerts readies the server's alerter for a new collector. Two
// collectors can briefly overlap after a quick Unwatch and Watch, hence the
// lock around every use.
func (s *Service) resumeAlerts(serverID string) {
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	if a, ok := s.alerts[serverID]; ok {
		a.resume()
		return
	}
	s.alerts[serverID] = newAlerter(s.opts.Thresholds)
}

func (s *Service) checkAlerts(t Tick) []Alert {
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	a, ok := s.alerts[t.ServerID]
	if !ok {
		return nil
	}
	return a.check(t)
}

func (s *Service) checkHealth(serverID string, uptime float64, h *Health) []Alert {
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	a, ok := s.alerts[serverID]
	if !ok {
		return nil
	}
	return a.health.check(serverID, uptime, h)
}
