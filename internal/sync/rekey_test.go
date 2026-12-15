package sync

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"davish/internal/sync/api"
	"davish/internal/sync/records"
	"davish/internal/vault"
)

// codecOf is the record codec of what kr holds for the account.
func codecOf(t *testing.T, kr *fakeKeyring) *records.Codec {
	t.Helper()
	var h heldKeys
	if err := json.Unmarshal([]byte(kr.get(keyVault)), &h); err != nil {
		t.Fatalf("no keys held: %v", err)
	}
	var k vault.Keys
	copy(k.VK[:], h.VK)
	copy(k.KID[:], h.KID)
	c, err := records.NewCodec(k, h.UserID, h.Epoch)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func pushItems(t *testing.T, k *Keys, codec *records.Codec, items ...records.Item) {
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
	if _, err := c.Push(ctx, tok, api.Push{OpID: "6f1d2c3b-4a5e-4f60-8172-8394a5b6c7d8", Epoch: codec.Epoch(), Records: batch}); err != nil {
		t.Fatal(err)
	}
}

func pullAll(t *testing.T, k *Keys) api.PullPage {
	t.Helper()
	ctx := context.Background()
	c, tok, _, err := k.auth.session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	page, err := c.Pull(ctx, tok, "")
	if err != nil {
		t.Fatal(err)
	}
	return page
}

const rekeyStamp = "2026-12-12T08:00:00Z"

// After a re-key the account is at the next epoch with every record sealed
// again, deleted ones too; another device follows with its passphrase alone
// and reads the same items; the old recovery key opens nothing and the new
// one does; so does the Secret Key, so the old epoch cannot be served to a
// new computer.
func TestRekey(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	a, akr := h.device(t)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	b, bkr := h.device(t)
	if err := b.Unlock(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatal(err)
	}
	setting := records.Item{Type: records.TypeSetting, LocalID: "theme", Data: json.RawMessage(`{"key":"theme","value":"dark"}`),
		UpdatedAt: rekeyStamp, DeviceID: "2c9e7b1a-3d4f-4a5b-9c8d-7e6f5a4b3c2d"}
	gone := records.Item{Type: records.TypeSetting, LocalID: "dockSize", Deleted: true, UpdatedAt: rekeyStamp, DeviceID: setting.DeviceID}
	pushItems(t, a, codecOf(t, akr), setting, gone)

	if _, err := a.Rekey(ctx, "not the passphrase", ""); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("wrong passphrase = %v", err)
	}
	if p := pullAll(t, a); p.Epoch != 1 {
		t.Fatalf("a refused re-key changed the epoch to %d", p.Epoch)
	}

	kit2, err := a.Rekey(ctx, testPassphrase, "")
	if err != nil {
		t.Fatal(err)
	}
	if kit2.SecretKey == kit.SecretKey || kit2.RecoveryKey == kit.RecoveryKey {
		t.Fatalf("kit = %+v, was %+v", kit2, kit)
	}
	page := pullAll(t, a)
	if page.Epoch != 2 || len(page.Records) != 2 {
		t.Fatalf("after the re-key: epoch %d, %d records", page.Epoch, len(page.Records))
	}
	if s := keysStatus(t, a); s != KeysUnlocked {
		t.Fatalf("the device that re-keyed is %s", s)
	}

	// The other device sees new keys and takes them with its passphrase.
	if s := keysStatus(t, b); s != KeysRekeyed {
		t.Fatalf("other device = %s", s)
	}
	// The Secret Key it keeps is the old one: it needs the new kit's.
	if err := b.Unlock(ctx, testPassphrase, ""); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("follow with the old Secret Key = %v", err)
	}
	if err := b.Unlock(ctx, testPassphrase, kit2.SecretKey); err != nil {
		t.Fatalf("follow the re-key: %v", err)
	}
	codec := codecOf(t, bkr)
	if codec.Epoch() != 2 {
		t.Fatalf("other device at epoch %d", codec.Epoch())
	}
	got := map[string]records.Opened{}
	for _, r := range page.Records {
		o, err := codec.Open(r)
		if err != nil {
			t.Fatalf("open %s: %v", r.ID, err)
		}
		got[o.LocalID] = o
	}
	if o := got["theme"]; string(o.Data) != string(setting.Data) || o.UpdatedAt != rekeyStamp || o.Deleted {
		t.Fatalf("theme came out as %+v", o)
	}
	if o := got["dockSize"]; !o.Deleted {
		t.Fatalf("the deletion came out as %+v", o)
	}

	// A new computer: the old recovery key opens nothing, the new one does.
	c, _ := h.device(t)
	if err := c.UnlockWithRecovery(ctx, kit.RecoveryKey); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("old recovery key = %v", err)
	}
	if err := c.UnlockWithRecovery(ctx, kit2.RecoveryKey); err != nil {
		t.Fatalf("new recovery key = %v", err)
	}
}

// A device takes a higher epoch only with a proof made with the key it
// holds: someone who has the passphrase and Secret Key but not the old key
// (a hostile server with a stolen kit) cannot move it to a key they chose.
func TestRekeyWithoutTheOldKeyIsRefused(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	a, _ := h.device(t)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	b, bkr := h.device(t)
	if err := b.Unlock(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatal(err)
	}
	before := bkr.get(keyVault)

	c, tok, user, err := a.auth.session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sk, _ := vault.ParseSecretKey(kit.SecretKey)
	forged, _ := vault.NewKeys()
	fp, _ := vault.Fingerprint(forged.VK)
	other, _ := vault.NewKeys()
	proof, _ := vault.RotationProof(other.VK, user, 1, 2, fp) // not the account's old key
	pe, _ := vault.SealPassphraseEnvelope(forged, []byte(testPassphrase), sk, user, 2, vault.MinEnvelopeParams)
	rk, _ := vault.NewRecoveryKey()
	re, _ := vault.SealRecoveryEnvelope(forged, rk, user, 2)
	pw, rw := toWire(pe), toWire(re)
	pw.Rotation, rw.Rotation = proof, proof
	if _, err := c.Rekey(ctx, tok, api.Rekey{ExpectedVersion: 1, Epoch: 2, Passphrase: pw, Recovery: rw}); err != nil {
		t.Fatal(err)
	}
	if err := b.Unlock(ctx, testPassphrase, ""); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("forged re-key = %v", err)
	}
	if bkr.get(keyVault) != before {
		t.Fatal("the forged key was kept")
	}
}

// A device unlocked with the recovery key keeps no Secret Key: it re-keys
// only with one typed in.
func TestRekeyNeedsASecretKey(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	a, _ := h.device(t)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := h.device(t)
	if err := b.UnlockWithRecovery(ctx, kit.RecoveryKey); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Rekey(ctx, testPassphrase, ""); !errors.Is(err, ErrNoSecretKey) {
		t.Fatalf("no Secret Key = %v", err)
	}
	if _, err := b.Rekey(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatalf("with the Secret Key typed: %v", err)
	}
}
