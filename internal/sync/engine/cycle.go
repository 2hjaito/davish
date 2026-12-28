package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"davish/internal/portable"
	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/link"
	"davish/internal/sync/records"
)

// One cycle: pull what the account changed, apply it where this computer
// did not change the same item, settle the items both sides changed (spec
// 8.4), then push what this computer changed. A conflicting push pulls and
// tries again, a few rounds at most.

// maxRounds bounds pull-and-push rounds in one cycle when pushes conflict.
const maxRounds = 3

// batchBytes keeps a batch well under the server's 4 MiB, which counts the
// JSON the ciphertext travels in.
const batchBytes = api.MaxPushBytes / 2

// Errors a cycle stops on, besides the network's.
var (
	// ErrNotLinked: this computer has not finished linking with the
	// signed-in account; nothing syncs until it has.
	ErrNotLinked = errors.New("sync: this computer is not linked with the account")
	// ErrBusy: the account kept changing under the pushes.
	ErrBusy = errors.New("sync: the account kept changing")
)

// local is one item of this computer with its fingerprint.
type local struct {
	it   records.Item
	hash string
}

// fingerprint is what identifies an item's content: its type, local id and
// data, never its time or device.
func fingerprint(it records.Item) string {
	h := sha256.New()
	h.Write([]byte(it.Type))
	h.Write([]byte{0})
	h.Write([]byte(it.LocalID))
	h.Write([]byte{0})
	h.Write(it.Data)
	return hex.EncodeToString(h.Sum(nil))
}

// locals reads this computer's items by record id. An item the checks would
// refuse on another device stays here and is left out.
func (e *Engine) locals(ctx context.Context, codec *records.Codec) (map[string]local, error) {
	servers, err := e.cfg.Store.Servers(ctx)
	if err != nil {
		return nil, err
	}
	all, err := e.cfg.Settings.All()
	if err != nil {
		return nil, err
	}
	out := map[string]local{}
	stamp := e.now().UTC().Format(time.RFC3339)
	add := func(it records.Item) {
		// Checked as it would be sealed: with this device and a time.
		chk := it
		chk.DeviceID = e.cfg.Device
		if chk.UpdatedAt == "" {
			chk.UpdatedAt = stamp
		}
		if _, err := records.Check(chk); err != nil {
			return
		}
		out[codec.ID(it.Type, it.LocalID)] = local{it: it, hash: fingerprint(it)}
	}
	for _, s := range servers {
		if it, err := records.FromServer(s); err == nil {
			add(it)
		}
	}
	for _, it := range records.FromSettings(all) {
		add(it)
	}
	snippets, _ := records.FromSnippets(all)
	for _, it := range snippets {
		add(it)
	}
	return out, nil
}

// Cycle runs one pull and push. It returns ErrNotLinked when this computer
// has not linked with the account.
func (e *Engine) Cycle(ctx context.Context) error {
	e.cycleMu.Lock()
	defer e.cycleMu.Unlock()
	ls, err := link.ReadState(e.cfg.Dir)
	if err != nil {
		return err
	}
	if ls.Step != link.StepLinked || ls.LastAccount != e.cfg.Account {
		return ErrNotLinked
	}
	codec, err := e.cfg.Codec()
	if err != nil {
		return err
	}
	defer codec.Close()
	st, err := readState(e.cfg.Dir)
	if err != nil {
		return err
	}
	if st.Account != "" && st.Account != e.cfg.Account {
		return ErrNotLinked
	}
	st.Account = e.cfg.Account
	e.unpark(ctx, &st)
	if st.Pending != nil && st.Pending.Epoch < codec.Epoch() {
		// Sealed under keys the account no longer uses (a re-key, spec
		// 6.4); the server would refuse it for good. What of it arrived
		// before was carried through the re-key; the rest is still a
		// change here, since only a sent batch records its hashes, and
		// push seals it again.
		st.Pending = nil
	}
	if st.Pending != nil {
		if _, err := e.send(ctx, &st); err != nil {
			return err
		}
	}
	for range maxRounds {
		if err := e.pull(ctx, codec, &st); err != nil {
			return err
		}
		conflict, err := e.push(ctx, codec, &st)
		if err != nil {
			return err
		}
		if !conflict {
			e.shareSystems(ctx)
			return nil
		}
	}
	return ErrBusy
}

