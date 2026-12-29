package api

import (
	"encoding/base64"
	"encoding/json"
	"time"
)

// B64 is binary data that travels as base64url without padding (spec 12).
type B64 []byte

// MarshalJSON writes the bytes as unpadded base64url.
func (b B64) MarshalJSON() ([]byte, error) {
	return json.Marshal(base64.RawURLEncoding.EncodeToString(b))
}

// UnmarshalJSON reads unpadded base64url; anything else is an error.
func (b *B64) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	out, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	*b = out
	return nil
}

// VersionInfo is GET /v1/version.
type VersionInfo struct {
	CurrentAPI int    `json:"current_api"`
	MinClient  string `json:"min_client"`
	Build      string `json:"build"`
}

// DeviceInfo is how this installation describes itself when it asks to sign
// in. The website shows it to the person who confirms.
type DeviceInfo struct {
	Name       string `json:"device_name"`
	OS         string `json:"os"`
	AppVersion string `json:"app_version"`
}

// DeviceCode is the answer to POST /v1/auth/device/code (spec 4.3).
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// User is the account a token belongs to.
type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

// Tokens are a device's credentials (spec 4.3, 4.4). The refresh token rotates
// on every use.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	DeviceID     string `json:"device_id"`
	User         User   `json:"user"`
}

// Account is the part of GET /v1/account the app uses.
type Account struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	// AvatarURL is the account's picture: an uploaded one, or the GitHub or
	// Google one, or "". Client.Account keeps it only on a host the API
	// serves pictures from (AvatarURLAllowed).
	AvatarURL string `json:"avatar_url"`
	// AvatarUpload says whether the server takes uploaded pictures at all.
	AvatarUpload bool `json:"avatar_upload"`
}

// AvatarTicket is one signed upload of the account's picture: the file goes
// to URL as multipart form data with every field of Fields.
type AvatarTicket struct {
	URL    string            `json:"url"`
	Fields map[string]string `json:"fields"`
}

// Device is one entry of GET /v1/devices.
type Device struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	OS         string     `json:"os"`
	AppVersion string     `json:"app_version"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Current    bool       `json:"current"`
}

// KDF is the Argon2id setting of a passphrase envelope.
type KDF struct {
	Alg  string `json:"alg"`
	Salt B64    `json:"salt"`
	T    int    `json:"t"`
	M    int    `json:"m"`
	P    int    `json:"p"`
}

// Envelope is the vault key sealed under a key the server never holds (spec
// 5.2). The transport only checks its shape; opening it is the crypto layer's.
type Envelope struct {
	Kind    string `json:"kind"`
	Epoch   int    `json:"epoch"`
	KDF     *KDF   `json:"kdf,omitempty"`
	Nonce   B64    `json:"nonce"`
	Wrapped B64    `json:"wrapped"`
	// Rotation proves a re-key (spec 5.7). Only an envelope past epoch 1 has
	// it, and it is left out otherwise because the server refuses fields it
	// does not know.
	Rotation B64 `json:"rotation,omitempty"`
}

// Keys is GET /v1/keys and the answer to PUT /v1/keys.
type Keys struct {
	Epoch      int      `json:"epoch"`
	Version    int64    `json:"version"`
	Passphrase Envelope `json:"passphrase"`
	Recovery   Envelope `json:"recovery"`
}

// PutKeys replaces envelopes without changing the epoch (spec 6.1, 6.3).
// ExpectedVersion 0 sets up sync and then both envelopes are needed at epoch 1.
type PutKeys struct {
	ExpectedVersion int64     `json:"expected_version"`
	Epoch           int       `json:"epoch"`
	Passphrase      *Envelope `json:"passphrase,omitempty"`
	Recovery        *Envelope `json:"recovery,omitempty"`
}

// Rekey moves the account to a new epoch with every record sealed again,
// applied by the server in one transaction (spec 6.4).
type Rekey struct {
	ExpectedVersion int64      `json:"expected_version"`
	Epoch           int        `json:"epoch"`
	Passphrase      Envelope   `json:"passphrase"`
	Recovery        Envelope   `json:"recovery"`
	Records         []PushItem `json:"records"`
}

// PushItem is one record in a push or a re-key (spec 8.3).
type PushItem struct {
	ID          string `json:"id"`
	BaseVersion int64  `json:"base_version"`
	Epoch       int    `json:"epoch"`
	Ciphertext  B64    `json:"ciphertext"`
	Nonce       B64    `json:"nonce"`
	Deleted     bool   `json:"deleted"`
}

// Push is the body of POST /v1/sync/push. OpID makes a retry harmless.
type Push struct {
	OpID    string     `json:"op_id"`
	Epoch   int        `json:"epoch"`
	Records []PushItem `json:"records"`
}

// PushResult is the server's answer for one pushed record.
type PushResult struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
	Seq     int64  `json:"seq,omitempty"`
}

// The statuses a pushed record can get.
const (
	PushOK       = "ok"
	PushConflict = "conflict"
)

// Record is a record as the server holds it.
type Record struct {
	ID         string    `json:"id"`
	Version    int64     `json:"version"`
	Epoch      int       `json:"epoch"`
	Ciphertext B64       `json:"ciphertext"`
	Nonce      B64       `json:"nonce"`
	Deleted    bool      `json:"deleted"`
	Seq        int64     `json:"seq,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// PullPage is one page of GET /v1/sync/pull (spec 8.2).
type PullPage struct {
	Records []Record `json:"records"`
	Cursor  string   `json:"cursor"`
	More    bool     `json:"more"`
	Epoch   int      `json:"epoch"`
}
