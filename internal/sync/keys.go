package sync

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	stdsync "sync"
	"unicode/utf8"

	"davish/internal/sync/api"
	"davish/internal/vault"
)

// Turning sync on and unlocking it on a device (spec 6.1, 6.2, 5.7).
//
// The first device makes the vault key VK, the id key K_id, the Secret Key
// and the recovery key, seals VK ‖ K_id in a passphrase envelope and a
// recovery envelope, and stores them with compare-and-swap at version 0, so
// it can never replace keys that exist. Another device opens the passphrase
// envelope with the passphrase and the Secret Key, or the recovery envelope
// with the recovery key. Each device keeps VK, K_id and the Secret Key in its
// keychain, so the passphrase is asked once per device, and pins the
// fingerprint of VK: a key that changes under it stops sync instead of being
// used (re-keys come in S9).

// The states KeysStatus reports.
const (
	KeysNone     = "none"     // the account has no keys: sync was never turned on
	KeysLocked   = "locked"   // the account has keys this device has not opened
	KeysUnlocked = "unlocked" // this device holds the keys
	// KeysRekeyed: another device re-keyed the account (spec 6.4); the
	// passphrase opens the new keys here.
	KeysRekeyed = "rekeyed"
)

// Errors of the key flows, with stable codes for the UI (KeyErrorCode).
var (
	ErrPassphraseShort  = errors.New("sync: the passphrase is too short")
	ErrPassphraseCommon = errors.New("sync: the passphrase is too common")
	ErrKeysExist        = errors.New("sync: the account already has keys")
	ErrWrongUnlock      = errors.New("sync: the passphrase, Secret Key or recovery key is wrong")
	ErrKeyChanged       = errors.New("sync: the account's key changed; sync stopped")
	ErrNewEpoch         = errors.New("sync: the account was re-keyed and this device cannot check the new keys")
	ErrNoSecretKey      = errors.New("sync: this device keeps no Secret Key")
	ErrNotUnlocked      = errors.New("sync: this device does not hold the account's keys")
	ErrUnreadable       = errors.New("sync: a record of the account does not open with its key")
)

// MinPassphrase is the shortest passphrase sync accepts, in characters.
const MinPassphrase = 10

//go:embed common_passphrases.txt
var commonList string

var common = stdsync.OnceValue(func() map[string]bool {
	m := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(commonList))
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" && !strings.HasPrefix(l, "#") {
			m[l] = true
		}
	}
	return m
})

// CheckPassphrase applies the rules of spec 6.1: at least MinPassphrase
// characters, not one character repeated, not on the list of common ones.
func CheckPassphrase(p string) error {
	if utf8.RuneCountInString(p) < MinPassphrase {
		return ErrPassphraseShort
	}
	norm := strings.ToLower(strings.Join(strings.Fields(p), ""))
	if common()[norm] || strings.Count(norm, norm[:1]) == len(norm) {
		return ErrPassphraseCommon
	}
	return nil
}

// EmergencyKit is shown once when sync is turned on: the two keys a person
// needs to open the account on a new device or after losing the passphrase.
type EmergencyKit struct {
	SecretKey   string `json:"secretKey"`
	RecoveryKey string `json:"recoveryKey"`
}

// heldKeys is what the keychain holds for an unlocked device.
type heldKeys struct {
	UserID string `json:"user_id"`
	Epoch  int    `json:"epoch"`
	VK     []byte `json:"vk"`
	KID    []byte `json:"kid"`
}

type pin struct {
	UserID string `json:"user_id"`
	Epoch  int    `json:"epoch"`
	FP     []byte `json:"fp"`
}

// Keys runs the key flows for one Auth.
type Keys struct {
	auth *Auth
	kr   Keyring
	// params are the Argon2id costs of new envelopes; tests lower nothing,
	// the minimum is enforced by vault.
	params vault.Params
}

// NewKeys returns the key flows of auth. It does no I/O.
func NewKeys(auth *Auth) *Keys {
	return &Keys{auth: auth, kr: auth.cfg.Keyring, params: vault.MinEnvelopeParams}
}

// Status reports whether the account has keys and this device holds them.
// It asks the server only when the keychain holds nothing for this account.
func (k *Keys) Status(ctx context.Context) (string, error) {
	c, tok, user, err := k.auth.session(ctx)
	if err != nil {
		return "", err
	}
	if h, ok := k.held(user); ok && h.Epoch >= 1 {
		// One more request, so that Settings asks for the passphrase after
		// a re-key elsewhere; offline, the keys held here are what counts.
		if env, err := c.Keys(ctx, tok); err == nil && env.Epoch > h.Epoch {
			return KeysRekeyed, nil
		}
		return KeysUnlocked, nil
	}
	if _, err := c.Keys(ctx, tok); err != nil {
		if errors.Is(err, api.ErrNoKeys) {
			return KeysNone, nil
		}
		return "", err
	}
	return KeysLocked, nil
}

