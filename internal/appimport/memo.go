package appimport

import (
	"os"
	"sync"
	"time"
)

// memoTTL is how long a Memo keeps what it was given.
const memoTTL = 10 * time.Minute

// Memo keeps the sessions read from one file between listing and importing,
// so an encrypted export needs its passphrase only once. They hold no
// secret. What it keeps is good only for the same path while the file's size
// and modification time stay the same, for memoTTL after Put. The zero value
// is ready to use.
type Memo struct {
	// Now is the clock; nil means time.Now.
	Now func() time.Time

	mu      sync.Mutex
	path    string
	size    int64
	modTime time.Time
	found   Sessions
	at      time.Time
}

// Put keeps found as read from path. A path that cannot be looked at
// clears the memo instead.
func (m *Memo) Put(path string, found Sessions) {
	info, err := os.Stat(path)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.clear()
		return
	}
	m.path, m.size, m.modTime, m.found, m.at = path, info.Size(), info.ModTime(), found, m.now()
}

// Get returns what Put kept for path, if it is still good.
func (m *Memo) Get(path string) (Sessions, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.path == "" || path != m.path || m.now().Sub(m.at) > memoTTL {
		return Sessions{}, false
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != m.size || !info.ModTime().Equal(m.modTime) {
		return Sessions{}, false
	}
	return m.found, true
}

// Clear forgets what Put kept.
func (m *Memo) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clear()
}

func (m *Memo) clear() {
	m.path, m.size, m.modTime, m.found, m.at = "", 0, time.Time{}, Sessions{}, time.Time{}
}

func (m *Memo) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}
