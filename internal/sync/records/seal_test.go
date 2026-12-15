package records

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/vault"
)

const (
	testUser   = "6a1f0c2e-1b2d-4e3f-8a9b-0c1d2e3f4a5b"
	testDevice = "2c9e7b1a-3d4f-4a5b-9c8d-7e6f5a4b3c2d"
	testStamp  = "2026-12-09T08:30:00Z"
)

func testKeys(t *testing.T) vault.Keys {
	t.Helper()
	k, err := vault.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testCodec(t *testing.T, keys vault.Keys, user string, epoch int) *Codec {
	t.Helper()
	c, err := NewCodec(keys, user, epoch)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func testServer() store.Server {
	return store.Server{
		ID: "0123456789abcdef", Name: "web-1", Host: "203.0.113.7", Port: 2222, User: "deploy",
		Auth: store.AuthKey, KeyPath: "~/.ssh/id_ed25519", Color: "#ff8800", Tag: "prod", Group: "Web",
		ProxyCommand: "cloudflared access ssh --hostname %h",
		UpdatedAt:    testStamp, Version: 4,
	}
}

// stamped is it with the fields the engine fills in.
func stamped(it Item) Item {
	it.UpdatedAt, it.DeviceID = testStamp, testDevice
	return it
}

func serverItem(t *testing.T) Item {
	t.Helper()
	it, err := FromServer(testServer())
	if err != nil {
		t.Fatal(err)
	}
	return stamped(it)
}

func settingItem() Item {
	return stamped(Item{Type: TypeSetting, LocalID: "theme", Data: json.RawMessage(`{"key":"theme","value":"dark"}`)})
}

func snippetItem() Item {
	return stamped(Item{Type: TypeSnippet, LocalID: "k3j9x2m1lq8z0w", Data: json.RawMessage(
		`{"id":"k3j9x2m1lq8z0w","name":"Tail nginx","command":"tail -f /var/log/nginx/access.log","serverID":"0123456789abcdef","tags":["nginx"],"alias":"ngx"}`)})
}

// asRecord is what the server hands back for a pushed item.
func asRecord(p api.PushItem) api.Record {
	return api.Record{
		ID: p.ID, Version: p.BaseVersion + 1, Epoch: p.Epoch,
		Ciphertext: bytes.Clone(p.Ciphertext), Nonce: bytes.Clone(p.Nonce), Deleted: p.Deleted,
	}
}

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-8[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestIDIsAStableUUIDv8(t *testing.T) {
	keys := testKeys(t)
	other := testKeys(t)
	id := ID(keys.KID[:], TypeSetting, "theme")
	if !uuidShape.MatchString(id) {
		t.Fatalf("id %q is not a lower-case UUIDv8", id)
	}
	if ID(keys.KID[:], TypeSetting, "theme") != id {
		t.Fatal("the same item gave two ids")
	}
	for name, got := range map[string]string{
		"another type":    ID(keys.KID[:], TypeServer, "theme"),
		"another item":    ID(keys.KID[:], TypeSetting, "dockSize"),
		"another account": ID(other.KID[:], TypeSetting, "theme"),
		// The separator keeps "a"+"b:c" apart from "a:b"+"c".
		"shifted boundary": ID(keys.KID[:], "settin", "g\x00theme"),
	} {
		if got == id {
			t.Errorf("%s gave the same id", name)
		}
	}
	// The VK is not part of the id: a re-key keeps every id.
	rekeyed := keys
	rekeyed.VK[0] ^= 1
	if testCodec(t, rekeyed, testUser, 2).ID(TypeSetting, "theme") != id {
		t.Fatal("a new VK changed the id")
	}
}

func TestRoundTripEveryType(t *testing.T) {
	c := testCodec(t, testKeys(t), testUser, 1)
	for _, it := range []Item{serverItem(t), settingItem(), snippetItem()} {
		p, err := c.Seal(it, 0)
		if err != nil {
			t.Fatalf("%s: %v", it.Type, err)
		}
		if !uuidShape.MatchString(p.ID) || p.BaseVersion != 0 || p.Epoch != 1 || p.Deleted {
			t.Fatalf("%s: push item %+v", it.Type, p)
		}
		got, err := c.Open(asRecord(p))
		if err != nil {
			t.Fatalf("%s: open: %v", it.Type, err)
		}
		if got.ID != p.ID || got.Version != 1 || got.LocalID != it.LocalID || got.UpdatedAt != testStamp || got.DeviceID != testDevice {
			t.Fatalf("%s: opened %+v", it.Type, got.Item)
		}
		switch it.Type {
		case TypeServer:
			want := testServer()
			want.Version = 0
			if got.Server != want {
				t.Fatalf("server = %+v\nwant     %+v", got.Server, want)
			}
		case TypeSetting:
			if got.Setting.Key != "theme" || string(got.Setting.Value) != `"dark"` {
				t.Fatalf("setting = %+v", got.Setting)
			}
		case TypeSnippet:
			s := got.Snippet
			if s.Name != "Tail nginx" || s.ServerID != "0123456789abcdef" || s.Alias != "ngx" || len(s.Tags) != 1 {
				t.Fatalf("snippet = %+v", s)
			}
		}
	}
}

func TestTombstoneRoundTrip(t *testing.T) {
	c := testCodec(t, testKeys(t), testUser, 1)
	p, err := c.Seal(stamped(Item{Type: TypeServer, LocalID: "0123456789abcdef", Deleted: true}), 3)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Deleted {
		t.Fatal("the push item of a tombstone is not deleted")
	}
	got, err := c.Open(asRecord(p))
	if err != nil || !got.Deleted || got.LocalID != "0123456789abcdef" {
		t.Fatalf("tombstone = %+v, %v", got, err)
	}
	// A tombstone carries no data.
	if _, err := c.Seal(stamped(Item{Type: TypeServer, LocalID: "0123456789abcdef", Deleted: true, Data: json.RawMessage(`{}`)}), 3); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tombstone with data: %v", err)
	}
}

// Moving a ciphertext anywhere it was not sealed for makes it fail to open.
func TestRecordIsBoundToItsPlace(t *testing.T) {
	keys := testKeys(t)
	c := testCodec(t, keys, testUser, 1)
	p, err := c.Seal(serverItem(t), 2)
	if err != nil {
		t.Fatal(err)
	}
	good := asRecord(p)
	if _, err := c.Open(good); err != nil {
		t.Fatal(err)
	}
	otherID := c.ID(TypeServer, "fedcba9876543210")
	cases := map[string]struct {
		codec *Codec
		edit  func(*api.Record)
		want  error
	}{
		"another id":        {c, func(r *api.Record) { r.ID = otherID }, ErrOpen},
		"an older version":  {c, func(r *api.Record) { r.Version = 2 }, ErrOpen},
		"a newer version":   {c, func(r *api.Record) { r.Version = 4 }, ErrOpen},
		"version zero":      {c, func(r *api.Record) { r.Version = 0 }, ErrOpen},
		"another epoch":     {c, func(r *api.Record) { r.Epoch = 2 }, ErrOpen},
		"flipped bit":       {c, func(r *api.Record) { r.Ciphertext[5] ^= 1 }, ErrOpen},
		"another nonce":     {c, func(r *api.Record) { r.Nonce[0] ^= 1 }, ErrOpen},
		"short nonce":       {c, func(r *api.Record) { r.Nonce = r.Nonce[:12] }, ErrOpen},
		"cut ciphertext":    {c, func(r *api.Record) { r.Ciphertext = r.Ciphertext[:len(r.Ciphertext)-1] }, ErrOpen},
		"marked deleted":    {c, func(r *api.Record) { r.Deleted = true }, ErrInvalid},
		"another user":      {testCodec(t, keys, "7b2f0c2e-1b2d-4e3f-8a9b-0c1d2e3f4a5b", 1), func(*api.Record) {}, ErrOpen},
		"another account":   {testCodec(t, testKeys(t), testUser, 1), func(*api.Record) {}, ErrOpen},
		"the next epoch":    {testCodec(t, keys, testUser, 2), func(r *api.Record) { r.Epoch = 2 }, ErrOpen},
		"oversized payload": {c, func(r *api.Record) { r.Ciphertext = make([]byte, api.MaxRecordBytes+1) }, ErrTooLarge},
	}
	for name, tc := range cases {
		r := asRecord(p)
		tc.edit(&r)
		if _, err := tc.codec.Open(r); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

// A ciphertext sealed for the right id but holding another item is caught by
// recomputing the id from the content (spec 5.5).
func TestContentMustMatchItsID(t *testing.T) {
	c := testCodec(t, testKeys(t), testUser, 1)
	plain, _ := json.Marshal(settingItem())
	padded, _ := pad(plain)
	nonce := bytes.Repeat([]byte{7}, nonceLen)
	wrongID := c.ID(TypeSetting, "dockSize")
	ct, err := c.seal(padded, nonce, wrongID, 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Open(api.Record{ID: wrongID, Version: 1, Epoch: 1, Ciphertext: ct, Nonce: nonce})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

// What a newer client might send, sealed with the right key, is still
// checked: an unknown type is skipped, and bad padding or JSON is refused.
func TestSealedButUnacceptable(t *testing.T) {
	c := testCodec(t, testKeys(t), testUser, 1)
	open := func(plain []byte, localType, localID string, padIt bool) error {
		body := plain
		if padIt {
			var err error
			if body, err = pad(plain); err != nil {
				t.Fatal(err)
			}
		}
		nonce := bytes.Repeat([]byte{9}, nonceLen)
		id := c.ID(localType, localID)
		ct, err := c.seal(body, nonce, id, 1)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Open(api.Record{ID: id, Version: 1, Epoch: 1, Ciphertext: ct, Nonce: nonce})
		return err
	}
	note := []byte(`{"type":"note","localId":"n1","data":{"text":"hi"},"updatedAt":"` + testStamp + `","deviceId":"` + testDevice + `"}`)
	if err := open(note, "note", "n1", true); !errors.Is(err, ErrUnknownType) {
		t.Errorf("unknown type: %v", err)
	}
	theme, _ := json.Marshal(settingItem())
	if err := open(theme, TypeSetting, "theme", false); !errors.Is(err, ErrInvalid) {
		t.Errorf("no padding: %v", err)
	}
	if err := open(append(bytes.Clone(theme), make([]byte, 1023-len(theme))...), TypeSetting, "theme", false); !errors.Is(err, ErrInvalid) {
		t.Errorf("zero padding without its marker: %v", err)
	}
	if err := open([]byte(`not json`), TypeSetting, "theme", true); !errors.Is(err, ErrInvalid) {
		t.Errorf("not JSON: %v", err)
	}
}

func TestPaddingBuckets(t *testing.T) {
	for _, tc := range []struct{ plain, want int }{
		{0, 1 << 10}, {1023, 1 << 10}, {1024, 2 << 10}, {3000, 4 << 10},
		{40 << 10, 64 << 10}, {64 << 10, maxPlain}, {maxPlain - 1, maxPlain},
	} {
		p, err := pad(make([]byte, tc.plain))
		if err != nil {
			t.Fatalf("pad(%d): %v", tc.plain, err)
		}
		if len(p) != tc.want {
			t.Errorf("pad(%d) = %d bytes, want %d", tc.plain, len(p), tc.want)
		}
	}
	if _, err := pad(make([]byte, maxPlain)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("over the limit: %v", err)
	}
	// Two settings of very different length look the same to the server.
	c := testCodec(t, testKeys(t), testUser, 1)
	short, _ := c.Seal(settingItem(), 0)
	long := stamped(Item{Type: TypeSetting, LocalID: "terminalFont", Data: json.RawMessage(`{"key":"terminalFont","value":"` + strings.Repeat("x", 500) + `"}`)})
	pl, err := c.Seal(long, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(short.Ciphertext) != len(pl.Ciphertext) {
		t.Fatalf("sizes differ: %d and %d", len(short.Ciphertext), len(pl.Ciphertext))
	}
}

func TestNoncesAreFresh(t *testing.T) {
	c := testCodec(t, testKeys(t), testUser, 1)
	seen := map[string]bool{}
	for range 50 {
		p, err := c.Seal(settingItem(), 0)
		if err != nil {
			t.Fatal(err)
		}
		if seen[string(p.Nonce)] {
			t.Fatal("a nonce came twice")
		}
		seen[string(p.Nonce)] = true
	}
}

func TestCodecRefusesBadParameters(t *testing.T) {
	k := testKeys(t)
	for name, tc := range map[string]struct {
		user  string
		epoch int
	}{"no user": {"", 1}, "epoch 0": {testUser, 0}, "long user": {strings.Repeat("a", 65), 1}} {
		if _, err := NewCodec(k, tc.user, tc.epoch); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c := testCodec(t, k, testUser, 1)
	if _, err := c.Seal(settingItem(), -1); !errors.Is(err, ErrInvalid) {
		t.Errorf("negative base version: %v", err)
	}
}

// A re-key seals every record again for the next epoch: what it holds, its
// stamps included, comes out the same, even a type this version does not
// know; the old epoch's key cannot open it, and a record from elsewhere is
// refused.
func TestResealForTheNextEpoch(t *testing.T) {
	keys := testKeys(t)
	old := testCodec(t, keys, testUser, 1)
	next := testKeys(t)
	next.KID = keys.KID
	to := testCodec(t, next, testUser, 2)

	it := snippetItem()
	sealed, err := old.Seal(it, 3)
	if err != nil {
		t.Fatal(err)
	}
	rec := asRecord(sealed)
	re, err := old.Reseal(rec, to)
	if err != nil {
		t.Fatal(err)
	}
	if re.ID != rec.ID || re.BaseVersion != rec.Version || re.Epoch != 2 || re.Deleted {
		t.Fatalf("resealed = %+v", re)
	}
	o, err := to.Open(asRecord(re))
	if err != nil {
		t.Fatal(err)
	}
	if o.Type != it.Type || o.LocalID != it.LocalID || string(o.Data) != string(it.Data) || o.UpdatedAt != it.UpdatedAt || o.DeviceID != it.DeviceID {
		t.Fatalf("opened %+v, want %+v", o.Item, it)
	}
	if _, err := old.Open(asRecord(re)); err == nil {
		t.Fatal("the old epoch's key opened a resealed record")
	}

	// A tombstone stays one.
	del := it
	del.Deleted, del.Data = true, nil
	sealedDel, err := old.Seal(del, 4)
	if err != nil {
		t.Fatal(err)
	}
	reDel, err := old.Reseal(asRecord(sealedDel), to)
	if err != nil || !reDel.Deleted {
		t.Fatalf("tombstone: %+v, %v", reDel, err)
	}

	// A type a newer Davish wrote survives byte for byte.
	note := []byte(`{"type":"note","localId":"n1","data":{"text":"hi"},"updatedAt":"` + testStamp + `","deviceId":"` + testDevice + `"}`)
	padded, _ := pad(note)
	nonce := bytes.Repeat([]byte{5}, nonceLen)
	id := old.ID("note", "n1")
	ct, err := old.seal(padded, nonce, id, 1)
	if err != nil {
		t.Fatal(err)
	}
	reNote, err := old.Reseal(api.Record{ID: id, Version: 1, Epoch: 1, Ciphertext: ct, Nonce: nonce}, to)
	if err != nil {
		t.Fatal(err)
	}
	aead, _ := chacha20poly1305.NewX(to.krec)
	got, err := aead.Open(nil, reNote.Nonce, reNote.Ciphertext, recordAAD(testUser, id, 2, 2))
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := unpad(got); string(plain) != string(note) {
		t.Fatalf("note came out as %s", plain)
	}

	// Refused: another K_id, a skipped epoch, another user, a wrong id.
	otherKID := testCodec(t, testKeys(t), testUser, 2)
	skip := testCodec(t, next, testUser, 3)
	otherUser := testCodec(t, next, "7b2e1d3f-2c3e-4f5a-9b0c-1d2e3f4a5b6c", 2)
	for name, target := range map[string]*Codec{"another K_id": otherKID, "a skipped epoch": skip, "another user": otherUser} {
		if _, err := old.Reseal(rec, target); err == nil {
			t.Errorf("%s: resealed", name)
		}
	}
	moved := rec
	moved.ID = old.ID(TypeSetting, "theme")
	if _, err := old.Reseal(moved, to); err == nil {
		t.Error("a record under another id was resealed")
	}
}