// SetUp turns sync on for an account that has no keys (spec 6.1) and returns
// the Emergency Kit, which is not kept anywhere else in readable form.
func (k *Keys) SetUp(ctx context.Context, passphrase string) (EmergencyKit, error) {
	if err := CheckPassphrase(passphrase); err != nil {
		return EmergencyKit{}, err
	}
	c, tok, user, err := k.auth.session(ctx)
	if err != nil {
		return EmergencyKit{}, err
	}
	if _, err := c.Keys(ctx, tok); !errors.Is(err, api.ErrNoKeys) {
		if err == nil {
			return EmergencyKit{}, ErrKeysExist
		}
		return EmergencyKit{}, err
	}
	keys, err := vault.NewKeys()
	if err != nil {
		return EmergencyKit{}, err
	}
	sk, err := vault.NewSecretKey()
	if err != nil {
		return EmergencyKit{}, err
	}
	rk, err := vault.NewRecoveryKey()
	if err != nil {
		return EmergencyKit{}, err
	}
	pe, err := vault.SealPassphraseEnvelope(keys, []byte(passphrase), sk, user, 1, k.params)
	if err != nil {
		return EmergencyKit{}, err
	}
	re, err := vault.SealRecoveryEnvelope(keys, rk, user, 1)
	if err != nil {
		return EmergencyKit{}, err
	}
	pw, rw := toWire(pe), toWire(re)
	// Version 0: the server refuses if keys appeared meanwhile, so two devices
	// turning sync on at once cannot overwrite each other.
	if _, err := c.PutKeys(ctx, tok, api.PutKeys{ExpectedVersion: 0, Epoch: 1, Passphrase: &pw, Recovery: &rw}); err != nil {
		if errors.Is(err, api.ErrConflict) {
			return EmergencyKit{}, ErrKeysExist
		}
		return EmergencyKit{}, err
	}
	kit := EmergencyKit{SecretKey: vault.FormatSecretKey(sk), RecoveryKey: vault.FormatRecoveryKey(rk)}
	// The keys are on the server now; the kit opens them even if the
	// keychain refuses what follows.
	if err := k.keep(user, 1, keys, sk); err != nil {
		k.auth.cfg.Log.Warn("sync: the keychain refused the keys; this device asks again next time")
	}
	return kit, nil
}

// Unlock opens the account's keys on this device with the passphrase and the
// Secret Key typed from the Emergency Kit (spec 6.2). An empty secretKey
// uses the one this device keeps, as after a re-key elsewhere (spec 6.4).
func (k *Keys) Unlock(ctx context.Context, passphrase, secretKey string) error {
	sk, err := k.secretKey(secretKey)
	if err != nil {
		return err
	}
	return k.unlock(ctx, func(env api.Keys, user string) (vault.Keys, []byte, error) {
		keys, err := vault.OpenPassphraseEnvelope(fromWire(env.Passphrase), []byte(passphrase), sk, user)
		return keys, env.Passphrase.Rotation, err
	}, sk)
}

// secretKey parses typed, or reads this device's copy when typed is empty.
func (k *Keys) secretKey(typed string) ([]byte, error) {
	if typed != "" {
		return vault.ParseSecretKey(typed)
	}
	raw, err := k.kr.Get(keyService, keySecret)
	if err != nil {
		return nil, ErrNoSecretKey
	}
	sk, err := base64.RawStdEncoding.DecodeString(raw)
	if err != nil || len(sk) != vault.SecretKeyLen {
		return nil, ErrNoSecretKey
	}
	return sk, nil
}

// UnlockWithRecovery opens the account's keys with the recovery key. The
// device keeps no Secret Key then; changing the passphrase, which makes a new
// one, comes in S10.
func (k *Keys) UnlockWithRecovery(ctx context.Context, recoveryKey string) error {
	rk, err := vault.ParseRecoveryKey(recoveryKey)
	if err != nil {
		return err
	}
	return k.unlock(ctx, func(env api.Keys, user string) (vault.Keys, []byte, error) {
		keys, err := vault.OpenRecoveryEnvelope(fromWire(env.Recovery), rk, user)
		return keys, env.Recovery.Rotation, err
	}, nil)
}

func (k *Keys) unlock(ctx context.Context, open func(api.Keys, string) (vault.Keys, []byte, error), sk []byte) error {
	c, tok, user, err := k.auth.session(ctx)
	if err != nil {
		return err
	}
	env, err := c.Keys(ctx, tok)
	if err != nil {
		return err
	}
	keys, rotation, err := open(env, user)
	if err != nil {
		return ErrWrongUnlock
	}
	if err := k.checkPin(user, env.Epoch, keys, rotation); err != nil {
		return err
	}
	return k.keep(user, env.Epoch, keys, sk)
}

