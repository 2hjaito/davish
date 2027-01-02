package webui

import (
	"crypto/rand"
	"sync"
	"time"
)

const (
	// quick is how long a request waits for its call. A browser opens six
	// connections to one address and the events hold one, so a few calls to
	// servers that do not answer would otherwise stop every other call.
	quick = 150 * time.Millisecond
	// keepResult is how long a finished call waits to be fetched.
	keepResult = 2 * time.Minute
	// doneEvent tells the page that the result of a slow call can be fetched.
	doneEvent = "web:done"
)

type result struct {
	body   []byte
	failed bool
}

// pending holds the results of the slow calls until the page fetches them.
type pending struct {
	mu   sync.Mutex
	done map[string]result
}

func newPending() *pending { return &pending{done: map[string]result{}} }

func (p *pending) put(id string, r result, keep time.Duration) {
	p.mu.Lock()
	p.done[id] = r
	p.mu.Unlock()
	time.AfterFunc(keep, func() { p.take(id) })
}

// take returns a result once.
func (p *pending) take(id string) (result, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.done[id]
	delete(p.done, id)
	return r, ok
}

func callID() string { return rand.Text() }
