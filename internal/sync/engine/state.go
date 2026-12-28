package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"davish/internal/sync/api"
)

// File names in the data folder. sync_state.json is the link's file (S5);
// the engine adds its own fields and keeps the link's.
const (
	stateFile   = "sync_state.json"
	historyFile = "sync_history.json"
)

// State is sync_state.json: where the engine goes on from.
type State struct {
	// Account, Cursor and Versions are what the link wrote (link.SyncState).
	Account string `json:"account"`
	Cursor  string `json:"cursor"`
	// Versions holds the server's version of every record this device
	// received or sent, by record id.
	Versions map[string]int64 `json:"versions"`
	// ActivityRead: the lists of activity.go were read from the start. A
	// link and an older Davish write this file without it.
	ActivityRead bool `json:"activityRead,omitempty"`
	// Hashes holds, by record id, the fingerprint of the local item as it
	// was when it last matched the account: a local item whose fingerprint
	// differs was changed here and goes up.
	Hashes map[string]string `json:"hashes,omitempty"`
	// DirtyAt is when a local change was first seen, by record id: the
	// change's time for a setting or a saved command, which keep none.
	DirtyAt map[string]string `json:"dirtyAt,omitempty"`
	// Tombstones holds the version of each record the account deleted.
	// Deleting here is S7's; until then the local item stays.
	Tombstones map[string]int64 `json:"tombstones,omitempty"`
	// Refs names each known record by type and local id, so a local item
	// that is gone can be sent as a deletion.
	Refs map[string]Ref `json:"refs,omitempty"`
	// Held are deletions waiting for the person (spec 8.7): too many at
	// once, either from the account or from this computer.
	Held *Held `json:"held,omitempty"`
	// RecentDeletes are the deletions from the account applied here without
	// asking, within recentWindow: the limit counts them together, so
	// deletions fed in a few at a time still wait for the person.
	RecentDeletes []RecentDelete `json:"recentDeletes,omitempty"`
	// Allowed are this computer's own deletions the person confirmed while
	// they were held: they go up whatever their number.
	Allowed []string `json:"allowed,omitempty"`
	// Parked holds, by server id, when sync deleted that server here: its
	// saved passwords stay in the keychain for Undo until parkDays pass.
	Parked map[string]string `json:"parked,omitempty"`
	// LastSent sums up the last batch the server accepted, for "Show what
	// was sent".
	LastSent *SentBatch `json:"lastSent,omitempty"`
	// Pending is a sealed batch about to be sent or sent without an answer:
	// it goes again unchanged, so its op_id replays instead of applying
	// twice (spec 8.3).
	Pending *Pending `json:"pending,omitempty"`
}

// Pending is one push batch exactly as it is sent, with the fingerprint of
// each item as it was sealed.
type Pending struct {
	OpID    string            `json:"op_id"`
	Epoch   int               `json:"epoch"`
	Records []api.PushItem    `json:"records"`
	Hashes  map[string]string `json:"hashes"`
	// Deleted marks the records of the batch that are deletions.
	Deleted map[string]bool `json:"deleted,omitempty"`
}

// Ref names a record by type and local id.
type Ref struct {
	Type    string `json:"type"`
	LocalID string `json:"localId"`
}

// Deletion is one item a deletion names.
type Deletion struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	LocalID string `json:"localId"`
	// Name is what a person recognises (see HistoryItem.Name).
	Name string `json:"name"`
	// Version is the tombstone's version, for one from the account.
	Version int64 `json:"version,omitempty"`
}

// Held are deletions waiting for the person.
type Held struct {
	// Incoming: the account deleted these; they are still here.
	Incoming []Deletion `json:"incoming,omitempty"`
	// Outgoing: these are gone from this computer; the account and the
	// other computers still have them.
	Outgoing []Deletion `json:"outgoing,omitempty"`
	// Fingerprint names exactly these lists; Decide acts only on the lists
	// the person saw (HeldNow sets it, it is not stored).
	Fingerprint string `json:"fingerprint,omitempty"`
}

// fingerprint is a digest of the ids held, in order and by side.
func (h Held) fingerprint() string {
	d := sha256.New()
	for _, x := range h.Incoming {
		d.Write([]byte("in:" + x.ID + "\n"))
	}
	for _, x := range h.Outgoing {
		d.Write([]byte("out:" + x.ID + "\n"))
	}
	return hex.EncodeToString(d.Sum(nil)[:16])
}

