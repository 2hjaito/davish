package sysmon

import (
	"context"
	"time"

	"davish/internal/events"
)

// LocalID is the server ID of the computer Davish runs on. Watching it
// reads that computer's counters in this process instead of running a
// collector over SSH (ADR 0037).
const LocalID = "local"

// LocalSource reads the counters of the computer Davish runs on;
// internal/localmon is the real one.
type LocalSource interface {
	Snapshot() (Snapshot, error)
}

// localEvery is how long to wait between two readings of this computer, at
// the same pace as a server's collector.
func (s *Service) localEvery() time.Duration {
	if s.localPace > 0 {
		return s.localPace
	}
	if s.idle.Load() {
		return idleEvery * time.Second
	}
	return activeEvery * time.Second
}

// runLocal emits a tick for this computer at every pace until ctx ends. It
// raises no alert: notifications are about servers.
func (s *Service) runLocal(ctx context.Context) {
	src := s.opts.Local
	if src == nil {
		s.setStatus(LocalID, &Status{ServerID: LocalID, State: StateUnsupported})
		return
	}
	prev, err := src.Snapshot()
	if err != nil {
		s.log.Warn("local metrics unavailable", "err", err)
		s.setStatus(LocalID, &Status{ServerID: LocalID, State: StateUnsupported, Message: err.Error()})
		return
	}
	timer := time.NewTimer(s.localEvery())
	defer timer.Stop()
	for {
		s.paceMu.Lock()
		repace := s.paced
		s.paceMu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-repace:
			// Shown again or hidden: wait at the new pace from now.
			timer.Reset(s.localEvery())
			continue
		case <-timer.C:
		}
		timer.Reset(s.localEvery())
		cur, err := src.Snapshot()
		if err != nil || len(cur.Mounts) == 0 {
			s.log.Debug("local reading skipped", "err", err)
			continue
		}
		s.emit.Emit(events.SysmonTick, Rate(LocalID, prev, cur))
		prev = cur
	}
}
