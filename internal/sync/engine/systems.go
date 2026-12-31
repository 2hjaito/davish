package engine

import (
	"cmp"
	"context"
	"slices"
	stdsync "sync"

	"davish/internal/store"
)

// The kinds of system this device connected to ("ubuntu", "windows"…), shown
// on davish.app when the person turns that on (spec 7). Unlike everything
// else about their servers, davish.app can read them, so it is off until
// asked for, on each device, and turning it off takes them back.

const systemsFile = "sync_systems.json"

// systems is sync_systems.json, of one sign-in of one device: signing in
// again starts turned off.
type systems struct {
	Account string `json:"account"`
	Device  string `json:"device"`
	Show    bool   `json:"show"`
	// Sent is what davish.app has. Unsure means a request may or may not
	// have arrived, so the list is sent again, whatever it is.
	Sent   []string `json:"sent,omitempty"`
	Unsure bool     `json:"unsure,omitempty"`
}

// systemsMu guards the file and is held while a list is sent, so a cycle
// cannot send one after the person turned it off.
var systemsMu stdsync.Mutex

// SystemsSender is a link.Remote that can also send the kinds of system.
type SystemsSender interface {
	SetSystems(ctx context.Context, systems []string) error
}

func readSystems(dir, account, device string) systems {
	var s systems
	if err := readJSON(dir, systemsFile, &s); err != nil {
		// Unreadable: off, and what davish.app has is not known.
		return systems{Account: account, Device: device, Unsure: true}
	}
	if s.Account != account || s.Device != device {
		return systems{Account: account, Device: device}
	}
	return s
}

// ShowsSystems tells whether this device shows its kinds of system on
// davish.app.
func ShowsSystems(dir, account, device string) bool {
	systemsMu.Lock()
	defer systemsMu.Unlock()
	return readSystems(dir, account, device).Show
}

// ShowSystems turns that on or off and tells davish.app at once. The choice
// is kept when that fails: the next cycle sends it.
func ShowSystems(ctx context.Context, dir string, st *store.Store, to SystemsSender, account, device string, show bool) error {
	systemsMu.Lock()
	defer systemsMu.Unlock()
	s := readSystems(dir, account, device)
	s.Show = show
	if err := writeJSON(dir, systemsFile, s); err != nil {
		return err
	}
	return sendSystems(ctx, dir, st, to, s)
}

// sendSystems sends the list when davish.app does not have it. Call it with
// systemsMu held.
func sendSystems(ctx context.Context, dir string, st *store.Store, to SystemsSender, s systems) error {
	list := []string{}
	if s.Show {
		var err error
		if list, err = systemsOf(ctx, dir, st, s.Account, s.Device); err != nil {
			return err
		}
	}
	if !s.Unsure && slices.Equal(list, s.Sent) {
		return nil
	}
	s.Unsure = true
	if err := writeJSON(dir, systemsFile, s); err != nil {
		return err
	}
	if err := to.SetSystems(ctx, list); err != nil {
		return err
	}
	s.Sent, s.Unsure = list, false
	return writeJSON(dir, systemsFile, s)
}

// systemsOf is the kinds of system of the servers this device connected to
// and still has, sorted, so the order does not tell which was used last.
func systemsOf(ctx context.Context, dir string, st *store.Store, account, device string) ([]string, error) {
	uses, err := Activity(dir, account)
	if err != nil {
		return nil, err
	}
	servers, err := st.Servers(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, u := range uses[device] {
		i := slices.IndexFunc(servers, func(s store.Server) bool { return s.ID == u.ID })
		if i < 0 {
			continue
		}
		if kind := cmp.Or(u.Distro, servers[i].Distro); kind != "" {
			out = append(out, kind)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// ShareSystems sends the list when davish.app does not have it, on a
// computer where no cycle does: signed in, with sync not set up. It makes no
// request when nothing changed, or when it was never turned on.
func ShareSystems(ctx context.Context, dir string, st *store.Store, to SystemsSender, account, device string) error {
	systemsMu.Lock()
	defer systemsMu.Unlock()
	return sendSystems(ctx, dir, st, to, readSystems(dir, account, device))
}

// shareSystems is the cycle's part: it never fails the cycle.
func (e *Engine) shareSystems(ctx context.Context) {
	to, ok := e.cfg.Remote.(SystemsSender)
	if !ok {
		return
	}
	systemsMu.Lock()
	defer systemsMu.Unlock()
	s := readSystems(e.cfg.Dir, e.cfg.Account, e.cfg.Device)
	if err := sendSystems(ctx, e.cfg.Dir, e.cfg.Store, to, s); err != nil {
		e.log().Warn("sync: could not send the kinds of system", "err", err)
	}
}
