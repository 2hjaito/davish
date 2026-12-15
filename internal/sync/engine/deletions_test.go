package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"davish/internal/store"
)

// sixLinked is an account with computers A and B, both linked, sharing six
// servers. "look-alike" has the same host, user and port as "gone": a
// deletion of one must never touch the other.
func sixLinked(t *testing.T) (*computer, *computer, *Engine, *Engine) {
	t.Helper()
	acc := newAccount(t)
	a := acc.join(t, "A")
	for _, n := range []string{"gone", "web", "db", "mail", "cache"} {
		a.server(t, n, n+".example")
	}
	a.save(t, store.Server{Name: "look-alike", Host: "gone.example", Port: 22, User: "deploy", Auth: store.AuthPassword})
	a.link(t)
	b := acc.join(t, "B")
	b.link(t)
	ea, eb := a.engine(nil), b.engine(nil)
	ea.cfg.Secrets, eb.cfg.Secrets = a.sec, b.sec
	cycle(t, ea)
	cycle(t, eb)
	if len(b.byName(t)) != 6 {
		t.Fatalf("B has %d servers", len(b.byName(t)))
	}
	return a, b, ea, eb
}

func TestADeletionRemovesOnlyThatServerAndKeepsItsPassword(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	gone := b.byName(t)["gone"]
	if err := b.sec.Set(gone.ID, store.SecretPassword, "pw-gone"); err != nil {
		t.Fatal(err)
	}
	var told []Deletion
	eb.cfg.OnDeleted = func(d []Deletion) { told = append(told, d...) }

	if err := a.st.Delete(context.Background(), a.byName(t)["gone"].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea) // one of six: under the limit, it goes up
	cycle(t, eb)

	got := b.byName(t)
	if _, ok := got["gone"]; ok {
		t.Fatal("B kept the server the account deleted")
	}
	for _, n := range []string{"web", "db", "mail", "cache", "look-alike"} {
		if _, ok := got[n]; !ok {
			t.Errorf("B lost %q, which nobody deleted", n)
		}
	}
	if v, _ := b.sec.Get(gone.ID, store.SecretPassword); v != "pw-gone" {
		t.Fatal("the deleted server's password went with it")
	}
	if len(told) != 1 || told[0].Name != "gone · gone.example" {
		t.Fatalf("told = %+v", told)
	}

	// Undo puts it back with its password, and the account gets it again.
	if err := Undo(context.Background(), b.dir, b.st, b.set, []string{told[0].ID}); err != nil {
		t.Fatal(err)
	}
	if back, ok := b.byName(t)["gone"]; !ok || back.ID != gone.ID {
		t.Fatalf("after Undo B has %+v", b.byName(t)["gone"])
	}
	if v, _ := b.sec.Get(gone.ID, store.SecretPassword); v != "pw-gone" {
		t.Fatal("Undo brought the server back without its password")
	}
	cycle(t, eb)
	cycle(t, ea)
	if _, ok := a.byName(t)["gone"]; !ok {
		t.Fatal("the server put back did not reach A")
	}
}

func TestTooManyDeletionsWaitForThePerson(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	for _, n := range []string{"web", "db"} {
		if err := a.st.Delete(context.Background(), a.byName(t)[n].ID); err != nil {
			t.Fatal(err)
		}
	}
	cycle(t, ea)
	h, _ := HeldNow(a.dir)
	if len(h.Outgoing) != 2 {
		t.Fatalf("A's two deletions of six did not wait: %+v", h)
	}
	cycle(t, eb)
	if len(b.byName(t)) != 6 {
		t.Fatal("a held deletion reached B")
	}

	// A confirms: they go up; B, losing two of six, holds them in turn.
	if err := ea.Decide(context.Background(), true, heldFP(t, a)); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	cycle(t, eb)
	hb, _ := HeldNow(b.dir)
	if len(hb.Incoming) != 2 || len(b.byName(t)) != 6 {
		t.Fatalf("B: held %+v, %d servers", hb, len(b.byName(t)))
	}

	// B keeps them: they go back to the account and A gets them again.
	if err := eb.Decide(context.Background(), false, heldFP(t, b)); err != nil {
		t.Fatal(err)
	}
	cycle(t, eb)
	cycle(t, ea)
	for _, n := range []string{"web", "db"} {
		if _, ok := a.byName(t)[n]; !ok {
			t.Errorf("A did not get %q back after B kept it", n)
		}
	}
	if h, _ := HeldNow(b.dir); !h.Empty() {
		t.Fatalf("still held on B: %+v", h)
	}
	if err := eb.Decide(context.Background(), true, heldFP(t, b)); !errors.Is(err, ErrNothingHeld) {
		t.Fatalf("decide with nothing held = %v", err)
	}
}

