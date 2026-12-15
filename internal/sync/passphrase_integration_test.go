//go:build integration

package sync

import (
	"context"
	"errors"
	"os"
	"testing"

	"davish/internal/sync/api"
)

// Changing the passphrase and resetting it with the recovery key against the
// real API, before and after a re-key (the server keeps the epoch's proof).
func TestRealPassphrase(t *testing.T) {
	base := os.Getenv("DAVISH_SYNC_URL")
	if base == "" {
		t.Skip("DAVISH_SYNC_URL is not set")
	}
	if u, err := api.CheckBaseURL(base); err != nil || u.Scheme != "http" {
		t.Fatal("integration tests only run against a local davish-api")
	}
	ctx := context.Background()
	web := newWebAccount(t, base)
	a, _ := signedInKeys(t, base, web)
	kit, err := a.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ChangePassphrase(ctx, testPassphrase, newPassphrase, ""); err != nil {
		t.Fatalf("change: %v", err)
	}
	b, _ := signedInKeys(t, base, web)
	if err := b.Unlock(ctx, testPassphrase, kit.SecretKey); !errors.Is(err, ErrWrongUnlock) {
		t.Fatalf("old passphrase = %v", err)
	}
	if err := b.Unlock(ctx, newPassphrase, kit.SecretKey); err != nil {
		t.Fatalf("new passphrase = %v", err)
	}

	kit2, err := a.Rekey(ctx, newPassphrase, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ChangePassphrase(ctx, newPassphrase, testPassphrase, ""); err != nil {
		t.Fatalf("change after a re-key: %v", err)
	}
	c, _ := signedInKeys(t, base, web)
	kit3, err := c.ResetPassphrase(ctx, kit2.RecoveryKey, newPassphrase)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if kit3.SecretKey == kit.SecretKey {
		t.Fatal("the reset kept the Secret Key")
	}
	d, _ := signedInKeys(t, base, web)
	if err := d.Unlock(ctx, newPassphrase, kit3.SecretKey); err != nil {
		t.Fatalf("unlock after the reset: %v", err)
	}
}
