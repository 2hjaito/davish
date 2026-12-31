package keyx

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/pem"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/sync/api"
)

// memRelay behaves as davish-api's /v1/keyx does.
type memRelay struct {
	mu    sync.Mutex
	slots map[string]*memSlot
}

type memSlot struct {
	verifier []byte
	claim    []byte
	second   bool
	sealed   []byte
}

func newMemRelay() *memRelay { return &memRelay{slots: map[string]*memSlot{}} }

func (m *memRelay) get(slot, secret []byte) (*memSlot, error) {
	s := m.slots[string(slot)]
	sum := sha256.Sum256(secret)
	if s == nil || !bytes.Equal(sum[:], s.verifier) {
		return nil, &api.Error{Status: 404, Code: "not_found"}
	}
	return s, nil
}

func (m *memRelay) KeyxCreate(_ context.Context, slot, verifier []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.slots[string(slot)] = &memSlot{verifier: verifier}
	return nil
}

func (m *memRelay) KeyxClaim(_ context.Context, slot, secret, claim []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.get(slot, secret)
	if err != nil {
		return err
	}
	if s.claim != nil {
		s.second = true
		return &api.Error{Status: 409, Code: "conflict"}
	}
	s.claim = claim
	return nil
}

func (m *memRelay) KeyxRead(_ context.Context, slot, secret []byte) (api.KeyxSlot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.get(slot, secret)
	if err != nil {
		return api.KeyxSlot{}, err
	}
	return api.KeyxSlot{Claim: s.claim, Second: s.second, Sealed: s.sealed}, nil
}

func (m *memRelay) KeyxPut(_ context.Context, slot, secret, sealed []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.get(slot, secret)
	if err != nil {
		return err
	}
	if s.claim == nil || s.second || s.sealed != nil {
		return &api.Error{Status: 409, Code: "conflict"}
	}
	s.sealed = sealed
	return nil
}

func (m *memRelay) KeyxDelete(_ context.Context, slot, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.get(slot, secret); err != nil {
		return err
	}
	delete(m.slots, string(slot))
	return nil
}

type events struct {
	mu  sync.Mutex
	got []string
	all []Event
	ch  chan string
}

func newEvents() *events { return &events{ch: make(chan string, 16)} }

func (e *events) emit(name string, ev Event) {
	e.mu.Lock()
	e.got = append(e.got, name)
	e.all = append(e.all, ev)
	e.mu.Unlock()
	e.ch <- name
}

func (e *events) wait(t *testing.T, want string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case got := <-e.ch:
			if got == want {
				return
			}
		case <-deadline:
			t.Fatalf("no %s; saw %v", want, e.got)
		}
	}
}

func writeKey(t *testing.T, dir, name string) []byte {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(block)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

func services(t *testing.T) (*Service, *Service, *events, *events, string, string) {
	relay := newMemRelay()
	cdir, pdir := t.TempDir(), t.TempDir()
	cev, pev := newEvents(), newEvents()
	c := NewService(relay, "MacBook", func() (string, error) { return cdir, nil }, cev.emit)
	p := NewService(relay, "iPhone", func() (string, error) { return pdir, nil }, pev.emit)
	c.poll, p.poll = 10*time.Millisecond, 10*time.Millisecond
	return c, p, cev, pev, cdir, pdir
}

func TestServiceHandsTheKeyToThePhone(t *testing.T) {
	c, p, cev, pev, cdir, pdir := services(t)
	key := writeKey(t, cdir, "id_ed25519")
	ctx := context.Background()

	st, err := c.Offer(ctx, "id_ed25519")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(st.Code), key[:40]) {
		t.Fatal("the QR code carries the key")
	}
	rc, err := p.Receive(ctx, st.Code)
	if err != nil {
		t.Fatal(err)
	}
	if rc.Computer != "MacBook" {
		t.Fatal(rc.Computer)
	}
	cev.wait(t, EventClaimed)
	if cev.all[0].Device != "iPhone" {
		t.Fatalf("claimed by %q", cev.all[0].Device)
	}
	if _, err := c.Confirm(ctx, st.ID, rc.Digits); err != nil {
		t.Fatal(err)
	}
	cev.wait(t, EventSent)
	pev.wait(t, EventReceived)
	got, err := os.ReadFile(filepath.Join(pdir, "id_ed25519")) //nolint:gosec // a test folder
	if err != nil || !bytes.Equal(got, key) {
		t.Fatalf("the phone's key differs: %v", err)
	}
}

func TestServiceStopsOnASecondDevice(t *testing.T) {
	c, p, cev, _, cdir, _ := services(t)
	writeKey(t, cdir, "id_ed25519")
	ctx := context.Background()
	st, err := c.Offer(ctx, "id_ed25519")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Receive(ctx, st.Code); err != nil {
		t.Fatal(err)
	}
	// Someone else photographed the code and scans it too.
	other := NewService(c.relay, "Stranger", func() (string, error) { return t.TempDir(), nil }, func(string, Event) {})
	if _, err := other.Receive(ctx, st.Code); err == nil {
		t.Fatal("a second claim was taken")
	}
	cev.wait(t, EventSecond)
	if _, err := c.Confirm(ctx, st.ID, "123456"); err == nil {
		t.Fatal("confirmed after a second device")
	}
}

