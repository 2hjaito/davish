// Package records turns what a user has on this computer into sync records
// and back (spec 5.3, 5.5, 5.6, 9): which local things become records, the
// id each record gets on the server, the sealed form the server stores, and
// the checks a record from the server passes before anything may use it.
//
// Four things travel: servers (the fields of portable.Record),
// the settings on the allowlist of internal/portable, saved commands, and
// which servers each device connected to (activity.go).
// Passwords, key passphrases and private keys are never part of a server
// record (they live in the keychain), and ProxyTrust, the control socket and
// the detected distribution are left out on purpose.
//
// Nothing here talks to the network or writes local data: the engine (S6)
// does that with what this package returns.
package records

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// The record types of v1 (spec 3.1).
const (
	TypeServer  = "server"
	TypeSetting = "setting"
	TypeSnippet = "snippet"
)

// Errors a record can fail with. Every one means "skip this record": the
// caller logs the record id and goes on (spec 5.3, 9 rule 8).
var (
	// ErrOpen: the record does not decrypt or authenticate with this
	// account's key for its id, version and epoch.
	ErrOpen = errors.New("records: the record does not open")
	// ErrInvalid: it opens, but what it holds is not acceptable.
	ErrInvalid = errors.New("records: the record is not valid")
	// ErrTooLarge: the record is over the size a record may have.
	ErrTooLarge = errors.New("records: the record is too large")
	// ErrUnknownType: a type this version does not know. Not an attack: a
	// newer Davish may sync more. Skipped like the others.
	ErrUnknownType = errors.New("records: unknown record type")
)

// Item is one local thing in the form it travels in, before it is sealed and
// after it is opened. Data is the JSON of spec 5.6 for its type; a tombstone
// (Deleted) carries no data.
type Item struct {
	Type      string          `json:"type"`
	LocalID   string          `json:"localId"`
	Data      json.RawMessage `json:"data,omitempty"`
	UpdatedAt string          `json:"updatedAt"`
	DeviceID  string          `json:"deviceId"`
	// Deleted is sealed too, and must match the server's plain flag, so a
	// server cannot turn a live record into a tombstone or back.
	Deleted bool `json:"deleted,omitempty"`
}

// idLabel starts the HMAC input of a record id.
const idLabel = "davish/id/v1"

// ID is the server-side id of a local item (spec 5.5): an HMAC under K_id of
// the type and the local id, shaped as a lower-case RFC 9562 UUIDv8. Every
// device of the account computes the same id; the server cannot tell the
// type, and two accounts give unrelated ids for the same setting.
func ID(kid []byte, typ, localID string) string {
	m := hmac.New(sha256.New, kid)
	m.Write([]byte(idLabel))
	m.Write([]byte{0})
	m.Write([]byte(typ))
	m.Write([]byte{0})
	m.Write([]byte(localID))
	sum := m.Sum(nil)
	b := sum[:16]
	b[6] = b[6]&0x0f | 0x80 // version 8
	b[8] = b[8]&0x3f | 0x80 // variant 10
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
