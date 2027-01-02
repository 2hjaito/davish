package audit

import (
	"strings"
	"testing"
)

// Lines are split where they end rather than where the writes happen: a
// message cut across two reads is classified once, as a whole, and the
// command's own output is passed on byte for byte.
func TestSplitSendsEachLineWhereItBelongs(t *testing.T) {
	var kept, own strings.Builder
	s := NewSplit(func(line string) bool { return strings.HasPrefix(line, "wsl:") }, &kept, &own)

	// One message, one line of apt's, in a single write.
	_, err := s.Write([]byte("wsl: proxy not mirrored\nE: Unable to locate package nope\n"))
	if err != nil {
		t.Fatal(err)
	}
	// A message cut in two, as a pipe may deliver it.
	_, _ = s.Write([]byte("wsl: another no"))
	_, _ = s.Write([]byte("te\n"))
	// A line that never ends, ended by Flush.
	_, _ = s.Write([]byte("W: last, unwritten"))
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}

	if got, want := kept.String(), "E: Unable to locate package nope\nW: last, unwritten"; got != want {
		t.Errorf("kept = %q; want %q", got, want)
	}
	if got, want := own.String(), "wsl: proxy not mirrored\nwsl: another note\n"; got != want {
		t.Errorf("own = %q; want %q", got, want)
	}
}

// An empty write and nothing to flush change nothing: a command that says
// nothing on its error stream leaves both tails empty.
func TestSplitWithNothingToSay(t *testing.T) {
	var kept, own strings.Builder
	s := NewSplit(func(string) bool { return false }, &kept, &own)
	if _, err := s.Write(nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if kept.Len() != 0 || own.Len() != 0 {
		t.Errorf("kept = %q, own = %q; want nothing", kept.String(), own.String())
	}
}
