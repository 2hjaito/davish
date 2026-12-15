package sync

import (
	"context"
	"testing"
)

// The first look only remembers; a computer that signs in later is news
// once; one signed out before anyone looked is not news.
func TestNewDevices(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	dir := t.TempDir()
	a, _ := h.device(t)
	h.device(t) // there before this computer first looked

	if news, err := a.auth.NewDevices(ctx, dir); err != nil || len(news) != 0 {
		t.Fatalf("first look = %+v, %v", news, err)
	}
	c, _ := h.device(t)
	news, err := a.auth.NewDevices(ctx, dir)
	if err != nil || len(news) != 1 || news[0].Current || news[0].Revoked {
		t.Fatalf("after a sign-in = %+v, %v", news, err)
	}
	if again, err := a.auth.NewDevices(ctx, dir); err != nil || len(again) != 0 {
		t.Fatalf("the same device twice = %+v, %v", again, err)
	}

	d, _ := h.device(t)
	_, _, dID, err := d.auth.identity()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.auth.Revoke(ctx, dID); err != nil {
		t.Fatal(err)
	}
	if news, err := a.auth.NewDevices(ctx, dir); err != nil || len(news) != 0 {
		t.Fatalf("a device signed out already = %+v, %v", news, err)
	}
	_ = c
}
