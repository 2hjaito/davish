package link

import (
	"context"
	"sort"

	"davish/internal/sync/api"
)

// batchBytes keeps a batch well under the server's 4 MiB, which counts the
// JSON the ciphertext travels in.
const batchBytes = api.MaxPushBytes / 2

// push is step 6: it seals what only this computer has, and the local side
// of each difference this computer wins, and uploads it in batches. Each
// batch is stored in link_state.json before it is sent, so a crash while it
// is on the way sends the very same batch again (send). versions holds the
// server's version of every record it accepted; conflict is true when one
// was refused because the account changed meanwhile, and the caller pulls
// and tries again.
func (l *Linker) push(ctx context.Context, st *State, p plan, res *Result) (versions map[string]int64, conflict bool, err error) {
	ids := make([]string, 0, len(p.upload))
	for id := range p.upload {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	stamp := l.now().UTC().Format("2006-01-02T15:04:05Z")
	versions = map[string]int64{}
	var batch []api.PushItem
	size := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		opID, err := newOpID()
		if err != nil {
			return err
		}
		st.Pending = &Pending{OpID: opID, Epoch: l.Codec.Epoch(), Records: batch}
		if err := writeState(l.Dir, *st); err != nil {
			return err
		}
		v, c, err := l.send(ctx, st)
		if err != nil {
			return err
		}
		for id, ver := range v {
			versions[id] = ver
		}
		conflict = conflict || c
		res.Uploaded += len(v)
		batch, size = nil, 0
		return nil
	}
	for _, id := range ids {
		lc := p.local[id]
		it := lc.item
		if it.UpdatedAt == "" {
			it.UpdatedAt = stamp
		}
		it.DeviceID = l.Device
		sealed, err := l.Codec.Seal(it, p.upload[id])
		if err != nil {
			// The plan only uploads what passed the checks; a seal that
			// fails is a bug, and the item stays here.
			l.log().Warn("sync record not sealed", "op", "link", "type", it.Type, "err", err)
			continue
		}
		if len(batch) == api.MaxPushRecords || size+len(sealed.Ciphertext) > batchBytes {
			if err := flush(); err != nil {
				return nil, false, err
			}
		}
		batch = append(batch, sealed)
		size += len(sealed.Ciphertext)
	}
	if err := flush(); err != nil {
		return nil, false, err
	}
	return versions, conflict, nil
}

// send uploads st.Pending and clears it once the server answered.
func (l *Linker) send(ctx context.Context, st *State) (versions map[string]int64, conflict bool, err error) {
	pd := st.Pending
	results, err := l.Remote.Push(ctx, api.Push{OpID: pd.OpID, Epoch: pd.Epoch, Records: pd.Records})
	if err != nil {
		return nil, false, err
	}
	if err := l.at("sent"); err != nil {
		return nil, false, err
	}
	versions = map[string]int64{}
	for _, r := range results {
		if r.Status == api.PushOK {
			versions[r.ID] = r.Version
		} else {
			conflict = true
		}
	}
	st.Pending = nil
	if err := writeState(l.Dir, *st); err != nil {
		return nil, false, err
	}
	return versions, conflict, nil
}
