package records

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"

	"davish/internal/sync/api"
	"davish/internal/vault"
)

// Sealing (spec 5.3):
//
//	ciphertext = XChaCha20-Poly1305(K_rec(epoch), nonce, pad(plaintext), AAD)
//	AAD        = "davish/record/v1" ‖ lp(user_id) ‖ lp(record_id) ‖ u64(version) ‖ u32(epoch)
//
// lp is a 2-byte big-endian length then the bytes, as in the key envelopes.
// version is the version the ciphertext is stored under, which the server
// sets to base_version + 1, so an old ciphertext moved to a newer version,
// another id or another account does not open.
//
// pad appends 0x80 and then zero bytes up to the next size bucket (1, 2, 4,
// … 64 KiB, then the largest record the server takes), so the server learns
// roughly how big a record is, not its exact length (spec 11). JSON never
// contains a raw 0x80 at its end or a NUL byte, so unpadding is exact.

const (
	recordLabel = "davish/record/v1"
	nonceLen    = chacha20poly1305.NonceSizeX
	minBucket   = 1 << 10
	// maxPlain is the most a padded plaintext can be: the server's limit on
	// a ciphertext, less the tag.
	maxPlain = api.MaxRecordBytes - chacha20poly1305.Overhead
	maxField = 64
)

// Codec seals and opens the records of one account at one epoch. It holds
// K_rec and K_id; Close clears them.
type Codec struct {
	userID string
	epoch  int
	krec   []byte
	kid    []byte
}

// NewCodec makes the codec for userID at epoch from the vault keys.
func NewCodec(keys vault.Keys, userID string, epoch int) (*Codec, error) {
	if userID == "" || len(userID) > maxField || epoch < 1 || epoch > vault.MaxEpoch {
		return nil, fmt.Errorf("records: bad codec parameters")
	}
	krec, err := vault.RecordKey(keys.VK, epoch)
	if err != nil {
		return nil, err
	}
	return &Codec{userID: userID, epoch: epoch, krec: krec, kid: bytes.Clone(keys.KID[:])}, nil
}

// Close clears the keys the codec holds.
func (c *Codec) Close() {
	clear(c.krec)
	clear(c.kid)
}

// Epoch is the epoch the codec seals for.
func (c *Codec) Epoch() int { return c.epoch }

// ID is the record id of a local item in this account.
func (c *Codec) ID(typ, localID string) string { return ID(c.kid, typ, localID) }

// Seal checks it as a receiving device would, then seals it as the next
// version after baseVersion (0 for a record the server does not have yet).
// A record that would be refused on arrival is never sent.
func (c *Codec) Seal(it Item, baseVersion int64) (api.PushItem, error) {
	if baseVersion < 0 {
		return api.PushItem{}, ErrInvalid
	}
	if _, err := Check(it); err != nil {
		return api.PushItem{}, err
	}
	plain, err := json.Marshal(it)
	if err != nil {
		return api.PushItem{}, fmt.Errorf("records: encode: %w", err)
	}
	padded, err := pad(plain)
	if err != nil {
		return api.PushItem{}, err
	}
	defer clear(padded)
	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return api.PushItem{}, fmt.Errorf("records: nonce: %w", err)
	}
	id := c.ID(it.Type, it.LocalID)
	ct, err := c.seal(padded, nonce, id, baseVersion+1)
	if err != nil {
		return api.PushItem{}, err
	}
	return api.PushItem{
		ID: id, BaseVersion: baseVersion, Epoch: c.epoch,
		Ciphertext: ct, Nonce: nonce, Deleted: it.Deleted,
	}, nil
}

func (c *Codec) seal(padded, nonce []byte, id string, version int64) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(c.krec)
	if err != nil {
		return nil, fmt.Errorf("records: cipher: %w", err)
	}
	return aead.Seal(nil, nonce, padded, recordAAD(c.userID, id, version, c.epoch)), nil
}

