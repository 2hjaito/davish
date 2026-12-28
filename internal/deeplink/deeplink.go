// Package deeplink reads the davish:// links the operating system hands to
// Davish: a group invitation from https://davish.app/join, or any Davish
// Access text. A link only fills in the Access app's box; the person still
// reads and accepts what it holds there.
package deeplink

import (
	"strings"
	"unicode"
)

// Scheme is the URL scheme Davish answers: wails.json info.protocols, the
// Linux desktop entries and the phone apps register it.
const Scheme = "davish"

// MaxLen bounds a link: an Access text is at most 8 KiB, and its form in a
// link may grow when a browser escapes it.
const MaxLen = 12 << 10

// Valid reports whether s is a davish: link Davish takes: the scheme, no
// space or control character, at most MaxLen bytes.
func Valid(s string) bool {
	if len(s) > MaxLen || !strings.HasPrefix(strings.ToLower(s), Scheme+":") {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// Find returns the first valid link among args, the command line Windows
// and Linux start Davish with when a link is opened, or "" when none is.
func Find(args []string) string {
	for _, a := range args {
		if Valid(a) {
			return a
		}
	}
	return ""
}