// markDirty records when each local change was first seen, and sets the
// fingerprint of items that already match the account (after a link).
func (e *Engine) markDirty(st *State, here map[string]local) {
	now := e.now().UTC().Format(time.RFC3339)
	heldIn := map[string]bool{}
	if st.Held != nil {
		for _, d := range st.Held.Incoming {
			heldIn[d.ID] = true
		}
	}
	for id, l := range here {
		st.Refs[id] = Ref{Type: l.it.Type, LocalID: l.it.LocalID}
		known, ok := st.Hashes[id]
		switch {
		case heldIn[id]:
			// The account deleted it and the person has not decided yet:
			// neither applied nor sent back.
		case !ok && st.Tombstones[id] > 0:
			// The account deleted it and it is here again (kept, put back
			// with Undo, or made anew): it goes up as a new version.
			if st.DirtyAt[id] == "" {
				st.DirtyAt[id] = now
			}
		case !ok && st.Versions[id] > 0 && st.DirtyAt[id] == "":
			// Linked, never seen by the engine: the link made both sides
			// alike, so this is the item as the account has it.
			st.Hashes[id] = l.hash
		case known != l.hash && st.DirtyAt[id] == "":
			st.DirtyAt[id] = now
		case known == l.hash:
			delete(st.DirtyAt, id)
		}
	}
}

