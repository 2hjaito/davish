package sync

import (
	"context"
	"errors"

	"davish/internal/sync/api"
	"davish/internal/sync/records"
	"davish/internal/vault"
)

// rekeyTries is how often a re-key reads the account again when a record
// changed between reading it and sending the new keys.
const rekeyTries = 3

// Rekey moves the account to new keys (spec 6.4), as after a device was
// revoked: a new VK at the next epoch, the same K_id, every record sealed
// again, a new Secret Key and a new recovery key. The server applies it in
// one transaction.
//
// The passphrase must open the account's current keys: a re-key does not
// change it, and one mistyped here would lock out every other device.
// secretKey is needed only on a device that keeps none (unlocked with the
// recovery key). The returned kit has the new Secret Key and recovery key;
// the old ones no longer open anything, and other computers ask for the new
// Secret Key once.
//
// A device that was revoked keeps what it already downloaded (spec 5.4);
// what is written after the re-key is sealed with a key it never sees.
func (k *Keys) Rekey(ctx context.Context, passphrase, secretKey string) (EmergencyKit, error) {
	c, tok, user, err := k.auth.session(ctx)
	if err != nil {
		return EmergencyKit{}, err
	}
	h, ok := k.held(user)
	if !ok {
		return EmergencyKit{}, ErrNotUnlocked
	}
	sk, err := k.secretKey(secretKey)
	if err != nil {
		return EmergencyKit{}, err
	}
	env, err := c.Keys(ctx, tok)
	if err != nil {
		return EmergencyKit{}, err
	}
	if env.Epoch != h.Epoch {
		return EmergencyKit{}, api.ErrStaleEpoch // re-keyed elsewhere: unlock first
	}
	cur, err := vault.OpenPassphraseEnvelope(fromWire(env.Passphrase), []byte(passphrase), sk, user)
	if err != nil {
		return EmergencyKit{}, ErrWrongUnlock
	}
	defer clearKeys(&cur)
	if string(cur.VK[:]) != string(h.VK) || string(cur.KID[:]) != string(h.KID) {
		return EmergencyKit{}, ErrKeyChanged
	}

	next, err := vault.NewKeys()
	if err != nil {
		return EmergencyKit{}, err
	}
	defer clearKeys(&next)
	next.KID = cur.KID // record ids stay what they are
	epoch := env.Epoch + 1
	fp, err := vault.Fingerprint(next.VK)
	if err != nil {
		return EmergencyKit{}, err
	}
	proof, err := vault.RotationProof(cur.VK, user, env.Epoch, epoch, fp)
	if err != nil {
		return EmergencyKit{}, err
	}
	rk, err := vault.NewRecoveryKey()
	if err != nil {
		return EmergencyKit{}, err
	}
	// A new Secret Key too: the old epoch's envelopes, which the server
	// still could serve, then no longer open with what a new computer is
	// given, so a re-key cannot be rolled back on one.
	newSK, err := vault.NewSecretKey()
	if err != nil {
		return EmergencyKit{}, err
	}
	pe, err := vault.SealPassphraseEnvelope(next, []byte(passphrase), newSK, user, epoch, k.params)
	if err != nil {
		return EmergencyKit{}, err
	}
	re, err := vault.SealRecoveryEnvelope(next, rk, user, epoch)
	if err != nil {
		return EmergencyKit{}, err
	}
	pw, rw := toWire(pe), toWire(re)
	pw.Rotation, rw.Rotation = proof, proof

	from, err := records.NewCodec(cur, user, env.Epoch)
	if err != nil {
		return EmergencyKit{}, err
	}
	defer from.Close()
	to, err := records.NewCodec(next, user, epoch)
	if err != nil {
		return EmergencyKit{}, err
	}
	defer to.Close()

	for try := 1; ; try++ {
		items, err := resealAll(ctx, c, tok, from, to)
		if err != nil {
			return EmergencyKit{}, err
		}
		_, err = c.Rekey(ctx, tok, api.Rekey{
			ExpectedVersion: env.Version, Epoch: epoch, Passphrase: pw, Recovery: rw, Records: items,
		})
		if err == nil {
			break
		}
		// A record written or added meanwhile: read them all again.
		if try < rekeyTries && (errors.Is(err, api.ErrConflict) || errors.Is(err, api.ErrRekeyIncomplete)) {
			continue
		}
		return EmergencyKit{}, err
	}

	kit := EmergencyKit{SecretKey: vault.FormatSecretKey(newSK), RecoveryKey: vault.FormatRecoveryKey(rk)}
	// The new keys are on the server; the passphrase opens them even if the
	// keychain refuses what follows, and the proof lets this device check
	// them then like any other.
	if err := k.keep(user, epoch, next, newSK); err != nil {
		k.auth.cfg.Log.Warn("sync: the keychain refused the new keys; this device asks for the passphrase next time")
	}
	return kit, nil
}

// resealAll reads every record of the account, deleted ones included, and
// seals each for to. A record that does not open stops the re-key: the
// server takes the new keys only with every record, and leaving one behind
// would lose it.
func resealAll(ctx context.Context, c *api.Client, tok string, from, to *records.Codec) ([]api.PushItem, error) {
	items := []api.PushItem{}
	at := map[string]int{} // a record written while paging comes again, later
	cursor := ""
	var pages api.Pages
	for {
		if err := pages.Next(cursor); err != nil {
			return nil, err
		}
		page, err := c.Pull(ctx, tok, cursor)
		if err != nil {
			return nil, err
		}
		if page.Epoch != from.Epoch() {
			return nil, api.ErrStaleEpoch
		}
		for _, r := range page.Records {
			it, err := from.Reseal(r, to)
			if err != nil {
				return nil, ErrUnreadable
			}
			if i, ok := at[it.ID]; ok {
				if it.BaseVersion > items[i].BaseVersion {
					items[i] = it
				}
				continue
			}
			at[it.ID] = len(items)
			items = append(items, it)
		}
		cursor = page.Cursor
		if !page.More {
			return items, nil
		}
	}
}

func clearKeys(k *vault.Keys) {
	clear(k.VK[:])
	clear(k.KID[:])
}
