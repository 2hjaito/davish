package records

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"davish/internal/sync/api"
	"davish/internal/vault"
)

// Fixed inputs and outputs of record ids and sealing, for any other client
// (spec 5.3, 5.5). Regenerate with DAVISH_UPDATE_VECTORS=1 only when the
// format changes on purpose, and say so in the spec.

type recordVector struct {
	VK         string `json:"vk"`
	KID        string `json:"kid"`
	UserID     string `json:"user_id"`
	Epoch      int    `json:"epoch"`
	Version    int64  `json:"version"`
	Type       string `json:"type"`
	LocalID    string `json:"local_id"`
	Deleted    bool   `json:"deleted"`
	Plaintext  string `json:"plaintext"`
	Nonce      string `json:"nonce"`
	ID         string `json:"id"`
	PaddedLen  int    `json:"padded_len"`
	Ciphertext string `json:"ciphertext"`
}

func makeVector(t *testing.T, v recordVector) recordVector {
	t.Helper()
	var keys vault.Keys
	vk, _ := hex.DecodeString(v.VK)
	kid, _ := hex.DecodeString(v.KID)
	copy(keys.VK[:], vk)
	copy(keys.KID[:], kid)
	c := testCodec(t, keys, v.UserID, v.Epoch)
	nonce, _ := hex.DecodeString(v.Nonce)
	padded, err := pad([]byte(v.Plaintext))
	if err != nil {
		t.Fatal(err)
	}
	v.ID = c.ID(v.Type, v.LocalID)
	v.PaddedLen = len(padded)
	ct, err := c.seal(padded, nonce, v.ID, v.Version)
	if err != nil {
		t.Fatal(err)
	}
	v.Ciphertext = hex.EncodeToString(ct)
	// And it opens through the public path.
	got, err := c.Open(api.Record{ID: v.ID, Version: v.Version, Epoch: v.Epoch, Ciphertext: ct, Nonce: nonce, Deleted: v.Deleted})
	if err != nil {
		t.Fatalf("vector %s does not open: %v", v.LocalID, err)
	}
	if got.LocalID != v.LocalID {
		t.Fatalf("vector %s opened as %s", v.LocalID, got.LocalID)
	}
	return v
}

func TestRecordVectors(t *testing.T) {
	path := filepath.Join("testdata", "records_vectors.json")
	seed := []recordVector{
		{
			VK: hex.EncodeToString(bytes.Repeat([]byte{0x11}, 32)), KID: hex.EncodeToString(bytes.Repeat([]byte{0x22}, 32)),
			UserID: testUser, Epoch: 1, Version: 1, Type: TypeSetting, LocalID: "theme",
			Plaintext: `{"type":"setting","localId":"theme","data":{"key":"theme","value":"dark"},"updatedAt":"2026-12-09T08:30:00Z","deviceId":"` + testDevice + `"}`,
			Nonce:     hex.EncodeToString(bytes.Repeat([]byte{0x33}, nonceLen)),
		},
		{
			VK: hex.EncodeToString(bytes.Repeat([]byte{0x44}, 32)), KID: hex.EncodeToString(bytes.Repeat([]byte{0x55}, 32)),
			UserID: testUser, Epoch: 2, Version: 7, Type: TypeServer, LocalID: "0123456789abcdef", Deleted: true,
			Plaintext: `{"type":"server","localId":"0123456789abcdef","updatedAt":"2026-12-09T08:30:00Z","deviceId":"` + testDevice + `","deleted":true}`,
			Nonce:     hex.EncodeToString(bytes.Repeat([]byte{0x66}, nonceLen)),
		},
	}
	if os.Getenv("DAVISH_UPDATE_VECTORS") == "1" {
		out := make([]recordVector, len(seed))
		for i, v := range seed {
			out[i] = makeVector(t, v)
		}
		data, _ := json.MarshalIndent(out, "", "  ")
		if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path) //nolint:gosec // a fixed file under testdata
	if err != nil {
		t.Fatal(err)
	}
	var want []recordVector
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(seed) {
		t.Fatalf("%d vectors on file, %d in the test", len(want), len(seed))
	}
	for i, w := range want {
		if got := makeVector(t, seed[i]); got != w {
			t.Errorf("vector %d changed:\n got  %+v\n want %+v", i, got, w)
		}
	}
}

// Open must never panic or accept garbage, whatever the server sends.
func FuzzOpen(f *testing.F) {
	var keys vault.Keys
	copy(keys.VK[:], bytes.Repeat([]byte{1}, 32))
	copy(keys.KID[:], bytes.Repeat([]byte{2}, 32))
	c, err := NewCodec(keys, testUser, 1)
	if err != nil {
		f.Fatal(err)
	}
	good, err := c.Seal(Item{Type: TypeSetting, LocalID: "theme", Data: json.RawMessage(`{"key":"theme","value":"dark"}`), UpdatedAt: testStamp, DeviceID: testDevice}, 0)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(good.ID, int64(1), 1, []byte(good.Ciphertext), []byte(good.Nonce), false)
	f.Add("", int64(0), 0, []byte{}, []byte{}, true)
	f.Fuzz(func(t *testing.T, id string, version int64, epoch int, ct, nonce []byte, deleted bool) {
		o, err := c.Open(api.Record{ID: id, Version: version, Epoch: epoch, Ciphertext: ct, Nonce: nonce, Deleted: deleted})
		if err == nil && (o.ID != id || o.Version != version || c.ID(o.Type, o.LocalID) != id) {
			t.Fatalf("accepted a record that does not match: %+v", o)
		}
	})
}
