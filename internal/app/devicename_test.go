package app

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDeviceNameGiven(t *testing.T) {
	if got := deviceName("Google Pixel 9"); got != "Google Pixel 9" {
		t.Errorf("given name = %q", got)
	}
	if got := deviceName("bad\x00name"); got != "Davish" {
		t.Errorf("a name with a control character = %q, want Davish", got)
	}
	if got := deviceName(strings.Repeat("é", 80)); utf8.RuneCountInString(got) != 64 {
		t.Errorf("long name kept %d characters", utf8.RuneCountInString(got))
	}
	if got := deviceName("  "); got == "" || got == "  " {
		t.Errorf("a blank name should fall back to the host name, got %q", got)
	}
}