// Open decrypts a record from the server and checks it (spec 9). It returns
// the item and what it describes, or an error that means "skip it": a record
// that does not open, belongs to another epoch, has an id that does not
// match its content, or holds something not acceptable.
func (c *Codec) Open(r api.Record) (Opened, error) {
	if r.Epoch != c.epoch || r.Version < 1 || len(r.Nonce) != nonceLen {
		return Opened{}, ErrOpen
	}
	if len(r.Ciphertext) > api.MaxRecordBytes {
		return Opened{}, ErrTooLarge
	}
	aead, err := chacha20poly1305.NewX(c.krec)
	if err != nil {
		return Opened{}, ErrOpen
	}
	padded, err := aead.Open(nil, r.Nonce, r.Ciphertext, recordAAD(c.userID, r.ID, r.Version, r.Epoch))
	if err != nil {
		return Opened{}, ErrOpen
	}
	plain, ok := unpad(padded)
	if !ok {
		return Opened{}, ErrInvalid
	}
	var it Item
	if err := json.Unmarshal(plain, &it); err != nil {
		return Opened{}, ErrInvalid
	}
	// The id is recomputed from what the record says it is: a record
	// sealed for one local item cannot be served as another.
	if c.ID(it.Type, it.LocalID) != r.ID || it.Deleted != r.Deleted {
		return Opened{}, ErrInvalid
	}
	o, err := Check(it)
	if err != nil {
		return Opened{}, err
	}
	o.ID, o.Version = r.ID, r.Version
	return o, nil
}

func recordAAD(userID, id string, version int64, epoch int) []byte {
	b := []byte(recordLabel)
	b = lp(b, []byte(userID))
	b = lp(b, []byte(id))
	b = binary.BigEndian.AppendUint64(b, uint64(version))  //nolint:gosec // checked >= 1
	return binary.BigEndian.AppendUint32(b, uint32(epoch)) //nolint:gosec // checked >= 1
}

func lp(b, v []byte) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(v))) //nolint:gosec // every field is bounded well under 64 KiB
	return append(b, v...)
}

// bucket is the padded size for n bytes of plaintext and its marker.
func bucket(n int) int {
	size := minBucket
	for size < n && size < maxPlain {
		size *= 2
	}
	return min(size, maxPlain)
}

func pad(plain []byte) ([]byte, error) {
	n := len(plain) + 1
	if n > maxPlain {
		return nil, ErrTooLarge
	}
	out := make([]byte, bucket(n))
	copy(out, plain)
	out[len(plain)] = 0x80
	return out, nil
}

func unpad(b []byte) ([]byte, bool) {
	if len(b) != bucket(len(b)) {
		return nil, false
	}
	i := len(b) - 1
	for i >= 0 && b[i] == 0 {
		i--
	}
	if i < 0 || b[i] != 0x80 || bytes.IndexByte(b[:i], 0) >= 0 {
		return nil, false
	}
	return b[:i], true
}

// Reseal opens r with c and seals the same bytes for to, the codec of the
// next epoch, as the version after r's (a re-key, spec 6.4). Nothing in the
// record is checked beyond what makes it this account's: a type this
// version of Davish does not know, written by a newer one, survives the
// re-key unchanged.
func (c *Codec) Reseal(r api.Record, to *Codec) (api.PushItem, error) {
	if r.Epoch != c.epoch || r.Version < 1 || len(r.Nonce) != nonceLen || to.epoch != c.epoch+1 || !bytes.Equal(to.kid, c.kid) || to.userID != c.userID {
		return api.PushItem{}, ErrOpen
	}
	if len(r.Ciphertext) > api.MaxRecordBytes {
		return api.PushItem{}, ErrTooLarge
	}
	aead, err := chacha20poly1305.NewX(c.krec)
	if err != nil {
		return api.PushItem{}, ErrOpen
	}
	padded, err := aead.Open(nil, r.Nonce, r.Ciphertext, recordAAD(c.userID, r.ID, r.Version, r.Epoch))
	if err != nil {
		return api.PushItem{}, ErrOpen
	}
	defer clear(padded)
	plain, ok := unpad(padded)
	if !ok {
		return api.PushItem{}, ErrInvalid
	}
	var head struct {
		Type    string `json:"type"`
		LocalID string `json:"localId"`
		Deleted bool   `json:"deleted"`
	}
	if json.Unmarshal(plain, &head) != nil || c.ID(head.Type, head.LocalID) != r.ID || head.Deleted != r.Deleted {
		return api.PushItem{}, ErrInvalid
	}
	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return api.PushItem{}, fmt.Errorf("records: nonce: %w", err)
	}
	ct, err := to.seal(padded, nonce, r.ID, r.Version+1)
	if err != nil {
		return api.PushItem{}, err
	}
	return api.PushItem{
		ID: r.ID, BaseVersion: r.Version, Epoch: to.epoch,
		Ciphertext: ct, Nonce: nonce, Deleted: r.Deleted,
	}, nil
}