func TestServiceWrongDigitsThenEnd(t *testing.T) {
	c, p, cev, pev, cdir, _ := services(t)
	writeKey(t, cdir, "id_ed25519")
	ctx := context.Background()
	st, _ := c.Offer(ctx, "id_ed25519")
	rc, err := p.Receive(ctx, st.Code)
	if err != nil {
		t.Fatal(err)
	}
	cev.wait(t, EventClaimed)
	wrong := "000000"
	if rc.Digits == wrong {
		wrong = "111111"
	}
	left, err := c.Confirm(ctx, st.ID, wrong)
	if err == nil || left != Attempts-1 {
		t.Fatalf("left %d, %v", left, err)
	}
	_, _ = c.Confirm(ctx, st.ID, wrong)
	if _, err := c.Confirm(ctx, st.ID, wrong); err == nil {
		t.Fatal("third wrong code did not end it")
	}
	pev.wait(t, EventEnded)
	if _, err := c.Confirm(ctx, st.ID, rc.Digits); err == nil {
		t.Fatal("the right code worked after the transfer ended")
	}
}

func TestServiceRefusesAKeyOutsideTheFolder(t *testing.T) {
	c, _, _, _, cdir, _ := services(t)
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(cdir, "id_link")); err != nil {
		t.Skip(err)
	}
	for _, name := range []string{"../secret", "id_link", "known_hosts", ""} {
		if _, err := c.Offer(context.Background(), name); err == nil {
			t.Errorf("offered %q", name)
		}
	}
}

// ADR 0058: the computer shows the code and receives; the phone scans it,
// types the digits the computer shows, and sends its key.
func TestServiceHandsTheKeyToTheComputer(t *testing.T) {
	c, p, cev, pev, cdir, pdir := services(t)
	key := writeKey(t, pdir, "id_phone")
	ctx := context.Background()

	st, err := c.Await(ctx)
	if err != nil {
		t.Fatal(err)
	}
	up, err := p.SendTo(ctx, st.Code, "id_phone")
	if err != nil {
		t.Fatal(err)
	}
	if up.Computer != "MacBook" {
		t.Fatal(up.Computer)
	}
	cev.wait(t, EventClaimed)
	shown := cev.all[0].Digits
	if cev.all[0].Device != "iPhone" || len(shown) != 6 {
		t.Fatalf("claimed %+v", cev.all[0])
	}
	if _, err := p.SendConfirm(ctx, up.ID, shown); err != nil {
		t.Fatal(err)
	}
	pev.wait(t, EventSent)
	cev.wait(t, EventReceived)
	got, err := os.ReadFile(filepath.Join(cdir, "id_phone")) //nolint:gosec // a test folder
	if err != nil || !bytes.Equal(got, key) {
		t.Fatalf("the computer's key differs: %v", err)
	}
}

// A down code (the computer sends) cannot be used to send a key back, and
// an Up code cannot be used to receive one.
func TestServiceKeepsTheDirections(t *testing.T) {
	c, p, _, _, cdir, pdir := services(t)
	writeKey(t, cdir, "id_ed25519")
	writeKey(t, pdir, "id_phone")
	ctx := context.Background()
	down, _ := c.Offer(ctx, "id_ed25519")
	if _, err := p.SendTo(ctx, down.Code, "id_phone"); err == nil {
		t.Error("sent a key to a code that offers one")
	}
	upc, _ := c.Await(ctx)
	if _, err := p.Receive(ctx, upc.Code); err == nil {
		t.Error("received from a code that waits for a key")
	}
	if _, err := c.Confirm(ctx, upc.ID, "123456"); err == nil {
		t.Error("the receiving computer confirmed digits")
	}
}

func TestServiceUpWrongDigitsThenEnd(t *testing.T) {
	c, p, cev, pev, _, pdir := services(t)
	writeKey(t, pdir, "id_phone")
	ctx := context.Background()
	st, _ := c.Await(ctx)
	up, err := p.SendTo(ctx, st.Code, "id_phone")
	if err != nil {
		t.Fatal(err)
	}
	cev.wait(t, EventClaimed)
	wrong := "000000"
	if cev.all[0].Digits == wrong {
		wrong = "111111"
	}
	for i := 1; i < Attempts; i++ {
		left, err := p.SendConfirm(ctx, up.ID, wrong)
		if err == nil || left != Attempts-i {
			t.Fatalf("try %d: left %d %v", i, left, err)
		}
	}
	if _, err := p.SendConfirm(ctx, up.ID, wrong); err == nil {
		t.Fatal("the last wrong code was taken")
	}
	pev.wait(t, EventEnded)
	// The computer sees the slot gone and ends too; nothing was imported.
	cev.wait(t, EventEnded)
	for _, e := range cev.all {
		if e.Key != nil {
			t.Fatal("a key arrived after wrong codes")
		}
	}
}
