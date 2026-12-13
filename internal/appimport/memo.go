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
// secret unless they were read with passwords (Sessions.Passwords), and are
// then given only to an import that asks for passwords too. What it keeps is
// good only for the same path while the file's size and modification time
// stay the same, and is let go of memoTTL after Put even when nobody asks
// again, so passwords never stay longer. The zero value is ready to use.
type Memo struct {
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// ttl overrides memoTTL when set, for tests.
	ttl time.Duration

	mu      sync.Mutex
	path    string
	size    int64
	modTime time.Time
	found   Sessions
	at      time.Time
	// seq counts Puts and clears, so a timer only clears the Put it was
	// started for.
	seq   uint64
	timer *time.Timer
}

// Put keeps found as read from path. A path that cannot be looked at
// clears the memo instead.
func (m *Memo) Put(path string, found Sessions) {
	info, err := os.Stat(path)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clear()
	if err != nil {
		return
	}
	m.path, m.size, m.modTime, m.found, m.at = path, info.Size(), info.ModTime(), found, m.now()
	seq := m.seq
	m.timer = time.AfterFunc(m.lifetime(), func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.seq == seq {
			m.clear()
		}
	})
}

// Get returns what Put kept for path, if it is still good and was read
// with passwords exactly when passwords is set. Passwords asked for by
// no one, or kept past their time, are let go of here.
func (m *Memo) Get(path string, passwords bool) (Sessions, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.path != "" && (m.now().Sub(m.at) > m.lifetime() || m.found.Passwords && !passwords) {
		m.clear()
	}
	if m.path == "" || path != m.path || m.found.Passwords != passwords {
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
	if m.timer != nil {
		m.timer.Stop()
	}
	m.path, m.size, m.modTime, m.found, m.at, m.timer = "", 0, time.Time{}, Sessions{}, time.Time{}, nil
	m.seq++
}

func (m *Memo) lifetime() time.Duration {
	if m.ttl > 0 {
		return m.ttl
	}
	return memoTTL
}

func (m *Memo) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}
