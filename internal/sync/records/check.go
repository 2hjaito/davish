package records

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"davish/internal/portable"
	"davish/internal/store"
)

// What a record may hold (spec 9). A device checks a record it receives, and
// Seal runs the same check before sending, so nothing is pushed that another
// device would refuse.

// Setting is the data of a setting record.
type Setting struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

// Snippet is the data of a saved-command record: the fields of the
// frontend's Snippet (apps/snippets/snippets.ts), and nothing else.
type Snippet struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Command  string   `json:"command"`
	ServerID string   `json:"serverID"`
	Tags     []string `json:"tags,omitempty"`
	Alias    string   `json:"alias,omitempty"`
}

// Opened is a record that passed every check, with the one value its type
// describes filled in. ID and Version are set by Codec.Open.
type Opened struct {
	Item
	ID      string
	Version int64
	// Server is checked as an import checks a server (store.CheckImport)
	// and carries nothing of a machine: no ProxyTrust, so a proxy command
	// that arrives is unconfirmed (ADR 0031), no control socket, no distro.
	Server   store.Server
	Setting  Setting
	Snippet  Snippet
	Activity Activity
}

// Limits of a saved command. The frontend sets none; these are far above
// what anyone types, and stop a record from carrying a megabyte "command".
const (
	maxSnippetName    = 200
	maxSnippetCommand = 16 << 10
	maxSnippetTags    = 20
	maxSnippetTag     = 40
	maxSnippetAlias   = 32
	maxSettingValue   = 64 << 10
	maxDeviceID       = 64
)

var (
	snippetID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	// The same rule as validAlias in apps/snippets/extras.ts.
	snippetAlias = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	deviceID     = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
)

// Check validates an item, whichever way it travels, and decodes its data.
// Unknown fields inside the data are dropped: only the fields named in the
// types above survive, so a newer client cannot pass data through an older
// one.
func Check(it Item) (Opened, error) {
	o := Opened{Item: it}
	if !validStamp(it.UpdatedAt) || len(it.DeviceID) > maxDeviceID || !deviceID.MatchString(it.DeviceID) {
		return Opened{}, ErrInvalid
	}
	switch it.Type {
	case TypeServer:
		if !store.ValidID(it.LocalID) {
			return Opened{}, ErrInvalid
		}
	case TypeSetting:
		if !Syncs(it.LocalID) {
			return Opened{}, ErrInvalid
		}
	case TypeSnippet:
		if !snippetID.MatchString(it.LocalID) {
			return Opened{}, ErrInvalid
		}
	case TypeActivity:
		// A device speaks for itself only.
		if it.LocalID != it.DeviceID {
			return Opened{}, ErrInvalid
		}
	default:
		return Opened{}, ErrUnknownType
	}
	o.Data = nil
	if it.Deleted {
		// A tombstone names what it removes and nothing more.
		if len(it.Data) != 0 {
			return Opened{}, ErrInvalid
		}
		return o, nil
	}
	var err error
	var clean any
	switch it.Type {
	case TypeServer:
		o.Server, err = checkServer(it)
		r := portable.RecordOf(o.Server)
		r.UpdatedAt, r.Version = "", 0
		clean = r
	case TypeSetting:
		o.Setting, err = checkSetting(it)
		clean = o.Setting
	case TypeSnippet:
		o.Snippet, err = checkSnippet(it)
		clean = o.Snippet
	case TypeActivity:
		o.Activity, err = checkActivity(it)
		clean = o.Activity
	}
	if err != nil {
		return Opened{}, err
	}
	// Data is rebuilt from the checked value, so what was not understood
	// is gone from it too.
	if o.Data, err = json.Marshal(clean); err != nil {
		return Opened{}, ErrInvalid
	}
	return o, nil
}

// validStamp is an RFC 3339 time; every record carries one (spec 8.4).
func validStamp(s string) bool {
	if s == "" || len(s) > 40 {
		return false
	}
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

func decodeData(data json.RawMessage, v any) error {
	if len(data) == 0 || data[0] != '{' {
		return ErrInvalid
	}
	if json.Unmarshal(data, v) != nil {
		return ErrInvalid
	}
	return nil
}

func checkServer(it Item) (store.Server, error) {
	var r portable.Record
	if err := decodeData(it.Data, &r); err != nil {
		return store.Server{}, err
	}
	// The stamps are outside (the record's version and the item's
	// updatedAt); whatever the data says about them is not believed.
	r.UpdatedAt, r.Version, r.Deleted = "", 0, false
	if r.ID != it.LocalID {
		return store.Server{}, ErrInvalid
	}
	srv := portable.ServerOf(r)
	if store.CheckImport(srv) != nil {
		return store.Server{}, ErrInvalid
	}
	srv.UpdatedAt = it.UpdatedAt
	return srv, nil
}

func checkSetting(it Item) (Setting, error) {
	var s Setting
	if err := decodeData(it.Data, &s); err != nil {
		return Setting{}, err
	}
	if s.Key != it.LocalID || len(s.Value) == 0 || len(s.Value) > maxSettingValue || !json.Valid(s.Value) {
		return Setting{}, ErrInvalid
	}
	var buf bytes.Buffer
	if json.Compact(&buf, s.Value) != nil {
		return Setting{}, ErrInvalid
	}
	s.Value = buf.Bytes()
	return s, nil
}

func checkSnippet(it Item) (Snippet, error) {
	var s Snippet
	if err := decodeData(it.Data, &s); err != nil {
		return Snippet{}, err
	}
	switch {
	case s.ID != it.LocalID:
	case s.Name == "" || utf8.RuneCountInString(s.Name) > maxSnippetName || strings.ContainsFunc(s.Name, unicode.IsControl):
	case s.Command == "" || len(s.Command) > maxSnippetCommand || strings.ContainsFunc(s.Command, badCommandRune):
	case s.ServerID != "" && !store.ValidID(s.ServerID):
	case s.Alias != "" && (len(s.Alias) > maxSnippetAlias || !snippetAlias.MatchString(s.Alias)):
	case len(s.Tags) > maxSnippetTags || slices.ContainsFunc(s.Tags, badTag):
	default:
		return s, nil
	}
	return Snippet{}, ErrInvalid
}

// badCommandRune refuses control characters other than tab and line breaks:
// a command is shown and typed into a terminal only when the user runs it
// (spec 9 rule 3), and an escape sequence has no place in it.
func badCommandRune(r rune) bool {
	return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r'
}

func badTag(t string) bool {
	return t == "" || utf8.RuneCountInString(t) > maxSnippetTag || strings.ContainsFunc(t, unicode.IsControl)
}
