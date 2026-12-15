package vault

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

const testUser = "0d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f"

func mustKeys(t *testing.T) Keys {
	t.Helper()
	k, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func mustSecret(t *testing.T) []byte {
	t.Helper()
	k, err := NewSecretKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestPassphraseEnvelopeRoundTrip(t *testing.T) {
	keys, sk := mustKeys(t), mustSecret(t)
	e, err := SealPassphraseEnvelope(keys, []byte("correct horse battery"), sk, testUser, 1, MinEnvelopeParams)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != KindPassphrase || e.Epoch != 1 || len(e.Salt) != minSaltLen || len(e.Nonce) != nonceLen || len(e.Wrapped) != wrappedLen {
		t.Fatalf("envelope = %+v", e)
	}
	got, err := OpenPassphraseEnvelope(e, []byte("correct horse battery"), sk, testUser)
	if err != nil || got != keys {
		t.Fatalf("open = %v", err)
	}
}

func TestRecoveryEnvelopeRoundTrip(t *testing.T) {
	keys := mustKeys(t)
	rk, _ := NewRecoveryKey()
	e, err := SealRecoveryEnvelope(keys, rk, testUser, 3)
	if err != nil {
		t.Fatal(err)
	}
	got, err := OpenRecoveryEnvelope(e, rk, testUser)
	if err != nil || got != keys {
		t.Fatalf("open = %v", err)
	}
}

// Every way an envelope can be wrong gives the same error and no keys.
func TestEnvelopeRefusesEverythingWrong(t *testing.T) {
	keys, sk := mustKeys(t), mustSecret(t)
	pass := []byte("correct horse battery")
	good, err := SealPassphraseEnvelope(keys, pass, sk, testUser, 2, MinEnvelopeParams)
	if err != nil {
		t.Fatal(err)
	}
	rk, _ := NewRecoveryKey()
	rec, _ := SealRecoveryEnvelope(keys, rk, testUser, 2)
	otherSK := mustSecret(t)
	flip := func(b []byte, i int) []byte { c := bytes.Clone(b); c[i] ^= 1; return c }
	with := func(f func(*KeyEnvelope)) KeyEnvelope {
		e := good
		e.Salt, e.Nonce, e.Wrapped = bytes.Clone(e.Salt), bytes.Clone(e.Nonce), bytes.Clone(e.Wrapped)
		f(&e)
		return e
	}

	cases := map[string]func() (Keys, error){
		"wrong passphrase": func() (Keys, error) {
			return OpenPassphraseEnvelope(good, []byte("correct horse batterY"), sk, testUser)
		},
		"wrong secret key": func() (Keys, error) { return OpenPassphraseEnvelope(good, pass, otherSK, testUser) },
		"no secret key":    func() (Keys, error) { return OpenPassphraseEnvelope(good, pass, nil, testUser) },
		"empty passphrase": func() (Keys, error) { return OpenPassphraseEnvelope(good, nil, sk, testUser) },
		"another account": func() (Keys, error) {
			return OpenPassphraseEnvelope(good, pass, sk, "1d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f")
		},
		"wrapped changed": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Wrapped = flip(e.Wrapped, 5) }), pass, sk, testUser)
		},
		"nonce changed": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Nonce = flip(e.Nonce, 0) }), pass, sk, testUser)
		},
		"salt changed": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Salt = flip(e.Salt, 0) }), pass, sk, testUser)
		},
		"epoch changed": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Epoch = 3 }), pass, sk, testUser)
		},
		"costs changed": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Params.Time = 4 }), pass, sk, testUser)
		},
		"kind relabelled": func() (Keys, error) {
			return OpenRecoveryEnvelope(with(func(e *KeyEnvelope) { e.Kind = KindRecovery; e.Salt = nil; e.Params = Params{} }), rk, testUser)
		},
		"recovery as pass":   func() (Keys, error) { return OpenPassphraseEnvelope(rec, pass, sk, testUser) },
		"wrong recovery key": func() (Keys, error) { r, _ := NewRecoveryKey(); return OpenRecoveryEnvelope(rec, r, testUser) },
		"recovery other user": func() (Keys, error) {
			return OpenRecoveryEnvelope(rec, rk, "1d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f")
		},
		"truncated wrapped": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Wrapped = e.Wrapped[:40] }), pass, sk, testUser)
		},
		"epoch zero": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Epoch = 0 }), pass, sk, testUser)
		},
		"short salt": func() (Keys, error) {
			return OpenPassphraseEnvelope(with(func(e *KeyEnvelope) { e.Salt = e.Salt[:8] }), pass, sk, testUser)
		},
		"no user": func() (Keys, error) { return OpenPassphraseEnvelope(good, pass, sk, "") },
	}
	for name, open := range cases {
		got, err := open()
		if !errors.Is(err, ErrDecrypt) {
			t.Errorf("%s: err = %v, want ErrDecrypt", name, err)
		}
		if got != (Keys{}) {
			t.Errorf("%s: returned keys", name)
		}
	}
}

