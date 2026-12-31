package engine

import (
	"cmp"
	"slices"
	stdsync "sync"
	"time"

	"davish/internal/sync/link"
	"davish/internal/sync/records"
)

// Which servers each device of the account connected to last (spec 5.6,
// "activity"), for Settings → Account → Devices. It is kept in a file of its
// own and takes no part in the merge, the deletions or the history: a device
// writes its own list and only reads the others'.

const activityFile = "sync_activity.json"

// useEvery is how much later a new connection to the same server must be to
// count again, so a flapping connection does not write a record each time.
const useEvery = 10 * time.Minute

// activity is sync_activity.json: the lists by device id, of one account.
type activity struct {
	Account string                         `json:"account"`
	Devices map[string][]records.ServerUse `json:"devices"`
}

// activityMu guards the file: a connection writes it while a cycle runs.
var activityMu stdsync.Mutex

func readActivity(dir, account string) (activity, error) {
	var a activity
	err := readJSON(dir, activityFile, &a)
	if err != nil || a.Account != account || a.Devices == nil {
		a = activity{Account: account, Devices: map[string][]records.ServerUse{}}
	}
	return a, err
}

// NoteUse remembers that this device connected to server now. It keeps
// nothing on a computer that is not linked with account, unless the person
// shows the kinds of system on davish.app, which works without sync. When
// linked, the next cycle sends it: a connection makes no request of its own.
func NoteUse(dir, account, device, server, distro string, now time.Time) error {
	ls, err := link.ReadState(dir)
	if err != nil {
		return err
	}
	linked := ls.Step == link.StepLinked && ls.LastAccount == account
	if !linked && !ShowsSystems(dir, account, device) {
		return nil
	}
	activityMu.Lock()
	defer activityMu.Unlock()
	a, _ := readActivity(dir, account) // an unreadable file starts again
	list := a.Devices[device]
	if i := slices.IndexFunc(list, func(s records.ServerUse) bool { return s.ID == server }); i >= 0 {
		old := list[i]
		distro = cmp.Or(distro, old.Distro)
		at, err := time.Parse(time.RFC3339, old.At)
		if err == nil && distro == old.Distro && !now.Before(at) && now.Sub(at) < useEvery {
			return nil
		}
		list = slices.Delete(list, i, i+1)
	}
	list = slices.Insert(list, 0, records.ServerUse{ID: server, Distro: distro, At: now.UTC().Format(time.RFC3339)})
	a.Devices[device] = list[:min(len(list), records.MaxActivity)]
	return writeJSON(dir, activityFile, a)
}

// Activity is the servers each device of account connected to, by device
// id, the latest first, as this computer knows them.
func Activity(dir, account string) (map[string][]records.ServerUse, error) {
	activityMu.Lock()
	defer activityMu.Unlock()
	a, err := readActivity(dir, account)
	return a.Devices, err
}

// startActivity makes the pull read the whole account once when this
// computer has not read the lists yet: just linked, updated from a Davish
// that skipped them, or the file is damaged. Nothing is deleted or written
// again for it (spec 8.2).
func (e *Engine) startActivity(st *State) {
	if _, err := Activity(e.cfg.Dir, e.cfg.Account); err != nil {
		e.log().Warn("sync: the device activity could not be read, starting it again", "err", err)
		st.ActivityRead = false
	}
	if !st.ActivityRead {
		st.Cursor = ""
	}
}

// takeActivity keeps the lists the other devices sent. This device's own is
// what it is here, whatever the account says.
func (e *Engine) takeActivity(got []records.Opened, st *State) error {
	activityMu.Lock()
	defer activityMu.Unlock()
	a, err := readActivity(e.cfg.Dir, e.cfg.Account)
	changed := err != nil
	for _, o := range got {
		// On a first read the version may be known already and the list not.
		if o.Version < st.Versions[o.ID] {
			continue
		}
		st.Versions[o.ID] = o.Version
		if o.LocalID == e.cfg.Device {
			continue
		}
		if o.Deleted {
			delete(a.Devices, o.LocalID)
		} else {
			a.Devices[o.LocalID] = o.Activity.Servers
		}
		changed = true
	}
	if !changed {
		return nil
	}
	return writeJSON(e.cfg.Dir, activityFile, a)
}

// addActivity adds this device's own list to what a push sends, when it
// changed. It is called after pushPlan, so the list is never taken for an
// item the person has here, edited or deleted.
func (e *Engine) addActivity(codec *records.Codec, st *State, here map[string]local, ids []string) []string {
	all, err := Activity(e.cfg.Dir, e.cfg.Account)
	if err != nil || len(all[e.cfg.Device]) == 0 {
		return ids
	}
	it, err := records.FromActivity(e.cfg.Device, all[e.cfg.Device], e.now().UTC().Format(time.RFC3339))
	if err != nil {
		return ids
	}
	id, hash := codec.ID(it.Type, it.LocalID), fingerprint(it)
	if st.Hashes[id] == hash {
		return ids
	}
	here[id] = local{it: it, hash: hash}
	return append(ids, id)
}
