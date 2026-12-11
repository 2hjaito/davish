package engine

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/records"
)

// twoLinked is an account with computers A and B, both linked. A starts
// with one server, which B receives when it links.
func twoLinked(t *testing.T) (*account, *computer, *computer) {
	t.Helper()
	acc := newAccount(t)
	a := acc.join(t, "A")
	a.server(t, "web", "web.example")
	a.link(t)
	b := acc.join(t, "B")
	b.link(t)
	if _, ok := b.byName(t)["web"]; !ok {
		t.Fatal("B did not get A's server when linking")
	}
	return acc, a, b
}

func TestAnEditOnOneComputerReachesTheOther(t *testing.T) {
	_, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)

	web := a.byName(t)["web"]
	web.Host = "web2.example"
	a.save(t, web)
	a.server(t, "db", "db.example")
	a.setting(t, "theme", "dark")
	cycle(t, ea)
	cycle(t, eb)

	got := b.byName(t)
	if got["web"].Host != "web2.example" || got["web"].ID != web.ID {
		t.Fatalf("B's web = %+v", got["web"])
	}
	if _, ok := got["db"]; !ok {
		t.Fatal("B did not get the new server")
	}
	if b.settingOf(t, "theme") != "dark" {
		t.Fatalf("B's theme = %v", b.settingOf(t, "theme"))
	}

	// And back: B's change reaches A, and nothing goes up again for it.
	db := got["db"]
	db.Name = "database"
	b.save(t, db)
	cycle(t, eb)
	cycle(t, ea)
	if _, ok := a.byName(t)["database"]; !ok {
		t.Fatal("A did not get B's rename")
	}
	st, _ := readState(a.dir)
	if len(st.DirtyAt) != 0 {
		t.Fatalf("A thinks it changed something after applying B's change: %v", st.DirtyAt)
	}
}

func TestAChangeOnBothSidesGoesToTheLaterOneAndKeepsTheOther(t *testing.T) {
	_, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)

	wa := a.byName(t)["web"]
	wa.Host = "from-a.example"
	a.save(t, wa)
	// The store stamps whole seconds: B's edit is later.
	time.Sleep(1100 * time.Millisecond)
	wb := b.byName(t)["web"]
	wb.Host = "from-b.example"
	b.save(t, wb)

	cycle(t, ea) // A's edit goes up first
	cycle(t, eb) // B sees it, keeps its own (later), pushes it
	cycle(t, ea)

	for name, c := range map[string]*computer{"A": a, "B": b} {
		if h := c.byName(t)["web"].Host; h != "from-b.example" {
			t.Errorf("%s's web = %s, want B's later edit", name, h)
		}
	}
	hb, _ := readHistory(b.dir)
	if len(hb) != 1 || hb[0].Side != "account" {
		t.Fatalf("B's history = %+v, want A's losing copy", hb)
	}
	// A's edit was accepted before B's replaced it: for A that is an
	// update, not a conflict here, and its version stays in the account's
	// own history (spec 8.4), not in A's.
	ha, _ := readHistory(a.dir)
	if len(ha) != 0 {
		t.Fatalf("A's history = %+v, want none", ha)
	}
}

// failAfterPush applies the push on the server and then reports a failure,
// as a connection lost before the answer.
type failAfterPush struct {
	r    *computer
	fail bool
}

func (f *failAfterPush) Pull(ctx context.Context, cursor string) (api.PullPage, error) {
	return f.r.remote.Pull(ctx, cursor)
}

func (f *failAfterPush) Push(ctx context.Context, in api.Push) ([]api.PushResult, error) {
	res, err := f.r.remote.Push(ctx, in)
	if f.fail {
		f.fail = false
		return nil, errors.New("connection lost")
	}
	return res, err
}

func TestALostAnswerSendsTheSameBatchAgain(t *testing.T) {
	_, a, b := twoLinked(t)
	fa := &failAfterPush{r: a}
	ea := a.engine(fa)
	cycle(t, ea)
	a.server(t, "db", "db.example")
	fa.fail = true
	if err := ea.Cycle(context.Background()); err == nil {
		t.Fatal("the lost answer was not reported")
	}
	st, _ := readState(a.dir)
	if st.Pending == nil {
		t.Fatal("no pending batch kept")
	}
	op := st.Pending.OpID
	cycle(t, ea)
	st, _ = readState(a.dir)
	if st.Pending != nil || len(st.DirtyAt) != 0 {
		t.Fatalf("after the retry: pending %v, dirty %v", st.Pending, st.DirtyAt)
	}
	_ = op
	eb := b.engine(nil)
	cycle(t, eb)
	if _, ok := b.byName(t)["db"]; !ok {
		t.Fatal("B did not get the server pushed twice")
	}
}