// Costs above the caps are refused before any derivation, so an envelope a
// hostile server made cannot ask for gigabytes or minutes.
func TestEnvelopeOverCapsIsRefusedAtOnce(t *testing.T) {
	keys, sk := mustKeys(t), mustSecret(t)
	e, err := SealPassphraseEnvelope(keys, []byte("correct horse battery"), sk, testUser, 1, MinEnvelopeParams)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []Params{
		{Time: 3, Memory: 4 << 20, Threads: 4}, // 4 GiB
		{Time: 1000, Memory: 64 << 10, Threads: 4},
		{Time: 3, Memory: 64 << 10, Threads: 200},
		{Time: 0, Memory: 64 << 10, Threads: 4},
	} {
		e.Params = p
		start := time.Now()
		if _, err := OpenPassphraseEnvelope(e, []byte("correct horse battery"), sk, testUser); !errors.Is(err, ErrDecrypt) {
			t.Fatalf("%+v: err = %v", p, err)
		}
		if d := time.Since(start); d > 50*time.Millisecond {
			t.Fatalf("%+v: took %v; the derivation ran", p, d)
		}
	}
}

func TestSealRefusesWeakCosts(t *testing.T) {
	keys, sk := mustKeys(t), mustSecret(t)
	for _, p := range []Params{{Time: 1, Memory: 64 << 10, Threads: 4}, {Time: 3, Memory: 8 << 10, Threads: 4}} {
		if _, err := SealPassphraseEnvelope(keys, []byte("correct horse battery"), sk, testUser, 1, p); !errors.Is(err, ErrWeakParams) {
			t.Errorf("%+v: err = %v", p, err)
		}
	}
}

// Every envelope field is in the AAD with its length, so no two different
// envelopes share additional data.
func TestEnvelopeAADIsUnambiguous(t *testing.T) {
	base := KeyEnvelope{Kind: KindPassphrase, Epoch: 1, Salt: []byte("0123456789abcdef"), Params: MinEnvelopeParams}
	seen := map[string]string{}
	add := func(name string, e KeyEnvelope, user string) {
		k := string(envelopeAAD(e, user))
		if prev, ok := seen[k]; ok {
			t.Errorf("%s and %s share the AAD", name, prev)
		}
		seen[k] = name
	}
	add("base", base, "ab")
	add("user shifted into kind", base, "a")
	e := base
	e.Epoch = 2
	add("epoch", e, "ab")
	e = base
	e.Salt = []byte("0123456789abcdeg")
	add("salt", e, "ab")
	e = base
	e.Kind = KindRecovery
	e.Salt, e.Params = nil, Params{}
	add("recovery", e, "ab")
}

func TestDerivedKeysDiffer(t *testing.T) {
	keys := mustKeys(t)
	r1, _ := RecordKey(keys.VK, 1)
	r2, _ := RecordKey(keys.VK, 2)
	rot, _ := RotateKey(keys.VK)
	fp, _ := Fingerprint(keys.VK)
	if bytes.Equal(r1, r2) || bytes.Equal(r1, rot) || len(fp) != FingerprintLen || bytes.Equal(fp, r1[:FingerprintLen]) {
		t.Fatal("derived keys must all differ")
	}
	fp2, _ := Fingerprint(keys.VK)
	if !bytes.Equal(fp, fp2) {
		t.Fatal("the fingerprint must be stable")
	}
}

func TestRotationProof(t *testing.T) {
	oldK, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	newK, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	fp, err := Fingerprint(newK.VK)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := RotationProof(oldK.VK, "user-1", 1, 2, fp)
	if err != nil {
		t.Fatal(err)
	}
	if len(proof) != RotationLen {
		t.Fatalf("len = %d", len(proof))
	}
	if !CheckRotation(proof, oldK.VK, "user-1", 1, 2, fp) {
		t.Fatal("a good proof does not check")
	}
	otherFP, _ := Fingerprint(oldK.VK)
	tampered := bytes.Clone(proof)
	tampered[0] ^= 1
	for name, ok := range map[string]bool{
		"made with the new key": CheckRotation(proof, newK.VK, "user-1", 1, 2, fp),
		"another user":          CheckRotation(proof, oldK.VK, "user-2", 1, 2, fp),
		"other epochs":          CheckRotation(proof, oldK.VK, "user-1", 2, 3, fp),
		"another new key":       CheckRotation(proof, oldK.VK, "user-1", 1, 2, otherFP),
		"changed":               CheckRotation(tampered, oldK.VK, "user-1", 1, 2, fp),
		"short":                 CheckRotation(proof[:16], oldK.VK, "user-1", 1, 2, fp),
		"empty":                 CheckRotation(nil, oldK.VK, "user-1", 1, 2, fp),
	} {
		if ok {
			t.Errorf("%s: the proof checks", name)
		}
	}
	if _, err := RotationProof(oldK.VK, "user-1", 1, 3, fp); err == nil {
		t.Error("a proof that skips an epoch was made")
	}
}

// An epoch past what the AAD's 32 bits hold is refused, so one cannot read as
// a smaller one.
func TestEpochPastTheLimit(t *testing.T) {
	keys := mustKeys(t)
	rk, _ := NewRecoveryKey()
	e, err := SealRecoveryEnvelope(keys, rk, testUser, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.Epoch = 1<<32 + 1
	if _, err := OpenRecoveryEnvelope(e, rk, testUser); err == nil {
		t.Fatal("an envelope relabelled past the epoch limit opened")
	}
}
