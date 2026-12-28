package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"davish/internal/sync/records"
)

func (c *computer) uses(t *testing.T, server, distro string, at time.Time) {
	t.Helper()
	if err := NoteUse(c.dir, c.user, c.device, server, distro, at); err != nil {
		t.Fatal(err)
	}
}

func (c *computer) sees(t *testing.T, device string) []records.ServerUse {
	t.Helper()
	all, err := Activity(c.dir, c.user)
	if err != nil {
		t.Fatal(err)
	}
	return all[device]
}

func TestEachDeviceShowsItsOwnServers(t *testing.T) {
	_, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	web := a.byName(t)["web"].ID
	db := a.server(t, "db", "db.example").ID
	now := time.Now()
	a.uses(t, web, "ubuntu", now.Add(-time.Hour))
	a.uses(t, db, "debian", now)
	b.uses(t, web, "ubuntu", now)
	for range 2 {
		cycle(t, ea)
		cycle(t, eb)
	}
	for _, c := range []*computer{a, b} {
		if got := c.sees(t, a.device); len(got) != 2 || got[0].ID != db || got[0].Distro != "debian" || got[1].ID != web {
			t.Errorf("A's servers: %+v", got)
		}
		if got := c.sees(t, b.device); len(got) != 1 || got[0].ID != web {
			t.Errorf("B's servers: %+v", got)
		}
	}

	// Nothing changed: nothing is sent, held, deleted or put in the history.
	before, _ := readState(a.dir)
	cycle(t, ea)
	cycle(t, eb)
	after, _ := readState(a.dir)
	if before.LastSent.OpID != after.LastSent.OpID {
		t.Error("an unchanged list was sent again")
	}
	if !after.Held.Empty() || len(after.Tombstones) != 0 {
		t.Errorf("held %+v, tombstones %v", after.Held, after.Tombstones)
	}
	if h, _ := readHistory(a.dir); len(h) != 0 {
		t.Errorf("history: %+v", h)
	}
	if n := len(b.byName(t)); n != 2 {
		t.Errorf("B has %d servers", n)
	}
}

func TestAFlappingConnectionCountsOnce(t *testing.T) {
	_, a, _ := twoLinked(t)
	web := a.byName(t)["web"].ID
	t0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	a.uses(t, web, "ubuntu", t0)
	a.uses(t, web, "", t0.Add(time.Minute)) // the system was not learned: kept
	if got := a.sees(t, a.device); len(got) != 1 || got[0].At != "2026-12-28T10:00:00Z" || got[0].Distro != "ubuntu" {
		t.Fatalf("%+v", got)
	}
	a.uses(t, web, "ubuntu", t0.Add(useEvery))
	if got := a.sees(t, a.device); len(got) != 1 || got[0].At != "2026-12-28T10:10:00Z" {
		t.Fatalf("%+v", got)
	}
}

func TestNothingIsNotedWithoutALink(t *testing.T) {
	c := newAccount(t).join(t, "A")
	c.uses(t, "0123456789abcdef", "ubuntu", time.Now())
	if _, err := os.Stat(filepath.Join(c.dir, activityFile)); !os.IsNotExist(err) {
		t.Fatalf("an unlinked computer wrote the file: %v", err)
	}
}

// A computer that linked after, updated from a Davish that skipped the
// lists, or whose file is damaged reads them from the start once.
func TestListsMissedBeforeAreRead(t *testing.T) {
	acc, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	a.uses(t, a.byName(t)["web"].ID, "ubuntu", time.Now())
	cycle(t, ea)
	cycle(t, eb)

	late := acc.join(t, "C")
	late.link(t)
	cycle(t, late.engine(nil))
	if len(late.sees(t, a.device)) != 1 {
		t.Error("a computer linked later does not see A's servers")
	}

	st, _ := readState(b.dir)
	st.ActivityRead = false
	if err := writeState(b.dir, st); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(b.dir, activityFile))
	cycle(t, eb)
	if len(b.sees(t, a.device)) != 1 {
		t.Error("an updated computer does not see A's servers")
	}

	if err := os.WriteFile(filepath.Join(b.dir, activityFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(t, eb)
	if len(b.sees(t, a.device)) != 1 {
		t.Error("a damaged file was not read again")
	}
}

func TestTheOutboxShowsTheListAndTheAccountCannotReadIt(t *testing.T) {
	_, a, _ := twoLinked(t)
	ea := a.engine(nil)
	cycle(t, ea)
	web := a.byName(t)["web"].ID
	a.uses(t, web, "ubuntu", time.Now())
	box, err := ea.Outbox(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(box.Pending) != 1 || box.Pending[0].Plain.Type != records.TypeActivity || !strings.Contains(box.Pending[0].Plain.Data, web) {
		t.Fatalf("%+v", box.Pending)
	}
	for _, plain := range []string{web, "ubuntu", records.TypeActivity} {
		if strings.Contains(box.Batch, plain) {
			t.Errorf("the batch shows %q", plain)
		}
	}
}