func TestAnExpiredCursorReadsEverythingAndDeletesNothing(t *testing.T) {
	acc, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)
	b.server(t, "only-b", "b.example") // never pushed yet
	a.server(t, "db", "db.example")
	cycle(t, ea)

	acc.srv.ExpireCursors(true)
	cycle(t, eb)
	got := b.byName(t)
	if _, ok := got["db"]; !ok {
		t.Fatal("B missed A's server after the full read")
	}
	if _, ok := got["only-b"]; !ok {
		t.Fatal("B lost its own server on the full read")
	}
}

func TestADeletionFromTheAccountIsNotAppliedYet(t *testing.T) {
	_, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)

	// A tombstone for web, as another device would push it.
	web := a.byName(t)["web"]
	codec, _ := a.codec()
	defer codec.Close()
	st, _ := readState(a.dir)
	id := codec.ID(records.TypeServer, web.ID)
	tomb, err := codec.Seal(records.Item{Type: records.TypeServer, LocalID: web.ID, Deleted: true,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339), DeviceID: a.device}, st.Versions[id])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.remote.Push(context.Background(), api.Push{OpID: "00000000-0000-4000-8000-000000000001", Epoch: 1, Records: []api.PushItem{tomb}}); err != nil {
		t.Fatal(err)
	}

	cycle(t, eb)
	if _, ok := b.byName(t)["web"]; !ok {
		t.Fatal("B deleted a server because the account did (that is S7's, with its checks)")
	}
	sb, _ := readState(b.dir)
	if sb.Tombstones[id] == 0 {
		t.Fatal("B did not note the tombstone")
	}
}

func TestAProxyCommandArrivesUnconfirmed(t *testing.T) {
	_, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)
	s := a.save(t, store.Server{Name: "jump", Host: "j.example", Port: 22, User: "deploy", Auth: store.AuthPassword,
		ProxyCommand: "ssh -W %h:%p bastion"})
	if err := a.st.ConfirmProxy(context.Background(), s.ID, store.ProxyHash(s.ProxyCommand)); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	cycle(t, eb)
	got, ok := b.byName(t)["jump"]
	if !ok || got.ProxyCommand != s.ProxyCommand {
		t.Fatalf("B's jump = %+v", got)
	}
	if got.ProxyTrust != "" {
		t.Fatal("a proxy command arrived trusted")
	}
}

func TestNothingRunsBeforeTheComputerIsLinked(t *testing.T) {
	acc := newAccount(t)
	a := acc.join(t, "A")
	a.server(t, "web", "web.example")
	hits := acc.srv.Hits()
	if err := a.engine(nil).Cycle(context.Background()); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("cycle before linking = %v", err)
	}
	if acc.srv.Hits() != hits {
		t.Fatal("an unlinked computer talked to the API")
	}
}

func TestTheLoopPushesAfterALocalChange(t *testing.T) {
	_, a, b := twoLinked(t)
	ea := a.engine(nil)
	ea.cfg.PushDelay = 50 * time.Millisecond
	states := make(chan Status, 64)
	ea.cfg.Emit = func(s Status) { states <- s }
	ctx := t.Context()
	ea.Start(ctx)
	defer ea.Stop()
	wait := func(want string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case s := <-states:
				if s.State == want {
					return
				}
			case <-deadline:
				t.Fatalf("never %s (now %+v)", want, ea.Status())
			}
		}
	}
	wait(StateIdle) // the first cycle at start
	a.server(t, "db", "db.example")
	wait(StateSyncing)
	wait(StateIdle)
	cycle(t, b.engine(nil))
	if _, ok := b.byName(t)["db"]; !ok {
		t.Fatal("the loop did not push the new server")
	}
}

func TestBackoffGrowsToFifteenMinutes(t *testing.T) {
	if backoff(1) != backoffFirst || backoff(2) != 2*backoffFirst {
		t.Fatalf("backoff starts at %v, %v", backoff(1), backoff(2))
	}
	if backoff(50) != backoffLongest {
		t.Fatalf("backoff(50) = %v", backoff(50))
	}
}

func TestHistoryKeepsTwentyPerRecordAndThirtyDays(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	var h []HistoryEntry
	old := HistoryEntry{ID: "x", LostAt: now.Add(-31 * 24 * time.Hour).Format(time.RFC3339)}
	h = keepHistory(h, old, now)
	if len(h) != 0 {
		t.Fatalf("a 31-day-old copy was kept: %+v", h)
	}
	for i := range 25 {
		h = keepHistory(h, HistoryEntry{ID: "x", UpdatedAt: time.Duration(i).String(), LostAt: now.Format(time.RFC3339)}, now)
	}
	h = keepHistory(h, HistoryEntry{ID: "y", LostAt: now.Format(time.RFC3339)}, now)
	count := map[string]int{}
	for _, e := range h {
		count[e.ID]++
	}
	if count["x"] != historyPerRec || count["y"] != 1 {
		t.Fatalf("kept = %v", count)
	}
	if h[len(h)-2].UpdatedAt != time.Duration(24).String() {
		t.Fatal("the newest copies were not the ones kept")
	}
}

