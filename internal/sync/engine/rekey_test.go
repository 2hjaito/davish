package engine

import (
	"context"
	"errors"
	"testing"

	"davish/internal/sync/api"
	"davish/internal/sync/records"
	"davish/internal/vault"
)

// rekeyAccount moves the account to epoch 2 as a re-key does (spec 6.4),
// through c's connection, and returns the new keys.
func rekeyAccount(t *testing.T, acc *account, c *computer) vault.Keys {
	t.Helper()
	ctx := context.Background()
	tr := c.remote.(tokenRemote)
	next, err := vault.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	next.KID = acc.keys.KID
	from, _ := records.NewCodec(acc.keys, c.user, 1)
	to, _ := records.NewCodec(next, c.user, 2)
	defer from.Close()
	defer to.Close()
	var items []api.PushItem
	cursor := ""
	for {
		page, err := tr.c.Pull(ctx, tr.token, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Records {
			it, err := from.Reseal(r, to)
			if err != nil {
				t.Fatal(err)
			}
			items = append(items, it)
		}
		if cursor = page.Cursor; !page.More {
			break
		}
	}
	keys, err := tr.c.Keys(ctx, tr.token)
	if err != nil {
		t.Fatal(err)
	}
	proof := randomBytes(32) // the engine does not check it; Keys does
	pass := api.Envelope{Kind: "passphrase", Epoch: 2, Nonce: randomBytes(api.NonceLen), Wrapped: randomBytes(80),
		KDF: &api.KDF{Alg: "argon2id", Salt: randomBytes(16), T: 3, M: 65536, P: 4}, Rotation: proof}
	rec := api.Envelope{Kind: "recovery", Epoch: 2, Nonce: randomBytes(api.NonceLen), Wrapped: randomBytes(80), Rotation: proof}
	if _, err := tr.c.Rekey(ctx, tr.token, api.Rekey{ExpectedVersion: keys.Version, Epoch: 2, Passphrase: pass, Recovery: rec, Records: items}); err != nil {
		t.Fatal(err)
	}
	return next
}

// A computer still on the old keys stops at the re-key instead of skipping
// what it cannot open, and keeps its cursor; once it has the new keys it
// reads what it missed. A batch it had sealed with the old keys is not sent
// again as it was: the change goes up sealed with the new ones.
func TestARekeyStopsTheOldKeysAndNothingIsMissed(t *testing.T) {
	acc, a, b := twoLinked(t)
	ea := a.engine(nil)
	fb := &failAfterPush{r: b}
	eb := b.engine(fb)
	cycle(t, ea)
	cycle(t, eb)

	// B's batch reaches the account but the answer is lost: still pending.
	b.server(t, "cache", "cache.example")
	fb.fail = true
	if err := eb.Cycle(context.Background()); err == nil {
		t.Fatal("the lost answer was not reported")
	}
	fb.fail = false
	a.server(t, "db", "db.example")
	cycle(t, ea)

	next := rekeyAccount(t, acc, a)
	before, _ := readState(b.dir)
	if err := eb.Cycle(context.Background()); !errors.Is(err, api.ErrStaleEpoch) {
		t.Fatalf("old keys after a re-key: %v", err)
	}
	after, _ := readState(b.dir)
	if after.Cursor != before.Cursor {
		t.Fatalf("the cursor moved past what B could not read: %q → %q", before.Cursor, after.Cursor)
	}
	if _, ok := b.byName(t)["db"]; ok {
		t.Fatal("B applied a record it could not have opened")
	}

	a.keys, a.epoch = next, 2
	b.keys, b.epoch = next, 2
	cycle(t, eb)
	got := b.byName(t)
	if _, ok := got["db"]; !ok {
		t.Fatal("B missed A's server after taking the new keys")
	}
	if _, ok := got["cache"]; !ok {
		t.Fatal("B lost its own server")
	}
	st, _ := readState(b.dir)
	if st.Pending != nil {
		t.Fatalf("the old batch is still pending: %+v", st.Pending)
	}
	cycle(t, ea)
	if _, ok := a.byName(t)["cache"]; !ok {
		t.Fatal("A did not get B's server after the re-key")
	}
	n := 0
	for _, s := range a.byName(t) {
		if s.Host == "cache.example" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("A has %d copies of B's server", n)
	}
}