// pull reads the account's changes from st.Cursor and applies them.
func (e *Engine) pull(ctx context.Context, codec *records.Codec, st *State) error {
	here, err := e.locals(ctx, codec)
	if err != nil {
		return err
	}
	e.markDirty(st, here)
	e.startActivity(st)
	var got, uses []records.Opened
	cursor := st.Cursor
	var pages api.Pages
	for {
		if err := pages.Next(cursor); err != nil {
			return err
		}
		page, err := e.cfg.Remote.Pull(ctx, cursor)
		if errors.Is(err, api.ErrCursorExpired) && cursor != "" {
			// Too old: read everything again and merge. Nothing is
			// deleted for being absent (spec 8.2).
			if err := pages.Restart(); err != nil {
				return err
			}
			cursor, got, uses = "", nil, nil
			continue
		}
		if err != nil {
			return err
		}
		// Another device re-keyed (spec 6.4). Skipping what this key cannot
		// open would move the cursor past it for good; stop instead, keep
		// the cursor, and read it all again once unlocked at the new epoch.
		if page.Epoch > codec.Epoch() {
			return api.ErrStaleEpoch
		}
		for _, r := range page.Records {
			if r.Epoch > codec.Epoch() {
				return api.ErrStaleEpoch
			}
			o, err := codec.Open(r)
			if err != nil {
				e.log().Warn("sync record skipped", "op", "pull", "id", r.ID, "err", err)
				continue
			}
			if o.Type == records.TypeActivity {
				uses = append(uses, o)
				continue
			}
			got = append(got, o)
		}
		cursor = page.Cursor
		if !page.More {
			break
		}
	}
	if err := e.takeActivity(uses, st); err != nil {
		return err
	}
	apply := map[string]records.Opened{}
	var dels []Deletion
	var lost []HistoryEntry
	now := e.now().UTC().Format(time.RFC3339)
	for _, o := range got {
		seen := st.Versions[o.ID]
		if o.Version <= seen {
			continue // already here, or older than what is
		}
		st.Versions[o.ID] = o.Version
		if o.Deleted {
			st.Tombstones[o.ID] = o.Version
			l, ok := here[o.ID]
			// Only what this device received from this account before is
			// deleted, never what merely looks the same (spec 8.7).
			if !ok || seen == 0 {
				continue
			}
			if l.hash != st.Hashes[o.ID] && !e.accountWins(o, l, st) {
				continue // edited here after the deletion: it goes back up
			}
			dels = append(dels, Deletion{ID: o.ID, Type: l.it.Type, LocalID: l.it.LocalID, Name: nameOf(l), Version: o.Version})
			continue
		}
		delete(st.Tombstones, o.ID)
		l, ok := here[o.ID]
		dirty := ok && l.hash != st.Hashes[o.ID]
		if !dirty {
			apply[o.ID] = o
			continue
		}
		if e.accountWins(o, l, st) {
			lost = append(lost, HistoryEntry{ID: o.ID, Type: l.it.Type, LocalID: l.it.LocalID, Data: l.it.Data,
				UpdatedAt: e.localTime(o.ID, l, st), DeviceID: e.cfg.Device, Side: "here", LostAt: now})
			apply[o.ID] = o
			continue
		}
		// This computer's change wins: it goes up over the account's
		// version, which is kept in history here.
		lost = append(lost, HistoryEntry{ID: o.ID, Type: o.Type, LocalID: o.LocalID, Data: o.Data,
			UpdatedAt: o.UpdatedAt, DeviceID: o.DeviceID, Side: "account", LostAt: now})
	}
	if err := e.keep(lost); err != nil {
		return err
	}
	if len(apply) > 0 {
		if err := e.write(ctx, apply); err != nil {
			return err
		}
		after, err := e.locals(ctx, codec)
		if err != nil {
			return err
		}
		for id := range apply {
			if l, ok := after[id]; ok {
				st.Hashes[id] = l.hash
			}
			delete(st.DirtyAt, id)
		}
	}
	if len(dels) > 0 {
		if st.Held != nil {
			// Already waiting: what this pull adds waits with them.
			for _, d := range dels {
				if !slices.ContainsFunc(st.Held.Incoming, func(x Deletion) bool { return x.ID == d.ID }) {
					st.Held.Incoming = append(st.Held.Incoming, d)
				}
			}
		} else if e.tooManyWithRecent(st, dels, here) {
			st.Held = &Held{Incoming: dels}
		} else {
			after, err := e.locals(ctx, codec)
			if err != nil {
				return err
			}
			if err := e.deleteHere(ctx, st, after, dels); err != nil {
				return err
			}
			at := e.now().UTC().Format(time.RFC3339)
			for _, d := range dels {
				st.RecentDeletes = append(st.RecentDeletes, RecentDelete{Type: d.Type, At: at})
			}
		}
	}
	st.Cursor, st.ActivityRead = cursor, true
	return writeState(e.cfg.Dir, *st)
}

// localTime is when the local copy of id changed: a server keeps its own
// time, a setting or saved command the time the change was first seen.
func (e *Engine) localTime(id string, l local, st *State) string {
	if l.it.UpdatedAt != "" {
		return l.it.UpdatedAt
	}
	if t := st.DirtyAt[id]; t != "" {
		return t
	}
	return e.now().UTC().Format(time.RFC3339)
}

// accountWins settles a change made on both sides: the later wins, a tie
// goes to the larger device id (spec 8.4).
func (e *Engine) accountWins(o records.Opened, l local, st *State) bool {
	// A time far ahead is taken as the server's now plus clockSkew, as
	// this computer's own edits are: a record cannot win every conflict,
	// a deletion included, by claiming to be from the future.
	there, err1 := time.Parse(time.RFC3339, o.UpdatedAt)
	if err1 == nil {
		there, _ = time.Parse(time.RFC3339, e.clamp(o.UpdatedAt))
	}
	mine, err2 := time.Parse(time.RFC3339, e.localTime(o.ID, l, st))
	switch {
	case err1 != nil && err2 != nil:
		return o.DeviceID > e.cfg.Device
	case err1 != nil:
		return false
	case err2 != nil:
		return true
	case !there.Equal(mine):
		return there.After(mine)
	}
	return o.DeviceID > e.cfg.Device
}

