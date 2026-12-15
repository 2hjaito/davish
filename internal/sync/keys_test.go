package sync

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"davish/internal/sync/api"
	"davish/internal/vault"
)

const testPassphrase = "a long and private phrase"

// device signs another computer into the harness's account, with a keychain
// of its own, and returns its key flows.
func (h *harness) device(t *testing.T) (*Keys, *fakeKeyring) {
	t.Helper()
	kr := newKeyring()
	states := make(chan Status, 16)
	a := NewAuth(AuthConfig{
		Beta: true, BaseURL: h.srv.URL, Keyring: kr,
		Device: api.DeviceInfo{Name: "Other", OS: "linux", AppVersion: "1.17.0"},
		Emit:   func(s Status) { states <- s },
		wait:   func(ctx context.Context, _ time.Duration) error { return ctx.Err() },
	})
	t.Cleanup(a.Close)
	s, err := a.SignIn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.srv.Approve(s.UserCode, h.userID); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for s.State != StateSignedIn {
		select {
		case s = <-states:
		case <-deadline:
			t.Fatal("the device never signed in")
		}
	}
	return NewKeys(a), kr
}

func keysStatus(t *testing.T, k *Keys) string {
	t.Helper()
	s, err := k.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func heldVK(t *testing.T, kr *fakeKeyring) []byte {
	t.Helper()
	var h heldKeys
	if err := json.Unmarshal([]byte(kr.get(keyVault)), &h); err != nil {
		t.Fatalf("no keys held: %v", err)
	}
	return h.VK
}

func TestCheckPassphrase(t *testing.T) {
	for p, want := range map[string]error{
		"short":                        ErrPassphraseShort,
		"123456789":                    ErrPassphraseShort,
		"1234567890":                   ErrPassphraseCommon,
		"Password 123":                 ErrPassphraseCommon,
		"correct horse battery staple": ErrPassphraseCommon,
		"aaaaaaaaaaaa":                 ErrPassphraseCommon,
		"mười ký tự!":                  nil, // counted in characters, not bytes
		testPassphrase:                 nil,
	} {
		if err := CheckPassphrase(p); !errors.Is(err, want) {
			t.Errorf("CheckPassphrase(%q) = %v, want %v", p, err, want)
		}
	}
}

func TestSetUpThenUnlockOnOtherDevices(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	first, kr1 := h.device(t)
	if s := keysStatus(t, first); s != KeysNone {
		t.Fatalf("before = %s", s)
	}
	if _, err := first.SetUp(ctx, "too short"); !errors.Is(err, ErrPassphraseShort) {
		t.Fatalf("short passphrase = %v", err)
	}
	kit, err := first.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.ParseSecretKey(kit.SecretKey); err != nil {
		t.Fatalf("kit secret key %q: %v", kit.SecretKey, err)
	}
	if _, err := vault.ParseRecoveryKey(kit.RecoveryKey); err != nil {
		t.Fatalf("kit recovery key: %v", err)
	}
	if s := keysStatus(t, first); s != KeysUnlocked {
		t.Fatalf("after setup = %s", s)
	}
	if kr1.get(keySecret) == "" || kr1.get(keyPin) == "" {
		t.Fatal("the first device kept no Secret Key or pin")
	}
	// Turning it on again never replaces the keys.
	if _, err := first.SetUp(ctx, "another long phrase"); !errors.Is(err, ErrKeysExist) {
		t.Fatalf("second setup = %v", err)
	}

	// A second computer: locked, then opened with the passphrase and the
	// Secret Key as typed from the kit.
	second, kr2 := h.device(t)
	if s := keysStatus(t, second); s != KeysLocked {
		t.Fatalf("second device = %s", s)
	}
	if err := second.Unlock(ctx, testPassphrase, kit.SecretKey); err != nil {
		t.Fatal(err)
	}
	if string(heldVK(t, kr2)) != string(heldVK(t, kr1)) {
		t.Fatal("the second device holds another key")
	}

	// A third one with the recovery key only: same key, no Secret Key kept.
	third, kr3 := h.device(t)
	if err := third.UnlockWithRecovery(ctx, kit.RecoveryKey); err != nil {
		t.Fatal(err)
	}
	if string(heldVK(t, kr3)) != string(heldVK(t, kr1)) || kr3.get(keySecret) != "" {
		t.Fatal("recovery unlock kept the wrong things")
	}
}

func TestUnlockRefusesWrongSecrets(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	first, _ := h.device(t)
	kit, err := first.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := vault.NewSecretKey()
	otherRK, _ := vault.NewRecoveryKey()
	second, kr := h.device(t)
	for name, try := range map[string]func() error{
		"wrong passphrase":   func() error { return second.Unlock(ctx, "a long and private phrasE", kit.SecretKey) },
		"another secret key": func() error { return second.Unlock(ctx, testPassphrase, vault.FormatSecretKey(other)) },
		"wrong recovery key": func() error { return second.UnlockWithRecovery(ctx, vault.FormatRecoveryKey(otherRK)) },
	} {
		if err := try(); !errors.Is(err, ErrWrongUnlock) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := second.Unlock(ctx, testPassphrase, "DK1-not-a-key"); !errors.Is(err, vault.ErrKeyCode) {
		t.Errorf("typo: %v", err)
	}
	if kr.get(keyVault) != "" || kr.get(keySecret) != "" || kr.get(keyPin) != "" {
		t.Fatal("a failed unlock wrote to the keychain")
	}
	if s := keysStatus(t, second); s != KeysLocked {
		t.Fatalf("after failures = %s", s)
	}
}

// A key that changes under a pinned device stops it (spec 5.7): the same
// epoch with another VK, or a higher epoch it cannot check.
func TestPinnedKeyRefusesSubstitution(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	dev, kr := h.device(t)
	kit, err := dev.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	sk, _ := vault.ParseSecretKey(kit.SecretKey)

	// Someone with the account replaces the envelopes at the same epoch with
	// a key of their own. (They would need the passphrase and Secret Key to
	// make it open at all; the test has them, to reach the pin check.)
	c, tok, user, err := dev.auth.session(ctx)
	if err != nil {
		t.Fatal(err)
	}
	forged, _ := vault.NewKeys()
	pe, _ := vault.SealPassphraseEnvelope(forged, []byte(testPassphrase), sk, user, 1, vault.MinEnvelopeParams)
	rk, _ := vault.NewRecoveryKey()
	re, _ := vault.SealRecoveryEnvelope(forged, rk, user, 1)
	pw, rw := toWire(pe), toWire(re)
	if _, err := c.PutKeys(ctx, tok, api.PutKeys{ExpectedVersion: 1, Epoch: 1, Passphrase: &pw, Recovery: &rw}); err != nil {
		t.Fatal(err)
	}
	if err := kr.Delete(keyService, keyVault); err != nil { // the cached key is gone, the pin stays
		t.Fatal(err)
	}
	if err := dev.Unlock(ctx, testPassphrase, kit.SecretKey); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("substituted key = %v", err)
	}
	if kr.get(keyVault) != "" {
		t.Fatal("the substituted key was kept")
	}

	// A re-key to epoch 2 with a made-up proof: this device no longer holds
	// the old key to check it with, so it cannot follow (TestRekey covers a
	// device that does).
	pe2, _ := vault.SealPassphraseEnvelope(forged, []byte(testPassphrase), sk, user, 2, vault.MinEnvelopeParams)
	re2, _ := vault.SealRecoveryEnvelope(forged, rk, user, 2)
	pw2, rw2 := toWire(pe2), toWire(re2)
	pw2.Rotation = make([]byte, vault.RotationLen)
	rw2.Rotation = pw2.Rotation
	if _, err := c.Rekey(ctx, tok, api.Rekey{ExpectedVersion: 2, Epoch: 2, Passphrase: pw2, Recovery: rw2}); err != nil {
		t.Fatal(err)
	}
	if err := dev.Unlock(ctx, testPassphrase, kit.SecretKey); !errors.Is(err, ErrNewEpoch) {
		t.Fatalf("higher epoch = %v", err)
	}
}

func TestSignOutForgetsTheKeys(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	dev, kr := h.device(t)
	if _, err := dev.SetUp(ctx, testPassphrase); err != nil {
		t.Fatal(err)
	}
	if err := dev.auth.SignOut(ctx); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{keyVault, keySecret, keyPin, keyDevice} {
		if kr.get(k) != "" {
			t.Errorf("%s left in the keychain", k)
		}
	}
}

func TestKeyErrorCodes(t *testing.T) {
	for err, want := range map[error]string{
		ErrPassphraseShort: "passphrase_short", ErrPassphraseCommon: "passphrase_common",
		ErrKeysExist: "keys_exist", ErrWrongUnlock: "wrong_unlock", vault.ErrKeyCode: "key_typo",
		ErrKeyChanged: "key_changed", ErrNewEpoch: "new_epoch",
		ErrNoSecretKey: "secret_key_needed", ErrNotUnlocked: "not_unlocked", ErrUnreadable: "record_unreadable",
		api.ErrStaleEpoch: "rekeyed_elsewhere",
	} {
		if got := KeyErrorCode(err); got != want {
			t.Errorf("%v = %q, want %q", err, got, want)
		}
	}
	if KeyErrorCode(nil) != "" {
		t.Error("nil must have no code")
	}
}

// A keychain that refuses to read the pin (a Deny on the prompt) is not a
// device without a pin: the unlock stops instead of trusting what it opened.
func TestUnreadablePinIsNotNoPin(t *testing.T) {
	h := newHarness(t, true)
	ctx := context.Background()
	dev, kr := h.device(t)
	kit, err := dev.SetUp(ctx, testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	before := kr.get(keyPin)
	kr.failGet = keyPin
	if err := dev.Unlock(ctx, testPassphrase, kit.SecretKey); err == nil {
		t.Fatal("unlocked without reading the pin")
	}
	kr.failGet = ""
	if kr.get(keyPin) != before {
		t.Fatal("the pin was overwritten")
	}
}
