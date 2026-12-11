// Package engine is sync's background loop (spec 8.6, sync S6): it keeps
// this computer's servers, settings on the allowlist and saved commands in
// step with the account once the computer is linked (S5).
//
// It runs in its own goroutine and writes nothing to the interface thread.
// A local write wakes it (Store.OnChange, Settings.OnChange) and a push
// follows after a short pause; a pull runs at start, when the window gets
// focus (Wake) and every few minutes. Errors back off up to 15 minutes; being
// offline is not shown to the user, a lasting failure is a quiet status.
//
// What a record may do on arrival is records' and store's business: every
// record is checked as an import is, a proxy command arrives unconfirmed, and
// deletions that arrive are left for S7.
package engine

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	stdsync "sync"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/link"
	"davish/internal/sync/records"
)

// Timing (spec 8.6).
const (
	pushDelay      = 5 * time.Second
	pullEvery      = 5 * time.Minute
	backoffFirst   = 15 * time.Second
	backoffLongest = 15 * time.Minute
	// failingAfter is how many failed cycles in a row show as a failure.
	failingAfter = 3
)

// Config wires an Engine. Every field is required but Now and Log.
type Config struct {
	// Dir is the data folder: servers.json, settings.json, the link's and
	// the engine's files.
	Dir      string
	Store    *store.Store
	Settings *store.Settings
	Remote   link.Remote
	// Codec gives a codec for this device's keys at each cycle; the caller
	// closes nothing, the engine closes what it is given.
	Codec   func() (*records.Codec, error)
	Account string
	Device  string
	// Emit receives every change of Status.
	Emit func(Status)
	Now  func() time.Time
	Log  *slog.Logger
	// Secrets is where a server's saved passwords are; a server sync
	// deletes keeps them for parkDays. Nil leaves them alone.
	Secrets *store.Secrets
	// OnDeleted is told what a deletion from the account removed here, for
	// the notice with Undo.
	OnDeleted func([]Deletion)
	// PushDelay and PullEvery default to pushDelay and pullEvery; tests
	// shorten them.
	PushDelay time.Duration
	PullEvery time.Duration
}

// Status states.
const (
	StateIdle    = "idle"    // in step, or nothing to do yet
	StateSyncing = "syncing" // a cycle is running
	// StateOffline: the last cycles could not reach the API; not shown as a
	// failure until it lasts.
	StateOffline = "offline"
	// StateFailing: several cycles in a row failed for another reason.
	StateFailing = "failing"
	// StateLocked: the account was re-keyed; unlock sync again (409).
	StateLocked = "locked"
	// StateSignedOut: this device's session ended or it was revoked.
	StateSignedOut = "signed-out"
	// StateDecide: deletions wait for the person (spec 8.7).
	StateDecide = "needs-decision"
	// StateNotLinked: the computer has not linked with the account.
	StateNotLinked = "not-linked"
	StateStopped   = "stopped"
)

// Status is what the menu bar shows of sync.
type Status struct {
	State string `json:"state"`
	// LastSync is when a cycle last finished, RFC 3339; "" before the first.
	LastSync string `json:"lastSync,omitempty"`
	// Failures counts failed cycles in a row.
	Failures int `json:"failures,omitempty"`
}

// Engine runs cycles in the background. Start it once; Stop ends it.
type Engine struct {
	cfg Config

	cycleMu stdsync.Mutex // one cycle at a time, Cycle and the loop alike

	mu      stdsync.Mutex
	status  Status
	cancel  context.CancelFunc
	done    chan struct{}
	touched chan struct{}
	woken   chan struct{}
}

// New returns an engine; it does nothing until Start.
func New(cfg Config) *Engine {
	return &Engine{
		cfg:     cfg,
		status:  Status{State: StateStopped},
		touched: make(chan struct{}, 1),
		woken:   make(chan struct{}, 1),
	}
}

func (e *Engine) now() time.Time {
	if e.cfg.Now != nil {
		return e.cfg.Now()
	}
	return time.Now()
}

func (e *Engine) log() *slog.Logger {
	if e.cfg.Log != nil {
		return e.cfg.Log
	}
	return slog.New(slog.DiscardHandler)
}

