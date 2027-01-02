package webui

import (
	"sync"
)

// maxHubBytes is how much of the event stream a browser may fall behind or
// miss while it reconnects. Terminal output is events too, so this is a few
// screens of a busy `cat`, not a log.
const maxHubBytes = 16 << 20

type event struct {
	name string
	data []byte
}

// hub keeps the latest events in order, numbered from 1, so a browser whose
// stream dropped can ask for what came after the last one it has seen.
type hub struct {
	mu    sync.Mutex
	log   []event
	first uint64 // the number of log[0]
	bytes int
	limit int
	wake  chan struct{} // closed when an event is added
}

func newHub(limit int) *hub {
	return &hub{first: 1, limit: limit, wake: make(chan struct{})}
}

func (h *hub) add(name string, data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.log = append(h.log, event{name, data})
	h.bytes += len(data)
	for h.bytes > h.limit && len(h.log) > 1 {
		h.bytes -= len(h.log[0].data)
		h.log[0] = event{}
		h.log = h.log[1:]
		h.first++
	}
	close(h.wake)
	h.wake = make(chan struct{})
}

// last is the number of the newest event, 0 when there is none.
func (h *hub) last() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.first + uint64(len(h.log)) - 1
}

// after returns the events after number n and a channel closed when there are
// more. ok is false when some of them are gone, or n is from another run.
func (h *hub) after(n uint64) (evs []event, wake <-chan struct{}, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.first + uint64(len(h.log))
	if n+1 < h.first || n >= next {
		return nil, nil, false
	}
	return append([]event(nil), h.log[n+1-h.first:]...), h.wake, true
}
