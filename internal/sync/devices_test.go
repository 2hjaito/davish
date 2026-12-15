package sync

import (
	"context"
	"errors"
	"testing"
)

// The list shows this computer first; revoking another signs it out at
// once, and it moves to the end, marked; this computer cannot revoke itself.
func TestDevicesAndRevoke(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	a, _ := h.device(t)
	b, _ := h.device(t)

	list, err := a.auth.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || !list[0].Current || list[1].Current || list[1].Revoked {
		t.Fatalf("list = %+v", list)
	}
	self, other := list[0].ID, list[1].ID

	if err := a.auth.Revoke(ctx, self); !errors.Is(err, ErrRevokeSelf) {
		t.Fatalf("revoke self = %v", err)
	}
	if err := a.auth.Revoke(ctx, other); err != nil {
		t.Fatal(err)
	}
	if _, err := b.auth.Devices(ctx); err == nil {
		t.Fatal("the revoked computer still reads the account")
	}
	list, err = a.auth.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	last := list[len(list)-1]
	if last.ID != other || !last.Revoked || list[0].ID != self {
		t.Fatalf("after revoking: %+v", list)
	}
}