// Status is the engine's state now.
func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *Engine) set(s Status) {
	e.mu.Lock()
	changed := s != e.status
	e.status = s
	e.mu.Unlock()
	if changed && e.cfg.Emit != nil {
		e.cfg.Emit(s)
	}
}

// Touch says something changed here; a push follows after pushDelay. It
// never blocks, so stores may call it with their lock held.
func (e *Engine) Touch() {
	select {
	case e.touched <- struct{}{}:
	default:
	}
}

// Wake asks for a pull now, as when the window gets focus.
func (e *Engine) Wake() {
	select {
	case e.woken <- struct{}{}:
	default:
	}
}

// Start runs the loop until Stop or ctx ends, and hooks the stores' writes.
// A started engine ignores a second Start.
func (e *Engine) Start(ctx context.Context) {
	e.mu.Lock()
	if e.cancel != nil {
		e.mu.Unlock()
		return
	}
	ctx, e.cancel = context.WithCancel(ctx)
	e.done = make(chan struct{})
	e.mu.Unlock()
	e.cfg.Store.OnChange(e.Touch)
	e.cfg.Settings.OnChange(e.Touch)
	go e.loop(ctx)
}

// Stop ends the loop and waits for a running cycle to end.
func (e *Engine) Stop() {
	e.mu.Lock()
	cancel, done := e.cancel, e.done
	e.cancel = nil
	e.mu.Unlock()
	if cancel == nil {
		return
	}
	e.cfg.Store.OnChange(func() {})
	e.cfg.Settings.OnChange(func() {})
	cancel()
	<-done
	e.set(Status{State: StateStopped, LastSync: e.Status().LastSync})
}

func (e *Engine) loop(ctx context.Context) {
	defer close(e.done)
	failures := 0
	next := time.NewTimer(0) // a first cycle at once
	defer next.Stop()
	var push <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.touched:
			if push == nil {
				push = time.After(cmp.Or(e.cfg.PushDelay, pushDelay))
			}
			continue
		case <-e.woken:
		case <-push:
		case <-next.C:
		}
		push = nil
		stop, wait := e.run(ctx, &failures)
		if stop {
			return
		}
		if !next.Stop() {
			select {
			case <-next.C:
			default:
			}
		}
		next.Reset(wait)
	}
}

// run does one cycle and says whether the loop must end and how long until
// the next pull.
func (e *Engine) run(ctx context.Context, failures *int) (stop bool, wait time.Duration) {
	last := e.Status().LastSync
	e.set(Status{State: StateSyncing, LastSync: last, Failures: *failures})
	err := e.Cycle(ctx)
	if ctx.Err() != nil {
		return true, 0
	}
	switch {
	case err == nil:
		*failures = 0
		state := StateIdle
		if h, herr := HeldNow(e.cfg.Dir); herr == nil && !h.Empty() {
			state = StateDecide
		}
		e.set(Status{State: state, LastSync: e.now().UTC().Format(time.RFC3339)})
		return false, cmp.Or(e.cfg.PullEvery, pullEvery)
	case errors.Is(err, ErrNotLinked):
		e.set(Status{State: StateNotLinked, LastSync: last})
		return true, 0
	case errors.Is(err, api.ErrStaleEpoch):
		// New keys: the person unlocks sync again; nothing runs until then.
		e.set(Status{State: StateLocked, LastSync: last})
		return true, 0
	case api.IsAuth(err) || errors.Is(err, api.ErrDeviceRevoked):
		e.set(Status{State: StateSignedOut, LastSync: last})
		return true, 0
	}
	*failures++
	e.log().Warn("sync cycle failed", "failures", *failures, "err", err)
	state := StateOffline
	if !offline(err) && *failures >= failingAfter {
		state = StateFailing
	}
	e.set(Status{State: state, LastSync: last, Failures: *failures})
	return false, backoff(*failures)
}

// backoff doubles from backoffFirst up to backoffLongest.
func backoff(failures int) time.Duration {
	d := backoffFirst
	for i := 1; i < failures && d < backoffLongest; i++ {
		d *= 2
	}
	return min(d, backoffLongest)
}

// offline reports a failure to reach the API at all: no answer came. A
// store that cannot be written, or an answer the client refused, is a
// failure to show once it lasts.
func offline(err error) bool {
	var ue *url.Error
	var ne net.Error
	return errors.As(err, &ue) || errors.As(err, &ne)
}