// keep adds the losing copies to the local history.
func (e *Engine) keep(lost []HistoryEntry) error {
	if len(lost) == 0 {
		return nil
	}
	h, err := readHistory(e.cfg.Dir)
	if err != nil {
		// Set the unreadable file aside rather than write over it: what it
		// held may be the copy an Undo needs, and it can still be read by
		// hand.
		aside := historyFile + ".broken-" + e.now().UTC().Format("20060102T150405Z")
		if rerr := os.Rename(filepath.Join(e.cfg.Dir, historyFile), filepath.Join(e.cfg.Dir, aside)); rerr != nil {
			return fmt.Errorf("sync: history unreadable and not set aside: %w", err)
		}
		e.log().Warn("sync history unreadable, set aside and started again", "file", aside, "err", err)
		h = nil
	}
	for _, x := range lost {
		h = keepHistory(h, x, e.now())
	}
	return writeJSON(e.cfg.Dir, historyFile, h)
}

// write brings the account's items into this computer's stores.
func (e *Engine) write(ctx context.Context, items map[string]records.Opened) error {
	return writeItems(ctx, e.cfg.Store, e.cfg.Settings, items, e.forgetMovedPassword)
}

// writeItems brings items into the stores: servers in one write, settings
// and saved commands in another. moved, when set, is told of each server
// whose copy here is replaced, before and after.
func writeItems(ctx context.Context, st *store.Store, set *store.Settings, items map[string]records.Opened, moved func(old, now store.Server)) error {
	servers, err := st.Servers(ctx)
	if err != nil {
		return err
	}
	byID := map[string]store.Server{}
	for _, s := range servers {
		byID[s.ID] = s
	}
	var put []store.Server
	var fields, snippets []records.Opened
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		o := items[id]
		switch o.Type {
		case records.TypeServer:
			srv := o.Server
			if old, ok := byID[srv.ID]; ok {
				srv.Version = old.Version
				// The control socket is this machine's (as the link keeps it).
				if srv.ProxyCommand == "" && srv.JumpID == "" {
					srv.ControlPath = old.ControlPath
				}
				if moved != nil {
					moved(old, srv)
				}
			}
			put = append(put, srv)
		case records.TypeSetting:
			fields = append(fields, o)
		case records.TypeSnippet:
			snippets = append(snippets, o)
		}
	}
	if len(fields) > 0 || len(snippets) > 0 {
		all, err := set.All()
		if err != nil {
			return err
		}
		if w := settingWrites(all, fields, snippets); len(w) > 0 {
			if err := set.Update(w, nil); err != nil {
				return err
			}
		}
	}
	if len(put) > 0 {
		// ApplyImport checks each server as an import does and never
		// carries a proxy command's trust (ADR 0031).
		if err := st.ApplyImport(ctx, put, nil); err != nil {
			return err
		}
	}
	return nil
}

// settingWrites are the keys of settings.json to write for fields (settings
// on the allowlist) and snippets (saved commands, matched by id).
func settingWrites(all map[string]string, fields, snippets []records.Opened) map[string]string {
	set := map[string]string{}
	if len(fields) > 0 {
		obj := map[string]json.RawMessage{}
		if json.Unmarshal([]byte(all[portable.SettingsKey]), &obj) != nil || obj == nil {
			obj = map[string]json.RawMessage{}
		}
		for _, o := range fields {
			obj[o.Setting.Key] = o.Setting.Value
		}
		if b, err := json.Marshal(obj); err == nil {
			set[portable.SettingsKey] = string(b)
		}
	}
	if len(snippets) > 0 {
		var list []json.RawMessage
		if json.Unmarshal([]byte(all[records.SnippetsKey]), &list) != nil {
			list = nil
		}
		for _, o := range snippets {
			b, err := json.Marshal(o.Snippet)
			if err != nil {
				continue
			}
			at := -1
			for i, raw := range list {
				var s struct {
					ID string `json:"id"`
				}
				if json.Unmarshal(raw, &s) == nil && s.ID == o.Snippet.ID {
					at = i
					break
				}
			}
			if at >= 0 {
				list[at] = b
			} else {
				list = append(list, b)
			}
		}
		if b, err := json.Marshal(list); err == nil {
			set[records.SnippetsKey] = string(b)
		}
	}
	return set
}

