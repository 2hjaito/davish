package appimport

import (
	"fmt"
	"io"
	"log/slog"
)

// hidden is how a password shows wherever it is printed, logged or encoded.
const hidden = "[password]"

// password is a login password read from an export because the user asked
// for it (#459). It reaches the keychain through reveal and nowhere else:
// printed, logged or encoded as JSON it shows as hidden or null. It is a
// func so that fmt, which cannot call the methods of an unexported field,
// prints only an address there, whatever the verb.
type password func() string

// newPassword wraps v; nil when v is empty, which counts as no password.
func newPassword(v string) password {
	if v == "" {
		return nil
	}
	return func() string { return v }
}

// reveal is the password itself, for the keychain.
func (p password) reveal() string {
	if p == nil {
		return ""
	}
	return p()
}

func (password) String() string { return hidden }

// Format covers every verb, %#v and %x included.
func (password) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, hidden) }

func (password) LogValue() slog.Value { return slog.StringValue(hidden) }

func (password) MarshalJSON() ([]byte, error) { return []byte("null"), nil }