// checkPin applies spec 5.7: the same epoch must give the pinned
// fingerprint, a lower one is a rollback, and the next one is taken only with
// a rotation proof made with the old key this device holds, and the same
// K_id. An epoch further on cannot be checked from here (ErrNewEpoch).
func (k *Keys) checkPin(user string, epoch int, keys vault.Keys, rotation []byte) error {
	raw, err := k.kr.Get(keyService, keyPin)
	if isMissing(err) {
		return nil // never linked here: trust what the passphrase opened
	}
	if err != nil {
		// A keychain that does not answer (a Deny on the prompt) is not
		// "no pin": taking the keys then would skip the check.
		return err
	}
	var p pin
	if json.Unmarshal([]byte(raw), &p) != nil || p.UserID != user {
		return nil // another account's pin is not this one's
	}
	fp, err := vault.Fingerprint(keys.VK)
	if err != nil {
		return err
	}
	switch {
	case epoch < p.Epoch:
		return ErrKeyChanged
	case epoch > p.Epoch:
		h, ok := k.held(user)
		if !ok || h.Epoch != p.Epoch || epoch != p.Epoch+1 {
			return ErrNewEpoch
		}
		var old [vault.KeyLen]byte
		copy(old[:], h.VK)
		defer clear(old[:])
		if !vault.CheckRotation(rotation, old, user, p.Epoch, epoch, fp) || string(keys.KID[:]) != string(h.KID) {
			return ErrKeyChanged
		}
		return nil
	case string(fp) != string(p.FP):
		return ErrKeyChanged
	}
	return nil
}

// keep stores the keys, the Secret Key (when known) and the pin.
func (k *Keys) keep(user string, epoch int, keys vault.Keys, sk []byte) error {
	fp, err := vault.Fingerprint(keys.VK)
	if err != nil {
		return err
	}
	h, _ := json.Marshal(heldKeys{UserID: user, Epoch: epoch, VK: keys.VK[:], KID: keys.KID[:]})
	p, _ := json.Marshal(pin{UserID: user, Epoch: epoch, FP: fp})
	errs := []error{
		k.kr.Set(keyService, keyVault, string(h)),
		k.kr.Set(keyService, keyPin, string(p)),
	}
	if sk != nil {
		errs = append(errs, k.kr.Set(keyService, keySecret, base64.RawStdEncoding.EncodeToString(sk)))
	}
	return errors.Join(errs...)
}

// held reads this device's keys for user, if any.
func (k *Keys) held(user string) (heldKeys, bool) {
	raw, err := k.kr.Get(keyService, keyVault)
	if err != nil {
		return heldKeys{}, false
	}
	var h heldKeys
	if json.Unmarshal([]byte(raw), &h) != nil || h.UserID != user || len(h.VK) != vault.KeyLen || len(h.KID) != vault.KeyLen {
		return heldKeys{}, false
	}
	return h, true
}

func toWire(e vault.KeyEnvelope) api.Envelope {
	w := api.Envelope{Kind: e.Kind, Epoch: e.Epoch, Nonce: e.Nonce, Wrapped: e.Wrapped}
	if e.Kind == vault.KindPassphrase {
		w.KDF = &api.KDF{Alg: "argon2id", Salt: e.Salt, T: int(e.Params.Time), M: int(e.Params.Memory), P: int(e.Params.Threads)}
	}
	return w
}

func fromWire(w api.Envelope) vault.KeyEnvelope {
	e := vault.KeyEnvelope{Kind: w.Kind, Epoch: w.Epoch, Nonce: w.Nonce, Wrapped: w.Wrapped}
	if w.KDF != nil {
		e.Salt = w.KDF.Salt
		e.Params = vault.Params{Time: clampU32(w.KDF.T), Memory: clampU32(w.KDF.M), Threads: clampU8(w.KDF.P)}
	}
	return e
}

// The wire carries plain ints; out-of-range values become ones vault refuses.
func clampU32(v int) uint32 {
	if v < 0 || v > 1<<31 {
		return 1 << 31
	}
	return uint32(v)
}

func clampU8(v int) uint8 {
	if v < 0 || v > 255 {
		return 255
	}
	return uint8(v)
}

// KeyErrorCode turns a key-flow error into a code the UI words.
func KeyErrorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrPassphraseShort):
		return "passphrase_short"
	case errors.Is(err, ErrPassphraseCommon):
		return "passphrase_common"
	case errors.Is(err, ErrKeysExist):
		return "keys_exist"
	case errors.Is(err, ErrWrongUnlock):
		return "wrong_unlock"
	case errors.Is(err, vault.ErrKeyCode):
		return "key_typo"
	case errors.Is(err, ErrKeyChanged):
		return "key_changed"
	case errors.Is(err, ErrNewEpoch):
		return "new_epoch"
	case errors.Is(err, ErrNoSecretKey):
		return "secret_key_needed"
	case errors.Is(err, ErrNotUnlocked):
		return "not_unlocked"
	case errors.Is(err, ErrUnreadable):
		return "record_unreadable"
	case errors.Is(err, api.ErrStaleEpoch):
		return "rekeyed_elsewhere"
	case errors.Is(err, ErrRevokeSelf):
		return "revoke_self"
	case errors.Is(err, ErrKeysBusy):
		return "keys_busy"
	}
	return errorCode(err)
}
