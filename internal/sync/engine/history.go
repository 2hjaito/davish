package engine

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"davish/internal/store"
	"davish/internal/sync/records"
)

// ErrNoHistory means no kept copy has that record id and time.
var ErrNoHistory = errors.New("sync: no such copy in the history")

// HistoryItem is one kept copy as Settings lists it: what it is and when it
// lost, never more of its content than its name.
type HistoryItem struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	LocalID string `json:"localId"`
	// Name is what a person recognises: a server's name and host, a
	// setting's key, a saved command's name.
	Name      string `json:"name"`
	Side      string `json:"side"`
	UpdatedAt string `json:"updatedAt"`
	LostAt    string `json:"lostAt"`
}

// History lists the copies that lost a conflict on this computer, newest
// first.
func History(dir string) ([]HistoryItem, error) {
	h, err := readHistory(dir)
	if err != nil {
		return nil, err
	}
	out := []HistoryItem{}
	for i := len(h) - 1; i >= 0; i-- {
		e := h[i]
		out = append(out, HistoryItem{ID: e.ID, Type: e.Type, LocalID: e.LocalID, Name: historyName(e),
			Side: e.Side, UpdatedAt: e.UpdatedAt, LostAt: e.LostAt})
	}
	return out, nil
}

func historyName(e HistoryEntry) string {
	var v struct {
		Name string `json:"name"`
		Host string `json:"host"`
		Key  string `json:"key"`
	}
	_ = json.Unmarshal(e.Data, &v)
	switch {
	case e.Type == records.TypeServer && v.Host != "":
		return v.Name + " · " + v.Host
	case e.Type == records.TypeSetting:
		return e.LocalID
	case v.Name != "":
		return v.Name
	}
	return e.LocalID
}

// Restore puts the copy of record id kept at lostAt back on this computer.
// It is checked as any record is; the engine then sees a change here and
// pushes it as a new edit. A proxy command comes back unconfirmed.
func Restore(ctx context.Context, dir string, st *store.Store, set *store.Settings, id, lostAt string) error {
	h, err := readHistory(dir)
	if err != nil {
		return err
	}
	for i := len(h) - 1; i >= 0; i-- {
		e := h[i]
		if e.ID != id || e.LostAt != lostAt {
			continue
		}
		o, err := records.Check(records.Item{Type: e.Type, LocalID: e.LocalID, Data: e.Data,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339), DeviceID: "restore"})
		if err != nil {
			return err
		}
		// The person picked this copy, address included, so a saved
		// password stays.
		return writeItems(ctx, st, set, map[string]records.Opened{id: o}, nil)
	}
	return ErrNoHistory
}
