package sync

import (
	"context"
	"errors"
	"testing"
)

const newPassphrase = "another long and private phrase"

// A new passphrase opens the same keys on another computer with the same
// Secret Key; the old one no longer does; the recovery key still does. It
// works after a re-key too, keeping the epoch's proof.
func TestChangePassphrase(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	a, akr := h.device(t)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ChangePassphrase(ctx, "not it at all, sorry", newPassphrase, ""); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("wrong current passphrase = %v", err)
	}
	if err := a.ChangePassphrase(ctx, testPassphrase, "short", ""); !errors.Is(err, ErrPassphraseShort) {
		t.Fatalf("short new passphrase = %v", err)
	}
	if err := a.ChangePassphrase(ctx, testPassphrase, newPassphrase, ""); err != nil {
		t.Fatal(err)
	}

	b, bkr := h.device(t)
	if err := b.Unlock(ctx, testPassphrase, kit.SecretKey); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("old passphrase = %v", err)
	}
	if err := b.Unlock(ctx, newPassphrase, kit.SecretKey); err != nil {
		t.Fatalf("new passphrase = %v", err)
	}
	if string(heldVK(t, akr)) != string(heldVK(t, bkr)) {
		t.Fatal("the keys changed with the passphrase")
	}
	c, _ := h.device(t)
	if err := c.UnlockWithRecovery(ctx, kit.RecoveryKey); err != nil {
		t.Fatalf("recovery key after the change = %v", err)
	}

	// After a re-key the envelope carries a proof the server keeps.
	kit2, err := a.Rekey(ctx, newPassphrase, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ChangePassphrase(ctx, newPassphrase, testPassphrase, ""); err != nil {
		t.Fatalf("change after a re-key = %v", err)
	}
	if err := b.Unlock(ctx, testPassphrase, kit2.SecretKey); err != nil {
		t.Fatalf("follow the re-key with the changed passphrase = %v", err)
	}
}

// With the recovery key, a forgotten passphrase is replaced and a new Secret
// Key made; the old Secret Key no longer opens anything, the new one does.
func TestResetPassphrase(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	a, akr := h.device(t)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	b, bkr := h.device(t) // a computer that lost everything but the recovery key
	if _, err := b.ResetPassphrase(ctx, "DR1-not-a-key", newPassphrase); err == nil {
		t.Fatal("a mistyped recovery key was taken")
	}
	kit2, err := b.ResetPassphrase(ctx, kit.RecoveryKey, newPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if kit2.SecretKey == kit.SecretKey || kit2.RecoveryKey != kit.RecoveryKey {
		t.Fatalf("kit = %+v, was %+v", kit2, kit)
	}
	if string(heldVK(t, akr)) != string(heldVK(t, bkr)) {
		t.Fatal("the reset changed the keys")
	}
	c, _ := h.device(t)
	if err := c.Unlock(ctx, newPassphrase, kit.SecretKey); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("old Secret Key = %v", err)
	}
	if err := c.Unlock(ctx, newPassphrase, kit2.SecretKey); err != nil {
		t.Fatalf("new Secret Key = %v", err)
	}
}
