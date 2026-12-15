package vault

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

// Key envelopes of sync (spec 5.1, 5.2). The vault key VK and the id key
// K_id are sealed together under a KEK the server never holds:
//
//	P      = Argon2id(passphrase, salt, t, m, p)                 32 bytes
//	S      = HKDF-SHA256(Secret Key, salt = user id, "davish/secret-key/v1")
//	KEK_p  = HKDF-SHA256(P ‖ S, "davish/kek/v1")
//	KEK_r  = HKDF-SHA256(recovery key, "davish/recovery/v1")
//	wrapped = XChaCha20-Poly1305(KEK, nonce, VK ‖ K_id, AAD)
//
// The AAD binds everything around the ciphertext (see envelopeAAD), so an
// envelope moved to another account, kind or epoch, or with its KDF
// parameters or salt changed, does not open.

const (
	// KeyLen is the size of VK and K_id.
	KeyLen = 32
	// FingerprintLen is the size of the pinned fingerprint of a VK.
	FingerprintLen = 16

	// KindPassphrase is the envelope opened with the passphrase and the
	// Secret Key.
	KindPassphrase = "passphrase"
	// KindRecovery is the envelope opened with the recovery key.
	KindRecovery = "recovery"

	envelopeLabel = "davish/envelope/v2"
	nonceLen      = chacha20poly1305.NonceSizeX
	payloadLen    = 2 * KeyLen
	wrappedLen    = payloadLen + chacha20poly1305.Overhead
	minSaltLen    = 16
	maxSaltLen    = 64
	maxUserIDLen  = 64
)

// MinEnvelopeParams are the lowest Argon2id costs an envelope is made with
// (spec 5.1). Opening accepts anything within the caps: the parameters are
// authenticated, so a server cannot lower them on an existing envelope.
var MinEnvelopeParams = Params{Time: 3, Memory: 64 << 10, Threads: 4}

// ErrWeakParams means a caller asked for an envelope under the minimum costs.
var ErrWeakParams = errors.New("vault: key derivation costs below the minimum")

// Keys is what an envelope carries.
type Keys struct {
	VK  [KeyLen]byte // encrypts records, through RecordKey
	KID [KeyLen]byte // makes record ids; survives re-keys
}

// NewKeys makes a fresh VK and K_id.
func NewKeys() (Keys, error) {
	var k Keys
	b, err := random(payloadLen)
	if err != nil {
		return k, err
	}
	copy(k.VK[:], b[:KeyLen])
	copy(k.KID[:], b[KeyLen:])
	clear(b)
	return k, nil
}

// KeyEnvelope is one sealed copy of the vault keys. Salt and Params are set
// for a passphrase envelope only.
type KeyEnvelope struct {
	Kind    string
	Epoch   int
	Salt    []byte
	Params  Params
	Nonce   []byte
	Wrapped []byte
}

// SealPassphraseEnvelope seals keys under the passphrase and the Secret Key.
func SealPassphraseEnvelope(keys Keys, passphrase, secretKey []byte, userID string, epoch int, p Params) (KeyEnvelope, error) {
	if p.Time < MinEnvelopeParams.Time || p.Memory < MinEnvelopeParams.Memory || p.Threads < 1 {
		return KeyEnvelope{}, ErrWeakParams
	}
	if err := checkParams(p); err != nil {
		return KeyEnvelope{}, err
	}
	salt, err := random(minSaltLen)
	if err != nil {
		return KeyEnvelope{}, err
	}
	nonce, err := random(nonceLen)
	if err != nil {
		return KeyEnvelope{}, err
	}
	e := KeyEnvelope{Kind: KindPassphrase, Epoch: epoch, Salt: salt, Params: p, Nonce: nonce}
	return sealEnvelope(e, keys, passphrase, secretKey, nil, userID)
}

// SealRecoveryEnvelope seals keys under the recovery key.
func SealRecoveryEnvelope(keys Keys, recoveryKey []byte, userID string, epoch int) (KeyEnvelope, error) {
	nonce, err := random(nonceLen)
	if err != nil {
		return KeyEnvelope{}, err
	}
	e := KeyEnvelope{Kind: KindRecovery, Epoch: epoch, Nonce: nonce}
	return sealEnvelope(e, keys, nil, nil, recoveryKey, userID)
}

