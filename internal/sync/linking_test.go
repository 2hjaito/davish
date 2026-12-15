package sync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"testing"

	"davish/internal/store"
	"davish/internal/sync/link"
)

// linkingFor wires a Linking on a fresh data folder for the device whose key
// flows are k, with one saved server.
func linkingFor(t *testing.T, k *Keys) (*Linking, *store.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "davish")
	sec := store.NewSecrets(newKeyring())
	st := store.New(dir, sec)
	if _, err := st.Save(context.Background(), store.Server{Name: "web", Host: "web.example", User: "deploy", Port: 22, Auth: "agent"}); err != nil {
		t.Fatal(err)
	}
	return NewLinking(LinkingConfig{
		Auth: k.auth, Keys: k, Dir: dir, Store: st,
		Settings: store.NewSettings(dir, slog.New(slog.DiscardHandler)), Secrets: sec,
	}), st
}

func TestLinkingNeedsKeysOnThisDevice(t *testing.T) {
	h := newHarness(t, true)
	k, _ := h.device(t)
	l, _ := linkingFor(t, k)
	if _, err := l.Preview(context.Background()); !errors.Is(err, ErrKeysNotHeld) {
		t.Fatalf("preview without keys = %v, want ErrKeysNotHeld", err)
	}
}

func TestLinkingLinksThisComputer(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	k, _ := h.device(t)
	if _, err := k.SetUp(ctx, testPassphrase); err != nil {
		t.Fatal(err)
	}
	l, _ := linkingFor(t, k)

	before, err := l.State()
	if err != nil || before.Linked || before.InProgress || before.Backups == nil {
		t.Fatalf("state before = %+v, %v", before, err)
	}
	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Upload) == 0 || p.Fingerprint == "" {
		t.Fatalf("preview = %+v", p)
	}
	res, err := l.Merge(ctx, p.Fingerprint, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Uploaded == 0 {
		t.Fatalf("result = %+v", res)
	}
	after, err := l.State()
	if err != nil || !after.Linked || after.InProgress {
		t.Fatalf("state after = %+v, %v", after, err)
	}
	if _, err := l.Resume(ctx); err == nil {
		t.Fatal("resume after a finished link did something")
	}
}

func TestLinkingNeedsASignedInAccount(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	k, _ := h.device(t)
	if _, err := k.SetUp(ctx, testPassphrase); err != nil {
		t.Fatal(err)
	}
	l, _ := linkingFor(t, k)
	if err := k.auth.SignOut(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Preview(ctx); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("preview signed out = %v, want ErrNotSignedIn", err)
	}
}

func TestLinkErrorCodes(t *testing.T) {
	cases := map[error]string{
		nil:                                    "",
		fmt.Errorf("x: %w", link.ErrChanged):   "changed",
		link.ErrOtherAccount:                   "other_account",
		link.ErrUndecided:                      "undecided",
		link.ErrOtherLink:                      "other_link",
		link.ErrBusy:                           "busy",
		link.ErrNothingToResume:                "nothing_to_resume",
		link.ErrNoBackup:                       "no_backup",
		ErrKeysNotHeld:                         "keys_not_held",
		ErrNotSignedIn:                         ErrCodeSignedOut,
		&url.Error{Op: "Get", Err: io.EOF}:     ErrCodeNetwork,
		errors.New("write servers.json: full"): "failed",
	}
	for err, want := range cases {
		if got := LinkErrorCode(err); got != want {
			t.Errorf("LinkErrorCode(%v) = %q, want %q", err, got, want)
		}
	}
}
