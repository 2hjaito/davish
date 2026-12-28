package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSystemsAreShownOnlyWhenTurnedOn(t *testing.T) {
	acc, a, b := twoLinked(t)
	ea, eb := a.engine(nil), b.engine(nil)
	ctx := context.Background()
	now := time.Now()
	web, db := a.byName(t)["web"].ID, a.server(t, "db", "db.example").ID
	a.uses(t, web, "ubuntu", now.Add(-time.Hour))
	b.uses(t, web, "ubuntu", now)
	shown := func(c *computer) []string { return acc.srv.Systems(c.device) }
	show := func(c *computer, on bool) {
		t.Helper()
		if err := ShowSystems(ctx, c.dir, c.st, c.remote.(SystemsSender), c.user, c.device, on); err != nil {
			t.Fatal(err)
		}
	}

	cycle(t, ea)
	cycle(t, eb)
	if len(shown(a)) != 0 || len(shown(b)) != 0 || ShowsSystems(a.dir, a.user, a.device) {
		t.Fatalf("off, davish.app got %v and %v", shown(a), shown(b))
	}

	show(a, true)
	if got := shown(a); !slices.Equal(got, []string{"ubuntu"}) {
		t.Fatalf("turned on: %v", got)
	}
	// A new kind goes with the next cycle, in an order that says nothing; a
	// server that is gone is not told about.
	a.uses(t, db, "debian", now)
	a.uses(t, "0123456789abcdef", "windows", now)
	cycle(t, ea)
	if got := shown(a); !slices.Equal(got, []string{"debian", "ubuntu"}) {
		t.Fatalf("after a cycle: %v", got)
	}
	if len(shown(b)) != 0 {
		t.Fatalf("the other device followed: %v", shown(b))
	}

	show(a, false)
	cycle(t, ea)
	if got := shown(a); len(got) != 0 {
		t.Fatalf("turned off: %v", got)
	}
	// Another sign-in starts turned off.
	show(a, true)
	if ShowsSystems(a.dir, a.user, b.device) || ShowsSystems(a.dir, b.device, a.device) {
		t.Fatal("the choice followed to another sign-in")
	}
}

type failingSender struct{ err error }

func (f failingSender) SetSystems(context.Context, []string) error { return f.err }

func TestTurningOffOfflineIsSentLater(t *testing.T) {
	acc, a, _ := twoLinked(t)
	ea := a.engine(nil)
	ctx := context.Background()
	a.uses(t, a.byName(t)["web"].ID, "ubuntu", time.Now())
	if err := ShowSystems(ctx, a.dir, a.st, a.remote.(SystemsSender), a.user, a.device, true); err != nil {
		t.Fatal(err)
	}
	offline := errors.New("offline")
	if err := ShowSystems(ctx, a.dir, a.st, failingSender{offline}, a.user, a.device, false); !errors.Is(err, offline) {
		t.Fatalf("offline: %v", err)
	}
	if ShowsSystems(a.dir, a.user, a.device) {
		t.Fatal("the choice was lost")
	}
	cycle(t, ea)
	if got := acc.srv.Systems(a.device); len(got) != 0 {
		t.Fatalf("still shown: %v", got)
	}

	// A damaged file reads as off, and takes back what may be there.
	if err := ShowSystems(ctx, a.dir, a.st, a.remote.(SystemsSender), a.user, a.device, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.dir, systemsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cycle(t, ea)
	if got := acc.srv.Systems(a.device); len(got) != 0 {
		t.Fatalf("after a damaged file: %v", got)
	}
}
