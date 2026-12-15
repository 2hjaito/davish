package api

import "errors"

// MaxPullPages bounds one full read: at DefaultPull records a page, far more
// than an account holds. A server that keeps saying "more" is refused.
const MaxPullPages = 1000

// ErrEndlessPull is a pull whose pages do not end: too many, a cursor seen
// before, or the cursor reset more than once (spec 9.7).
var ErrEndlessPull = errors.New("sync api: the pull does not end")

// Pages guards one paged read against a server that never stops: each next
// cursor must be new, there are at most MaxPullPages pages, and the read
// starts over at most once.
type Pages struct {
	n      int
	resets int
	seen   map[string]bool
}

// Next checks the cursor of the page about to be read.
func (p *Pages) Next(cursor string) error {
	if p.seen == nil {
		p.seen = map[string]bool{}
	}
	p.n++
	if p.n > MaxPullPages || (cursor != "" && p.seen[cursor]) {
		return ErrEndlessPull
	}
	p.seen[cursor] = true
	return nil
}

// Restart records a read that starts over from the beginning (an expired
// cursor); a second one is refused.
func (p *Pages) Restart() error {
	p.resets++
	if p.resets > 1 {
		return ErrEndlessPull
	}
	p.seen = map[string]bool{}
	return nil
}