// push seals what this computer changed and sends it in batches. conflict
// is true when the account changed meanwhile; the caller pulls again.
func (e *Engine) push(ctx context.Context, codec *records.Codec, st *State) (conflict bool, err error) {
	here, err := e.locals(ctx, codec)
	if err != nil {
		return false, err
	}
	ids, allowed := e.pushPlan(st, here)
	ids = e.addActivity(codec, st, here, ids)

	var batch []api.PushItem
	hashes := map[string]string{}
	deleted := map[string]bool{}
	size := 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		opID, err := newOpID()
		if err != nil {
			return err
		}
		st.Pending = &Pending{OpID: opID, Epoch: codec.Epoch(), Records: batch, Hashes: hashes, Deleted: deleted}
		if err := writeState(e.cfg.Dir, *st); err != nil {
			return err
		}
		c, err := e.send(ctx, st)
		if err != nil {
			return err
		}
		conflict = conflict || c
		batch, hashes, deleted, size = nil, map[string]string{}, map[string]bool{}, 0
		return nil
	}
	for _, id := range ids {
		l := here[id]
		it := l.it
		it.UpdatedAt = e.clamp(e.localTime(id, l, st))
		it.DeviceID = e.cfg.Device
		sealed, err := codec.Seal(it, st.Versions[id])
		if err != nil {
			e.log().Warn("sync record not sealed", "op", "push", "type", it.Type, "err", err)
			continue
		}
		if len(batch) == api.MaxPushRecords || size+len(sealed.Ciphertext) > batchBytes {
			if err := flush(); err != nil {
				return false, err
			}
		}
		batch = append(batch, sealed)
		hashes[sealed.ID] = l.hash
		size += len(sealed.Ciphertext)
	}
	for _, d := range allowed {
		it := records.Item{Type: d.Type, LocalID: d.LocalID, Deleted: true,
			UpdatedAt: e.clamp(e.now().UTC().Format(time.RFC3339)), DeviceID: e.cfg.Device}
		sealed, err := codec.Seal(it, st.Versions[d.ID])
		if err != nil {
			e.log().Warn("sync deletion not sealed", "op", "push", "type", d.Type, "err", err)
			continue
		}
		if len(batch) == api.MaxPushRecords || size+len(sealed.Ciphertext) > batchBytes {
			if err := flush(); err != nil {
				return false, err
			}
		}
		batch = append(batch, sealed)
		deleted[sealed.ID] = true
		size += len(sealed.Ciphertext)
	}
	if err := flush(); err != nil {
		return false, err
	}
	// Held deletions and the dirty times are kept even when nothing went.
	return conflict, writeState(e.cfg.Dir, *st)
}

