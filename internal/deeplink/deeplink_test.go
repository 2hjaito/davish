package deeplink

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	for _, s := range []string{
		"davish://join#DAVISH-ACCESS1:ginvite.eyJ.c2ln",
		"DAVISH://access#DAVISH-ACCESS1:invite.a.b",
		"davish:join#x",
	} {
		if !Valid(s) {
			t.Errorf("%q refused", s)
		}
	}
	for _, s := range []string{
		"", "https://davish.app/join#x", "davishx://join", "davish://join#a b", "davish://join#a\nb",
		"davish://join#a\x00", "file:///etc/passwd", "davish://" + strings.Repeat("a", MaxLen),
	} {
		if Valid(s) {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestFind(t *testing.T) {
	if got := Find([]string{"--flag", "davish://join#x", "davish://access#y"}); got != "davish://join#x" {
		t.Errorf("got %q", got)
	}
	if got := Find([]string{"mcp", "https://x"}); got != "" {
		t.Errorf("got %q", got)
	}
}
