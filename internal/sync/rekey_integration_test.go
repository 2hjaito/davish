//go:build integration

package sync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"davish/internal/sync/api"
	"davish/internal/sync/records"
)

// A re-key against the real API (spec 6.4): 300 records in several push
// batches, one computer signed out first; the computer that stays follows
// with its passphrase and reads every record with the new keys, and the
// signed-out one is refused.
func TestRealRekey(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatal("integration tests only run against a local davish-api")
	}
	ctx := context.Background()
	web := newWebAccount(t, base)
	a, akr := signedInKeys(t, base, web)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	b, bkr := signedInKeys(t, base, web)
	if err := b.Unlock(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatal(err)
	}
	lost, _ := signedInKeys(t, base, web)
	if err := lost.Unlock(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatal(err)
	}

	codec := codecOf(t, akr)
	const n = 300
	for start := 0; start < n; start += 100 {
		var items []records.Item
		for i := start; i < start+100; i++ {
			id := fmt.Sprintf("snip%03d", i)
			items = append(items, records.Item{Type: records.TypeSnippet, LocalID: id,
				Data:      json.RawMessage(fmt.Sprintf(`{"id":%q,"name":"Snippet %d","command":"uptime"}`, id, i)),
				UpdatedAt: "2026-12-12T08:00:00Z", DeviceID: "2c9e7b1a-3d4f-4a5b-9c8d-7e6f5a4b3c2d"})
		}
		pushBatch(t, a, codec, items)
	}

	_, _, lostID, err := lost.auth.identity()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.auth.Revoke(ctx, lostID); err != nil {
		t.Fatal(err)
	}

	kit2, err := a.Rekey(ctx, testPassphrase, "")
	if err != nil {
		t.Fatal(err)
	}
	if kit2.RecoveryKey == kit.RecoveryKey || kit2.SecretKey == kit.SecretKey {
		t.Fatal("the kit after the re-key does not have a new recovery key and Secret Key")
	}
	if _, err := lost.auth.Devices(ctx); err == nil {
		t.Fatal("the signed-out computer still reads the account")
	}
	if s, err := b.Status(ctx); err != nil || s != KeysRekeyed {
		t.Fatalf("the computer that stayed = %s, %v", s, err)
	}
	if err := b.Unlock(ctx, testPassphrase, kit2.SecretKey); err != nil {
		t.Fatalf("follow the re-key: %v", err)
	}

	newCodec := codecOf(t, bkr)
	seen := 0
	cursor := ""
	c, tok, _, err := b.auth.session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for {
		page, err := c.Pull(ctx, tok, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Records {
			if _, err := newCodec.Open(r); err != nil {
				t.Fatalf("record %s after the re-key: %v", r.ID, err)
			}
			seen++
		}
		if cursor = page.Cursor; !page.More {
			break
		}
	}
	if seen != n {
		t.Fatalf("read %d records after the re-key, want %d", seen, n)
	}
}

func pushBatch(t *testing.T, k *Keys, codec *records.Codec, items []records.Item) {
	t.Helper()
	ctx := context.Background()
	c, tok, _, err := k.auth.session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var batch []api.PushItem
	for _, it := range items {
		p, err := codec.Seal(it, 0)
		if err != nil {
			t.Fatal(err)
		}
		batch = append(batch, p)
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	op := h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
	if _, err := c.Push(ctx, tok, api.Push{OpID: op, Epoch: codec.Epoch(), Records: batch}); err != nil {
		t.Fatal(err)
	}
}