// send uploads st.Pending and records the answer.
func (e *Engine) send(ctx context.Context, st *State) (conflict bool, err error) {
	pd := st.Pending
	results, err := e.cfg.Remote.Push(ctx, api.Push{OpID: pd.OpID, Epoch: pd.Epoch, Records: pd.Records})
	if err != nil {
		return false, err
	}
	sent := &SentBatch{OpID: pd.OpID, At: e.now().UTC().Format(time.RFC3339), Epoch: pd.Epoch}
	versions := map[string]int64{}
	for _, r := range results {
		if r.Status == api.PushOK {
			versions[r.ID] = r.Version
		}
	}
	for _, it := range pd.Records {
		if v, ok := versions[it.ID]; ok {
			sent.Records = append(sent.Records, summarize(it, v))
		}
	}
	if len(sent.Records) > 0 {
		st.LastSent = sent
	}
	for _, r := range results {
		if r.Status == api.PushOK {
			st.Versions[r.ID] = r.Version
			delete(st.DirtyAt, r.ID)
			if pd.Deleted[r.ID] {
				st.Tombstones[r.ID] = r.Version
				delete(st.Hashes, r.ID)
				st.Allowed = slices.DeleteFunc(st.Allowed, func(x string) bool { return x == r.ID })
				continue
			}
			if h, ok := pd.Hashes[r.ID]; ok {
				st.Hashes[r.ID] = h
			}
			delete(st.Tombstones, r.ID)
			continue
		}
		conflict = true
	}
	st.Pending = nil
	if err := writeState(e.cfg.Dir, *st); err != nil {
		return false, err
	}
	return conflict, nil
}

func newOpID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("sync: op id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

// clockSkew is how far ahead of the server's time an edit may claim to be
// (spec 8.4), so a computer whose clock runs fast cannot win every conflict.
const clockSkew = 5 * time.Minute

// serverClock is a Remote that knows the server's time now.
type serverClock interface {
	ServerNow() (time.Time, bool)
}

// clamp keeps at no later than the server's time plus clockSkew, when the
// Remote knows it.
func (e *Engine) clamp(at string) string {
	sc, ok := e.cfg.Remote.(serverClock)
	if !ok {
		return at
	}
	now, ok := sc.ServerNow()
	if !ok {
		return at
	}
	t, err := time.Parse(time.RFC3339, at)
	limit := now.Add(clockSkew).UTC().Truncate(time.Second)
	if err != nil || t.After(limit) {
		return limit.Format(time.RFC3339)
	}
	return at
}

// pushPlan is what the next push sends: the local items changed here, and
// this computer's deletions that may go (under the limit, or confirmed).
// Deletions over the limit are put in st.Held instead.
func (e *Engine) pushPlan(st *State, here map[string]local) (ids []string, allowed []Deletion) {
	e.markDirty(st, here)
	for id, l := range here {
		if l.hash != st.Hashes[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	gone := outgoing(st, here)
	var waiting []Deletion
	for _, d := range gone {
		if slices.Contains(st.Allowed, d.ID) {
			allowed = append(allowed, d)
		} else {
			waiting = append(waiting, d)
		}
	}
	if len(waiting) > 0 {
		total := countTypes(here)
		for _, d := range waiting {
			total[d.Type]++
		}
		if tooMany(waiting, total) {
			// Too much is gone from this computer at once: the person says
			// whether the other computers lose it too.
			if st.Held == nil {
				st.Held = &Held{}
			}
			st.Held.Outgoing = waiting
		} else {
			allowed = append(allowed, waiting...)
			if st.Held != nil {
				st.Held.Outgoing = nil
			}
		}
	} else if st.Held != nil {
		st.Held.Outgoing = nil
	}
	if st.Held.Empty() {
		st.Held = nil
	}

	return ids, allowed
}

// forgetMovedPassword removes the password saved here for a server whose
// host, port or user a sync changed: Davish sends a saved password without
// asking, and it was saved for where the server pointed before. The next
// connection asks for it again, so a changed record cannot carry it to
// another machine.
func (e *Engine) forgetMovedPassword(old, now store.Server) {
	if e.cfg.Secrets == nil || (old.Host == now.Host && old.Port == now.Port && old.User == now.User) {
		return
	}
	err := e.cfg.Secrets.Delete(old.ID, store.SecretPassword)
	switch {
	case errors.Is(err, store.ErrNoSecret):
	case err != nil:
		e.log().Warn("sync: could not remove a password saved for another address", "server", old.ID, "err", err)
	default:
		e.log().Info("sync: the server's address changed; its saved password will be asked for again", "server", old.ID)
	}
}
