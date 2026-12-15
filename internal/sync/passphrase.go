package sync

import (
	"context"
	"errors"

	"davish/internal/sync/api"
	"davish/internal/vault"
)

// ErrKeysBusy means the account's keys changed while the passphrase was being
// changed (another computer); reading them again and retrying is safe.
var ErrKeysBusy = errors.New("sync: the account's keys changed meanwhile")

// ChangePassphrase replaces the passphrase envelope (spec 6.3): the current
// passphrase opens the keys, which must be the ones this computer holds, and
// a new envelope with a new salt and the same Secret Key replaces the old
// one, only if nobody changed the keys meanwhile. The VK, the epoch and every
// record stay as they are; the recovery key keeps working. secretKey is ""
// on a computer that keeps one.
func (k *Keys) ChangePassphrase(ctx context.Context, current, next, secretKey string) error {
	if err := CheckPassphrase(next); err != nil {
		return err
	}
	c, tok, user, err := k.auth.session(ctx)
	if err != nil {
		return err
	}
	sk, err := k.secretKey(secretKey)
	if err != nil {
		return err
	}
	env, err := c.Keys(ctx, tok)
	if err != nil {
		return err
	}
	keys, err := vault.OpenPassphraseEnvelope(fromWire(env.Passphrase), []byte(current), sk, user)
	if err != nil {
		return ErrWrongUnlock
	}
	defer clearKeys(&keys)
	if err := k.checkHeld(user, env.Epoch, keys); err != nil {
		return err
	}
	return k.putPassphrase(ctx, c, tok, user, env, keys, next, sk)
}

// ResetPassphrase is for a forgotten passphrase or a lost Secret Key (spec
// 6.3): the recovery key opens the keys, and a new passphrase goes in with a
// new Secret Key. The returned kit has the new Secret Key and the same
// recovery key. Other computers keep syncing with the keys they hold and ask
// for the new Secret Key at their next unlock.
func (k *Keys) ResetPassphrase(ctx context.Context, recoveryKey, next string) (EmergencyKit, error) {
	if err := CheckPassphrase(next); err != nil {
		return EmergencyKit{}, err
	}
	rk, err := vault.ParseRecoveryKey(recoveryKey)
	if err != nil {
		return EmergencyKit{}, err
	}
	c, tok, user, err := k.auth.session(ctx)
	if err != nil {
		return EmergencyKit{}, err
	}
	env, err := c.Keys(ctx, tok)
	if err != nil {
		return EmergencyKit{}, err
	}
	keys, err := vault.OpenRecoveryEnvelope(fromWire(env.Recovery), rk, user)
	if err != nil {
		return EmergencyKit{}, ErrWrongUnlock
	}
	defer clearKeys(&keys)
	if err := k.checkPin(user, env.Epoch, keys, env.Recovery.Rotation); err != nil {
		return EmergencyKit{}, err
	}
	sk, err := vault.NewSecretKey()
	if err != nil {
		return EmergencyKit{}, err
	}
	if err := k.putPassphrase(ctx, c, tok, user, env, keys, next, sk); err != nil {
		return EmergencyKit{}, err
	}
	return EmergencyKit{SecretKey: vault.FormatSecretKey(sk), RecoveryKey: vault.FormatRecoveryKey(rk)}, nil
}

// checkHeld requires keys to be the ones this computer holds at epoch: a
// passphrase change is not the way to take new keys.
func (k *Keys) checkHeld(user string, epoch int, keys vault.Keys) error {
	h, ok := k.held(user)
	switch {
	case !ok:
		return ErrNotUnlocked
	case h.Epoch != epoch:
		return api.ErrStaleEpoch
	case string(h.VK) != string(keys.VK[:]) || string(h.KID) != string(keys.KID[:]):
		return ErrKeyChanged
	}
	return nil
}

// putPassphrase seals keys under next and sk and replaces the passphrase
// envelope, keeping the epoch's rotation proof as the server requires; then
// this computer keeps the keys and the Secret Key.
func (k *Keys) putPassphrase(ctx context.Context, c *api.Client, tok, user string, env api.Keys, keys vault.Keys, next string, sk []byte) error {
	pe, err := vault.SealPassphraseEnvelope(keys, []byte(next), sk, user, env.Epoch, k.params)
	if err != nil {
		return err
	}
	pw := toWire(pe)
	pw.Rotation = env.Passphrase.Rotation
	if _, err := c.PutKeys(ctx, tok, api.PutKeys{ExpectedVersion: env.Version, Epoch: env.Epoch, Passphrase: &pw}); err != nil {
		if errors.Is(err, api.ErrConflict) {
			return ErrKeysBusy
		}
		return err
	}
	if err := k.keep(user, env.Epoch, keys, sk); err != nil {
		k.auth.cfg.Log.Warn("sync: the keychain refused the keys; this device asks again next time")
	}
	return nil
}