// OpenPassphraseEnvelope opens e with the passphrase and the Secret Key. Every
// failure, whatever its cause, is ErrDecrypt, and the expensive derivation
// never runs on an envelope whose shape or costs are out of bounds.
func OpenPassphraseEnvelope(e KeyEnvelope, passphrase, secretKey []byte, userID string) (Keys, error) {
	if e.Kind != KindPassphrase || checkParams(e.Params) != nil || len(e.Salt) < minSaltLen || len(e.Salt) > maxSaltLen {
		return Keys{}, ErrDecrypt
	}
	return openEnvelope(e, passphrase, secretKey, nil, userID)
}

// OpenRecoveryEnvelope opens e with the recovery key.
func OpenRecoveryEnvelope(e KeyEnvelope, recoveryKey []byte, userID string) (Keys, error) {
	if e.Kind != KindRecovery || len(e.Salt) != 0 || e.Params != (Params{}) {
		return Keys{}, ErrDecrypt
	}
	return openEnvelope(e, nil, nil, recoveryKey, userID)
}

func sealEnvelope(e KeyEnvelope, keys Keys, passphrase, secretKey, recoveryKey []byte, userID string) (KeyEnvelope, error) {
	if err := checkCommon(e, userID); err != nil {
		return KeyEnvelope{}, err
	}
	kek, err := deriveKEK(e, passphrase, secretKey, recoveryKey, userID)
	if err != nil {
		return KeyEnvelope{}, err
	}
	defer clear(kek)
	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return KeyEnvelope{}, fmt.Errorf("vault: cipher: %w", err)
	}
	payload := append(keys.VK[:], keys.KID[:]...)
	defer clear(payload)
	e.Wrapped = aead.Seal(nil, e.Nonce, payload, envelopeAAD(e, userID))
	return e, nil
}

func openEnvelope(e KeyEnvelope, passphrase, secretKey, recoveryKey []byte, userID string) (Keys, error) {
	if checkCommon(e, userID) != nil || len(e.Wrapped) != wrappedLen {
		return Keys{}, ErrDecrypt
	}
	kek, err := deriveKEK(e, passphrase, secretKey, recoveryKey, userID)
	if err != nil {
		return Keys{}, ErrDecrypt
	}
	defer clear(kek)
	aead, err := chacha20poly1305.NewX(kek)
	if err != nil {
		return Keys{}, ErrDecrypt
	}
	payload, err := aead.Open(nil, e.Nonce, e.Wrapped, envelopeAAD(e, userID))
	if err != nil || len(payload) != payloadLen {
		return Keys{}, ErrDecrypt
	}
	defer clear(payload)
	var k Keys
	copy(k.VK[:], payload[:KeyLen])
	copy(k.KID[:], payload[KeyLen:])
	return k, nil
}

func checkCommon(e KeyEnvelope, userID string) error {
	if e.Epoch < 1 || e.Epoch > MaxEpoch || userID == "" || len(userID) > maxUserIDLen || len(e.Nonce) != nonceLen {
		return ErrDecrypt
	}
	return nil
}

// deriveKEK turns the secrets into the key-encryption key of e.Kind.
func deriveKEK(e KeyEnvelope, passphrase, secretKey, recoveryKey []byte, userID string) ([]byte, error) {
	switch e.Kind {
	case KindPassphrase:
		if len(passphrase) == 0 || len(secretKey) != SecretKeyLen {
			return nil, ErrDecrypt
		}
		p := argon2.IDKey(passphrase, e.Salt, e.Params.Time, e.Params.Memory, e.Params.Threads, keyLen)
		defer clear(p)
		s, err := hkdf.Key(sha256.New, secretKey, []byte(userID), "davish/secret-key/v1", keyLen)
		if err != nil {
			return nil, err
		}
		defer clear(s)
		ikm := append(append(make([]byte, 0, 2*keyLen), p...), s...)
		defer clear(ikm)
		return hkdf.Key(sha256.New, ikm, nil, "davish/kek/v1", keyLen)
	case KindRecovery:
		if len(recoveryKey) != RecoveryKeyLen {
			return nil, ErrDecrypt
		}
		return hkdf.Key(sha256.New, recoveryKey, nil, "davish/recovery/v1", keyLen)
	}
	return nil, ErrDecrypt
}

