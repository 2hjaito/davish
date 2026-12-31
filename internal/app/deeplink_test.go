package app

import "testing"

// A link waits for the frontend and is taken once; anything that is not a
// davish: link is dropped.
func TestTakeLink(t *testing.T) {
	a := &App{}
	OpenLink(a, "https://example.com/x")
	if got := a.TakeLink(); got != "" {
		t.Fatalf("a web link was kept: %q", got)
	}
	OpenLink(a, "davish://join#DAVISH-ACCESS1:ginvite.a.b")
	if got := a.TakeLink(); got != "davish://join#DAVISH-ACCESS1:ginvite.a.b" {
		t.Fatalf("got %q", got)
	}
	if got := a.TakeLink(); got != "" {
		t.Fatalf("taken twice: %q", got)
	}
}