func TestALostServersFileDoesNotEmptyTheOtherComputers(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	var ids []string
	for _, s := range a.byName(t) {
		ids = append(ids, s.ID)
	}
	if err := a.st.RemoveKeepSecrets(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	if h, _ := HeldNow(a.dir); len(h.Outgoing) != 6 {
		t.Fatalf("A's empty list did not wait: %+v", h)
	}
	cycle(t, eb)
	if len(b.byName(t)) != 6 {
		t.Fatal("A's lost file emptied B")
	}
	// Putting them back reads them again from the account.
	if err := ea.Decide(context.Background(), false, heldFP(t, a)); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	if len(a.byName(t)) != 6 {
		t.Fatalf("A got %d servers back", len(a.byName(t)))
	}
}

func TestAnEditAfterTheDeletionBringsItBack(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	if err := a.st.Delete(context.Background(), a.byName(t)["mail"].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	time.Sleep(1100 * time.Millisecond)
	m := b.byName(t)["mail"]
	m.Host = "mail2.example"
	b.save(t, m) // later than the deletion
	cycle(t, eb)
	if _, ok := b.byName(t)["mail"]; !ok {
		t.Fatal("B deleted a server it edited after the deletion")
	}
	cycle(t, ea)
	if got := a.byName(t)["mail"]; got.Host != "mail2.example" {
		t.Fatalf("A's mail = %+v, want B's later edit back", got)
	}
}

func TestADeletedServersPasswordsGoAfterThirtyDays(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	gone := b.byName(t)["gone"]
	if err := b.sec.Set(gone.ID, store.SecretPassword, "pw"); err != nil {
		t.Fatal(err)
	}
	if err := a.st.Delete(context.Background(), a.byName(t)["gone"].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	cycle(t, eb)
	if v, _ := b.sec.Get(gone.ID, store.SecretPassword); v != "pw" {
		t.Fatal("removed too early")
	}
	eb.cfg.Now = func() time.Time { return time.Now().Add((parkDays + 1) * 24 * time.Hour) }
	cycle(t, eb)
	if v, _ := b.sec.Get(gone.ID, store.SecretPassword); v != "" {
		t.Fatal("the password of a server deleted 31 days ago is still there")
	}
}

func TestTheDeletionLimit(t *testing.T) {
	servers := func(n int) []Deletion {
		d := make([]Deletion, n)
		for i := range d {
			d[i].Type = "server"
		}
		return d
	}
	for _, c := range []struct {
		dels, total int
		held        bool
	}{
		{1, 6, false},   // a sixth
		{2, 6, true},    // over a fifth
		{1, 2, true},    // half
		{3, 100, false}, // three of many
		{4, 100, true},  // more than three
	} {
		if got := tooMany(servers(c.dels), map[string]int{"server": c.total}); got != c.held {
			t.Errorf("%d of %d servers held = %v, want %v", c.dels, c.total, got, c.held)
		}
	}
	if tooMany([]Deletion{{Type: "setting"}, {Type: "setting"}}, map[string]int{"setting": 2}) {
		t.Error("settings are held; only servers and saved commands are")
	}
}

// heldFP is the fingerprint of what c's person sees held now.
func heldFP(t *testing.T, c *computer) string {
	t.Helper()
	h, err := HeldNow(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	return h.Fingerprint
}

// "Delete these" acts only on the list the person saw: if a cycle held more
// meanwhile, nothing is done and the new list is shown (INCIDENT-296).
func TestDecideRefusesAListThatChanged(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	for _, n := range []string{"web", "db"} {
		if err := a.st.Delete(context.Background(), a.byName(t)[n].ID); err != nil {
			t.Fatal(err)
		}
	}
	cycle(t, ea)
	seen := heldFP(t, a)
	var third string
	for n := range a.byName(t) {
		third = n
		break
	}
	if err := a.st.Delete(context.Background(), a.byName(t)[third].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	if err := ea.Decide(context.Background(), true, seen); !errors.Is(err, ErrHeldChanged) {
		t.Fatalf("decide on an old list = %v", err)
	}
	cycle(t, ea)
	cycle(t, eb)
	if len(b.byName(t)) != 6 {
		t.Fatalf("a deletion went out without a decision: B has %d", len(b.byName(t)))
	}
	if h, _ := HeldNow(a.dir); len(h.Outgoing) != 3 {
		t.Fatalf("the held list after the refusal: %+v", h)
	}
}

// Deletions fed in one at a time count together: the second, within a day,
// passes the limit with the first and waits for the person on B.
func TestDeletionsFedSlowlyStillWait(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	cycle(t, ea)
	cycle(t, eb)
	names := []string{}
	for n := range a.byName(t) {
		names = append(names, n)
	}
	if err := a.st.Delete(context.Background(), a.byName(t)[names[0]].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	cycle(t, eb)
	if len(b.byName(t)) != 5 {
		t.Fatalf("one deletion of six did not apply on B: %d left", len(b.byName(t)))
	}
	if err := a.st.Delete(context.Background(), a.byName(t)[names[1]].ID); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	cycle(t, eb)
	if len(b.byName(t)) != 5 {
		t.Fatalf("the second deletion applied without asking: %d left", len(b.byName(t)))
	}
	if h, _ := HeldNow(b.dir); len(h.Incoming) != 1 {
		t.Fatalf("B holds %+v", h)
	}
}

// A synced change of a server's address takes away the password saved for
// it here, so it is not sent to the new address without asking; a change
// that keeps the address keeps the password.
func TestAMovedServerAsksForItsPasswordAgain(t *testing.T) {
	a, b, ea, eb := sixLinked(t)
	cycle(t, ea)
	cycle(t, eb)
	web := b.byName(t)["web"]
	if err := b.sec.Set(web.ID, store.SecretPassword, "s3cret"); err != nil {
		t.Fatal(err)
	}

	aw := a.byName(t)["web"]
	aw.Name = "web-renamed"
	a.save(t, aw)
	cycle(t, ea)
	cycle(t, eb)
	if has, _ := b.sec.Has(web.ID, store.SecretPassword); !has {
		t.Fatal("a rename took the password away")
	}

	aw = a.byName(t)["web-renamed"]
	aw.Host = "elsewhere.example"
	a.save(t, aw)
	cycle(t, ea)
	cycle(t, eb)
	if got := b.byName(t)["web-renamed"]; got.Host != "elsewhere.example" {
		t.Fatalf("the move did not arrive: %+v", got)
	}
	if has, _ := b.sec.Has(web.ID, store.SecretPassword); has {
		t.Fatal("the password saved for the old address stayed for the new one")
	}
}

// An unreadable history file is set aside, not written over: what it holds
// may be what an Undo needs.
func TestUnreadableHistoryIsSetAside(t *testing.T) {
	_, b, _, eb := sixLinked(t)
	if err := os.WriteFile(filepath.Join(b.dir, historyFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := eb.keep([]HistoryEntry{{ID: "x", Type: "setting", LocalID: "theme", LostAt: "2026-12-13T00:00:00Z"}}); err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(b.dir, historyFile+".broken-*"))
	if len(matches) != 1 {
		t.Fatalf("set aside: %v", matches)
	}
	if data, _ := os.ReadFile(matches[0]); string(data) != "{not json" {
		t.Fatalf("the set-aside file holds %q", data)
	}
}
