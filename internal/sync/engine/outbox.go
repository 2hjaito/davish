package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"davish/internal/sync/api"
	"davish/internal/sync/records"
)

// "Show what will be sent" (spec 8.6): the next batch as the server would
// receive it, and the last one it accepted. Building it reads this
// computer's files and seals in memory only: no request, nothing written.

// ciphertextShown is how much of a record's base64 a summary keeps.
const ciphertextShown = 64

func summarize(it api.PushItem, version int64) SentItem {
	c := base64.StdEncoding.EncodeToString(it.Ciphertext)
	if len(c) > ciphertextShown {
		c = c[:ciphertextShown] + "…"
	}
	return SentItem{ID: it.ID, BaseVersion: it.BaseVersion, Version: version, Size: len(it.Ciphertext),
		Deleted: it.Deleted, Ciphertext: c, Nonce: base64.StdEncoding.EncodeToString(it.Nonce)}
}

// OutboxItem is one record of the next batch, with this computer's plain
// item beside it for the person to compare. Plain is never sent.
type OutboxItem struct {
	SentItem
	Plain OutboxPlain `json:"plain"`
}

// OutboxPlain is what the record holds, from this computer.
type OutboxPlain struct {
	Type string `json:"type"`
	Name string `json:"name"`
	// Data is the item's JSON as it is sealed; empty for a deletion.
	Data string `json:"data,omitempty"`
}

// Outbox is the next batch and the last one sent.
type Outbox struct {
	Pending []OutboxItem `json:"pending"`
	// Batch is the next push's JSON body as it would go, whole, for the
	// person to copy and check. Its op_id is given when it is sent; each
	// send seals again with fresh nonces, so the ciphertext differs.
	Batch string     `json:"batch"`
	Last  *SentBatch `json:"last,omitempty"`
}

// Outbox builds what the next push would send now. It reads and seals; it
// sends nothing and writes nothing.
func (e *Engine) Outbox(ctx context.Context) (Outbox, error) {
	e.cycleMu.Lock()
	defer e.cycleMu.Unlock()
	st, err := readState(e.cfg.Dir)
	if err != nil {
		return Outbox{}, err
	}
	codec, err := e.cfg.Codec()
	if err != nil {
		return Outbox{}, err
	}
	defer codec.Close()
	here, err := e.locals(ctx, codec)
	if err != nil {
		return Outbox{}, err
	}
	out := Outbox{Pending: []OutboxItem{}, Last: st.LastSent}
	ids, dels := e.pushPlan(&st, here) // st is this call's copy: never written
	ids = e.addActivity(codec, &st, here, ids)
	var items []api.PushItem
	for _, id := range ids {
		l := here[id]
		it := l.it
		it.UpdatedAt = e.clamp(e.localTime(id, l, &st))
		it.DeviceID = e.cfg.Device
		sealed, err := codec.Seal(it, st.Versions[id])
		if err != nil {
			continue
		}
		items = append(items, sealed)
		out.Pending = append(out.Pending, OutboxItem{SentItem: summarize(sealed, 0),
			Plain: OutboxPlain{Type: it.Type, Name: nameOf(l), Data: string(it.Data)}})
	}
	for _, d := range dels {
		it := records.Item{Type: d.Type, LocalID: d.LocalID, Deleted: true,
			UpdatedAt: e.clamp(e.now().UTC().Format(time.RFC3339)), DeviceID: e.cfg.Device}
		sealed, err := codec.Seal(it, st.Versions[d.ID])
		if err != nil {
			continue
		}
		items = append(items, sealed)
		out.Pending = append(out.Pending, OutboxItem{SentItem: summarize(sealed, 0),
			Plain: OutboxPlain{Type: d.Type, Name: d.Name}})
	}
	if items == nil {
		items = []api.PushItem{}
	}
	b, err := json.MarshalIndent(api.Push{OpID: "", Epoch: codec.Epoch(), Records: items}, "", "  ")
	if err != nil {
		return Outbox{}, err
	}
	out.Batch = string(b)
	return out, nil
}