// RecentDelete is one deletion applied without asking.
type RecentDelete struct {
	Type string `json:"type"`
	At   string `json:"at"`
}

// Empty reports that nothing waits.
func (h *Held) Empty() bool { return h == nil || len(h.Incoming)+len(h.Outgoing) == 0 }

func (s *State) init() {
	if s.Versions == nil {
		s.Versions = map[string]int64{}
	}
	if s.Hashes == nil {
		s.Hashes = map[string]string{}
	}
	if s.DirtyAt == nil {
		s.DirtyAt = map[string]string{}
	}
	if s.Tombstones == nil {
		s.Tombstones = map[string]int64{}
	}
	if s.Refs == nil {
		s.Refs = map[string]Ref{}
	}
	if s.Parked == nil {
		s.Parked = map[string]string{}
	}
}

func readState(dir string) (State, error) {
	var s State
	err := readJSON(dir, stateFile, &s)
	s.init()
	return s, err
}

func writeState(dir string, s State) error { return writeJSON(dir, stateFile, s) }

// HistoryEntry is a local copy of a version that lost a conflict (spec 8.4).
// It holds what the record holds: never a password or key.
type HistoryEntry struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	LocalID   string          `json:"localId"`
	Data      json.RawMessage `json:"data,omitempty"`
	UpdatedAt string          `json:"updatedAt"`
	DeviceID  string          `json:"deviceId,omitempty"`
	// Side is where the losing copy came from: "here" or "account".
	Side   string `json:"side"`
	LostAt string `json:"lostAt"`
	// Reason is "deleted" for the copy of an item a deletion from the
	// account removed here (Undo puts it back); "" for a lost conflict.
	Reason string `json:"reason,omitempty"`
}

// History limits (spec 8.4).
const (
	historyDays   = 30
	historyPerRec = 20
)

// keepHistory adds e and drops what is older than historyDays or beyond
// historyPerRec copies of one record, newest kept.
func keepHistory(list []HistoryEntry, e HistoryEntry, now time.Time) []HistoryEntry {
	list = append(list, e)
	cutoff := now.Add(-historyDays * 24 * time.Hour)
	count := map[string]int{}
	var out []HistoryEntry
	for i := len(list) - 1; i >= 0; i-- {
		h := list[i]
		if t, err := time.Parse(time.RFC3339, h.LostAt); err == nil && t.Before(cutoff) {
			continue
		}
		if count[h.ID] >= historyPerRec {
			continue
		}
		count[h.ID]++
		out = append(out, h)
	}
	// Back to oldest first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func readHistory(dir string) ([]HistoryEntry, error) {
	var h []HistoryEntry
	err := readJSON(dir, historyFile, &h)
	return h, err
}

// maxStateFile bounds what is read back: the files are this device's own,
// but a damaged one must not make the app allocate without limit.
const maxStateFile = 64 << 20

func readJSON(dir, name string, v any) error {
	p := filepath.Join(dir, name)
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sync: read %s: %w", name, err)
	}
	if fi.Size() > maxStateFile {
		return fmt.Errorf("sync: %s is too large", name)
	}
	data, err := os.ReadFile(p) //nolint:gosec // a file of Davish's own data folder
	if err != nil {
		return fmt.Errorf("sync: read %s: %w", name, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("sync: decode %s: %w", name, err)
	}
	return nil
}

func writeJSON(dir, name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("sync: encode %s: %w", name, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("sync: create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*.davish-tmp")
	if err != nil {
		return fmt.Errorf("sync: write %s: %w", name, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("sync: write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close() //nolint:errcheck,gosec // already failing
		return fmt.Errorf("sync: write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("sync: write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("sync: write %s: %w", name, err)
	}
	return nil
}

// SentBatch is what one push carried, as the server saw it: no plaintext.
type SentBatch struct {
	OpID    string     `json:"opId"`
	At      string     `json:"at"`
	Epoch   int        `json:"epoch"`
	Records []SentItem `json:"records"`
}

// SentItem is one record of a batch as the server receives it. Ciphertext
// is the start of its base64 only; Size is its whole length in bytes.
type SentItem struct {
	ID          string `json:"id"`
	BaseVersion int64  `json:"baseVersion"`
	Version     int64  `json:"version,omitempty"`
	Size        int    `json:"size"`
	Deleted     bool   `json:"deleted,omitempty"`
	Ciphertext  string `json:"ciphertext"`
	Nonce       string `json:"nonce"`
}