func TestStopsWhenTheAccountWasReKeyedOrTheDeviceRevoked(t *testing.T) {
	acc, a, _ := twoLinked(t)
	ea := a.engine(nil)
	cycle(t, ea)

	// Keys of a later epoch than the server's: a push answers stale_epoch.
	ea.cfg.Codec = func() (*records.Codec, error) { return records.NewCodec(a.keys, a.user, 2) }
	a.server(t, "db", "db.example")
	failures := 0
	if stop, _ := ea.run(context.Background(), &failures); !stop || ea.Status().State != StateLocked {
		t.Fatalf("stale epoch: stop %v, status %+v", stop, ea.Status())
	}

	ea.cfg.Codec = a.codec
	acc.srv.RevokeDevice(a.device)
	if stop, _ := ea.run(context.Background(), &failures); !stop || ea.Status().State != StateSignedOut {
		t.Fatalf("revoked: stop %v, status %+v", stop, ea.Status())
	}
}

type offlineRemote struct{}

func (offlineRemote) Pull(context.Context, string) (api.PullPage, error) {
	return api.PullPage{}, &url.Error{Op: "Get", URL: "https://api.example", Err: errors.New("no route")}
}

func (offlineRemote) Push(context.Context, api.Push) ([]api.PushResult, error) {
	return nil, &url.Error{Op: "Post", URL: "https://api.example", Err: errors.New("no route")}
}

func TestOfflineIsQuietAndBacksOff(t *testing.T) {
	_, a, _ := twoLinked(t)
	ea := a.engine(offlineRemote{})
	failures := 0
	for range failingAfter + 2 {
		stop, wait := ea.run(context.Background(), &failures)
		if stop {
			t.Fatal("offline stopped the loop")
		}
		if wait != backoff(failures) {
			t.Fatalf("wait %v after %d failures", wait, failures)
		}
	}
	if s := ea.Status(); s.State != StateOffline {
		t.Fatalf("offline shows %+v, want the quiet offline state", s)
	}
}

func TestAFastClockCannotWinForEver(t *testing.T) {
	_, a, _ := twoLinked(t)
	ea := a.engine(nil)
	cycle(t, ea)
	ea.cfg.Now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	a.setting(t, "theme", "dark")
	cycle(t, ea)

	codec, _ := a.codec()
	defer codec.Close()
	page, err := a.remote.Pull(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range page.Records {
		o, err := codec.Open(r)
		if err != nil || o.Type != records.TypeSetting || o.LocalID != "theme" {
			continue
		}
		at, err := time.Parse(time.RFC3339, o.UpdatedAt)
		if err != nil {
			t.Fatal(err)
		}
		if at.After(time.Now().Add(clockSkew + time.Minute)) {
			t.Fatalf("a clock a day fast sent %s", o.UpdatedAt)
		}
		return
	}
	t.Fatal("the setting did not reach the account")
}

func TestALosingCopyCanBeRestoredAndGoesUp(t *testing.T) {
	_, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	cycle(t, ea)
	cycle(t, eb)
	wa := a.byName(t)["web"]
	wa.Host = "from-a.example"
	a.save(t, wa)
	time.Sleep(1100 * time.Millisecond)
	wb := b.byName(t)["web"]
	wb.Host = "from-b.example"
	b.save(t, wb)
	cycle(t, ea)
	cycle(t, eb) // B keeps its own; A's copy goes to B's history

	list, err := History(b.dir)
	if err != nil || len(list) != 1 || list[0].Name != "web · from-a.example" || list[0].Side != "account" {
		t.Fatalf("history = %+v, %v", list, err)
	}
	if err := Restore(context.Background(), b.dir, b.st, b.set, list[0].ID, list[0].LostAt); err != nil {
		t.Fatal(err)
	}
	if h := b.byName(t)["web"].Host; h != "from-a.example" {
		t.Fatalf("after the restore B's web = %s", h)
	}
	cycle(t, eb)
	cycle(t, ea)
	if h := a.byName(t)["web"].Host; h != "from-a.example" {
		t.Fatalf("the restored copy did not reach A: %s", h)
	}
	if err := Restore(context.Background(), b.dir, b.st, b.set, list[0].ID, "2000-01-01T00:00:00Z"); !errors.Is(err, ErrNoHistory) {
		t.Fatalf("restore of a copy that is not there = %v", err)
	}
}
