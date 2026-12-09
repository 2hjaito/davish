package vault

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Fixed inputs and the exact outputs they must give (sync spec 5.1, 5.2).
// They pin the construction: a change to a label, the AAD layout or the
// derivation fails here, and another client can check itself against the
// same file. Regenerate only on purpose, with DAVISH_WRITE_VECTORS=1.
type keyVector struct {
	UserID     string `json:"user_id"`
	Passphrase string `json:"passphrase"`
	SecretKey  string `json:"secret_key_hex"`
	SecretCode string `json:"secret_key_code"`
	Recovery   string `json:"recovery_key_hex"`
	RecCode    string `json:"recovery_key_code"`
	VK         string `json:"vk_hex"`
	KID        string `json:"kid_hex"`
	Epoch      int    `json:"epoch"`
	Salt       string `json:"salt_hex"`
	T          uint32 `json:"t"`
	M          uint32 `json:"m"`
	P          uint8  `json:"p"`
	PassNonce  string `json:"passphrase_nonce_hex"`
	PassAAD    string `json:"passphrase_aad_hex"`
	PassWrap   string `json:"passphrase_wrapped_hex"`
	RecNonce   string `json:"recovery_nonce_hex"`
	RecAAD     string `json:"recovery_aad_hex"`
	RecWrap    string `json:"recovery_wrapped_hex"`
	RecordKey1 string `json:"record_key_epoch1_hex"`
	RotateKey  string `json:"rotate_key_hex"`
	FP         string `json:"fingerprint_hex"`
}

func seq(n int, start byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

func buildVector(t *testing.T) keyVector {
	t.Helper()
	var keys Keys
	copy(keys.VK[:], seq(KeyLen, 0x10))
	copy(keys.KID[:], seq(KeyLen, 0x40))
	sk, rk := seq(SecretKeyLen, 0xa0), seq(RecoveryKeyLen, 0xc0)
	const user, pass = "0d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f", "correct horse battery staple"
	pe := KeyEnvelope{Kind: KindPassphrase, Epoch: 1, Salt: seq(16, 0x01), Params: MinEnvelopeParams, Nonce: seq(nonceLen, 0x70)}
	pe, err := sealEnvelope(pe, keys, []byte(pass), sk, nil, user)
	if err != nil {
		t.Fatal(err)
	}
	re := KeyEnvelope{Kind: KindRecovery, Epoch: 1, Nonce: seq(nonceLen, 0x90)}
	re, err = sealEnvelope(re, keys, nil, nil, rk, user)
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := RecordKey(keys.VK, 1)
	rot, _ := RotateKey(keys.VK)
	fp, _ := Fingerprint(keys.VK)
	h := hex.EncodeToString
	return keyVector{
		UserID: user, Passphrase: pass,
		SecretKey: h(sk), SecretCode: FormatSecretKey(sk), Recovery: h(rk), RecCode: FormatRecoveryKey(rk),
		VK: h(keys.VK[:]), KID: h(keys.KID[:]), Epoch: 1,
		Salt: h(pe.Salt), T: pe.Params.Time, M: pe.Params.Memory, P: pe.Params.Threads,
		PassNonce: h(pe.Nonce), PassAAD: h(envelopeAAD(pe, user)), PassWrap: h(pe.Wrapped),
		RecNonce: h(re.Nonce), RecAAD: h(envelopeAAD(re, user)), RecWrap: h(re.Wrapped),
		RecordKey1: h(rec), RotateKey: h(rot), FP: h(fp),
	}
}

func TestKeyVectors(t *testing.T) {
	path := filepath.Join("testdata", "keys_vectors.json")
	got := buildVector(t)
	if os.Getenv("DAVISH_WRITE_VECTORS") == "1" {
		b, _ := json.MarshalIndent(got, "", "  ")
		if err := os.WriteFile(path, append(b, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Skip("vectors written")
	}
	raw, err := os.ReadFile(path) //nolint:gosec // a fixed file under testdata
	if err != nil {
		t.Fatal(err)
	}
	var want keyVector
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("vectors changed:\n got %+v\nwant %+v", got, want)
	}

	// The file also opens: what another client would do with it.
	dec := func(s string) []byte { b, _ := hex.DecodeString(s); return b }
	pe := KeyEnvelope{Kind: KindPassphrase, Epoch: want.Epoch, Salt: dec(want.Salt),
		Params: Params{Time: want.T, Memory: want.M, Threads: want.P}, Nonce: dec(want.PassNonce), Wrapped: dec(want.PassWrap)}
	sk, err := ParseSecretKey(want.SecretCode)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := OpenPassphraseEnvelope(pe, []byte(want.Passphrase), sk, want.UserID)
	if err != nil || hex.EncodeToString(keys.VK[:]) != want.VK || hex.EncodeToString(keys.KID[:]) != want.KID {
		t.Fatalf("open passphrase vector: %v", err)
	}
	rk, err := ParseRecoveryKey(want.RecCode)
	if err != nil {
		t.Fatal(err)
	}
	re := KeyEnvelope{Kind: KindRecovery, Epoch: want.Epoch, Nonce: dec(want.RecNonce), Wrapped: dec(want.RecWrap)}
	if keys, err := OpenRecoveryEnvelope(re, rk, want.UserID); err != nil || hex.EncodeToString(keys.VK[:]) != want.VK {
		t.Fatalf("open recovery vector: %v", err)
	}
}
