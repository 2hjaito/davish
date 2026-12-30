package sync

import (
	"context"
	"slices"
	"testing"
	"time"

	"davish/internal/store"
	"davish/internal/sync/engine"
)

func TestSyncerDoesNothingWithoutTheBeta(t *testing.T) {
	h := newHarness(t, false)
	l, st := linkingFor(t, NewKeys(h.auth))
	s := NewSyncer(SyncerConfig{Auth: h.auth, Keys: NewKeys(h.auth), Dir: l.dir, Store: st, Settings: l.settings})
	s.Start(t.Context())
	defer s.Stop()
	if s.Status().State != engine.StateStopped {
		t.Fatalf("status = %+v", s.Status())
	}
	if h.kr.count() != 0 || h.srv.Hits() != 0 {
		t.Fatalf("sync off read the keychain %d times and the API %d times", h.kr.count(), h.srv.Hits())
	}
}

func TestSyncerRunsOnlyOnceLinked(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	k, _ := h.device(t)
	if _, err := k.SetUp(ctx, testPassphrase); err != nil {
		t.Fatal(err)
	}
	l, st := linkingFor(t, k)
	s := NewSyncer(SyncerConfig{Auth: k.auth, Keys: k, Dir: l.dir, Store: st, Settings: l.settings})
	s.Start(t.Context())
	defer s.Stop()
	if s.Status().State != engine.StateStopped {
		t.Fatalf("an unlinked computer runs the engine: %+v", s.Status())
	}

	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Merge(ctx, p.Fingerprint, nil, false); err != nil {
		t.Fatal(err)
	}
	s.Restart()
	deadline := time.Now().Add(5 * time.Second)
	for s.Status().State != engine.StateIdle {
		if time.Now().After(deadline) {
			t.Fatalf("the engine never finished a cycle: %+v", s.Status())
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.Stop()
	if s.Status().State != engine.StateStopped {
		t.Fatalf("after Stop: %+v", s.Status())
	}
}

func TestDevicesListTheServersEachConnectedTo(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	k, _ := h.device(t)
	if _, err := k.SetUp(ctx, testPassphrase); err != nil {
		t.Fatal(err)
	}
	l, st := linkingFor(t, k)
	s := NewSyncer(SyncerConfig{Auth: k.auth, Keys: k, Dir: l.dir, Store: st, Settings: l.settings})
	srv, err := st.Save(ctx, store.Server{Name: "web", Host: "web.example", Port: 22, User: "deploy", Auth: store.AuthPassword})
	if err != nil {
		t.Fatal(err)
	}
	s.Used(srv.ID, "ubuntu") // not linked yet: not kept
	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Merge(ctx, p.Fingerprint, nil, false); err != nil {
		t.Fatal(err)
	}
	mine := func() []DeviceServer {
		t.Helper()
		list, err := s.Devices(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) == 0 || !list[0].Current {
			t.Fatalf("devices: %+v", list)
		}
		return list[0].Servers
	}
	if got := mine(); len(got) != 0 {
		t.Fatalf("before the link: %+v", got)
	}
	s.Used(srv.ID, "ubuntu")
	s.Used("0123456789abcdef", "debian") // a server this computer does not have
	if got := mine(); len(got) != 1 || got[0].Name != "web" || got[0].Distro != "ubuntu" {
		t.Fatalf("after: %+v", got)
	}
}

// The kinds of system on davish.app need the switch, not sync.
func TestSystemsAreSentWithoutSync(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	k, _ := h.device(t)
	l, st := linkingFor(t, k)
	s := NewSyncer(SyncerConfig{Auth: k.auth, Keys: k, Dir: l.dir, Store: st, Settings: l.settings})
	s.Start(t.Context())
	defer s.Stop()
	_, _, device, err := k.auth.identity()
	if err != nil {
		t.Fatal(err)
	}
	srv, err := st.Save(ctx, store.Server{Name: "web", Host: "web.example", Port: 22, User: "deploy", Auth: store.AuthPassword})
	if err != nil {
		t.Fatal(err)
	}
	wait := func(what string, want ...string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !slices.Equal(h.srv.Systems(device), want) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: davish.app has %v, want %v", what, h.srv.Systems(device), want)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	s.Used(srv.ID, "ubuntu") // the switch is off: not kept, so not sent later
	if err := s.ShowSystems(ctx, true); err != nil {
		t.Fatal(err)
	}
	if got := h.srv.Systems(device); len(got) != 0 {
		t.Fatalf("a connection from before the switch was sent: %v", got)
	}
	s.Used(srv.ID, "ubuntu")
	wait("connected", "ubuntu")

	// Turned off with no network: taken back when the window gets focus.
	offline, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.ShowSystems(offline, false); err == nil {
		t.Fatal("offline, turning it off reported success")
	}
	s.Wake()
	wait("turned off")
}
