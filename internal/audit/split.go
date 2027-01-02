package audit

import (
	"bytes"
	"io"
	"strings"
	"sync"
)

// Split is an io.Writer for a host that prints its own messages on the same
// stream as the command it ran — wsl.exe, most often telling that a localhost
// proxy on this computer is not mirrored into the distribution. Each complete
// line goes to kept, or to own when own says it is the host's; the command's
// own output is passed on byte for byte, so an "E:" from apt and a word from
// dpkg about a configuration file it kept arrive as they came.
//
// Lines are held until they end, so a message cut across two writes is
// classified once, as a whole. Flush sends what is left of a line that never
// ended; call it when the command is over.
type Split struct {
	mu   sync.Mutex
	buf  []byte
	own  func(line string) bool
	kept io.Writer
	away io.Writer
}

// NewSplit returns a writer that sends the lines own names to away and the
// rest to kept.
func NewSplit(own func(line string) bool, kept, away io.Writer) *Split {
	return &Split{own: own, kept: kept, away: away}
}

// Write sends every complete line to the writer it belongs to.
func (s *Split) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	for {
		i := bytes.IndexByte(s.buf, '\n')
		if i < 0 {
			break
		}
		line := s.buf[:i+1]
		s.buf = s.buf[i+1:]
		if err := s.route(line); err != nil {
			return len(p), err
		}
	}
	// The bytes are kept here until their line ends: the caller may reuse p.
	return len(p), nil
}

// Flush sends the line that was never ended, if any.
func (s *Split) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.buf) == 0 {
		return nil
	}
	line := s.buf
	s.buf = nil
	return s.route(line)
}

func (s *Split) route(line []byte) error {
	w := s.kept
	if s.own(strings.TrimSpace(string(line))) {
		w = s.away
	}
	_, err := w.Write(line)
	return err
}