// envelopeAAD is the label, then each field with its length (or as a fixed
// 4-byte number), so no two different envelopes give the same bytes:
//
//	"davish/envelope/v2" ‖ lp(user id) ‖ lp(kind) ‖ u32(epoch)
//	‖ lp(alg) ‖ u32(t) ‖ u32(m) ‖ u32(p) ‖ lp(salt)
//
// lp is a 2-byte big-endian length then the bytes; u32 is big-endian. A
// recovery envelope has an empty alg and salt and zero costs.
func envelopeAAD(e KeyEnvelope, userID string) []byte {
	alg := ""
	if e.Kind == KindPassphrase {
		alg = algArgon2id
	}
	b := []byte(envelopeLabel)
	b = lp(b, []byte(userID))
	b = lp(b, []byte(e.Kind))
	b = binary.BigEndian.AppendUint32(b, uint32(e.Epoch)) //nolint:gosec // checked >= 1 and small
	b = lp(b, []byte(alg))
	b = binary.BigEndian.AppendUint32(b, e.Params.Time)
	b = binary.BigEndian.AppendUint32(b, e.Params.Memory)
	b = binary.BigEndian.AppendUint32(b, uint32(e.Params.Threads))
	return lp(b, e.Salt)
}

func lp(b, v []byte) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(v))) //nolint:gosec // every field is bounded well under 64 KiB
	return append(b, v...)
}

// RecordKey is K_rec of an epoch: the key records of that epoch are sealed
// with (spec 5.3).
func RecordKey(vk [KeyLen]byte, epoch int) ([]byte, error) {
	return hkdf.Key(sha256.New, vk[:], nil, "davish/record/v1/"+strconv.Itoa(epoch), keyLen)
}

// RotateKey is K_rot: an old VK proves a re-key with it (spec 5.7).
func RotateKey(vk [KeyLen]byte) ([]byte, error) {
	return hkdf.Key(sha256.New, vk[:], nil, "davish/rotate/v1", keyLen)
}

// Fingerprint is FP, what a device pins to notice a substituted VK (spec 5.7).
// It is not a secret.
func Fingerprint(vk [KeyLen]byte) ([]byte, error) {
	return hkdf.Key(sha256.New, vk[:], nil, "davish/fingerprint/v1", FingerprintLen)
}

// MaxEpoch is the highest key epoch: the AAD carries an epoch in 32 bits, so
// a larger one would read as a smaller one.
const MaxEpoch = 1<<31 - 1

// RotationLen is the size of a re-key proof.
const RotationLen = sha256.Size

const rotationLabel = "davish/rotate/v1"

// RotationProof is the rotation field of a re-key's envelopes (spec 5.7):
//
//	HMAC-SHA256(K_rot(old VK), "davish/rotate/v1" ‖ lp(user id)
//	            ‖ u32(old epoch) ‖ u32(new epoch) ‖ lp(FP of the new VK))
//
// Only a holder of the old VK can make it, so a device that pinned the old
// epoch takes the new key only from someone who had the old one.
func RotationProof(oldVK [KeyLen]byte, userID string, oldEpoch, newEpoch int, newFP []byte) ([]byte, error) {
	if oldEpoch < 1 || newEpoch != oldEpoch+1 || newEpoch > MaxEpoch || userID == "" || len(userID) > maxUserIDLen || len(newFP) != FingerprintLen {
		return nil, errors.New("vault: invalid rotation")
	}
	krot, err := RotateKey(oldVK)
	if err != nil {
		return nil, err
	}
	defer clear(krot)
	b := lp([]byte(rotationLabel), []byte(userID))
	b = binary.BigEndian.AppendUint32(b, uint32(oldEpoch)) //nolint:gosec // checked >= 1
	b = binary.BigEndian.AppendUint32(b, uint32(newEpoch)) //nolint:gosec // checked >= 2
	b = lp(b, newFP)
	m := hmac.New(sha256.New, krot)
	m.Write(b)
	return m.Sum(nil), nil
}

// CheckRotation reports whether proof is RotationProof for these values. It
// compares in constant time.
func CheckRotation(proof []byte, oldVK [KeyLen]byte, userID string, oldEpoch, newEpoch int, newFP []byte) bool {
	want, err := RotationProof(oldVK, userID, oldEpoch, newEpoch, newFP)
	return err == nil && len(proof) == RotationLen && hmac.Equal(proof, want)
}
