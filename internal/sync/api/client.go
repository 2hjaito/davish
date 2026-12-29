// Package api talks to davish-api over HTTPS: the routes a device uses
// (device flow, keys, sync, devices). It checks the shape and size of every
// answer and turns refusals into *Error values with a stable code. It knows
// nothing about keys or records beyond their wire form.
package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Read limits per kind of answer.
const (
	maxSmallBody = 256 << 10
	maxErrorBody = 16 << 10
	// A pull page of DefaultPull records at the largest size, base64 and JSON
	// around it.
	maxPullBody    = DefaultPull*(MaxRecordBytes*4/3+512) + 4<<10
	maxHistoryBody = maxHistory*(MaxRecordBytes*4/3+512) + 4<<10
	defaultTimeout = 30 * time.Second
)

// Client is safe for concurrent use.
type Client struct {
	base      *url.URL
	hc        *http.Client
	userAgent string

	// clock is the server's Date header as last seen, with this computer's
	// time then, so a client can tell the server's time now (spec 8.4).
	clockMu   sync.Mutex
	serverAt  time.Time
	observeAt time.Time
}

// ServerNow is the server's time now, from the Date header of its last
// answer and the time passed since here; ok is false before any answer.
func (c *Client) ServerNow() (now time.Time, ok bool) {
	c.clockMu.Lock()
	defer c.clockMu.Unlock()
	if c.serverAt.IsZero() {
		return time.Time{}, false
	}
	return c.serverAt.Add(time.Since(c.observeAt)), true
}

func (c *Client) observe(resp *http.Response) {
	at, err := http.ParseTime(resp.Header.Get("Date"))
	if err != nil {
		return
	}
	c.clockMu.Lock()
	c.serverAt, c.observeAt = at, time.Now()
	c.clockMu.Unlock()
}

// Options tune a Client. The zero value is fine.
type Options struct {
	// HTTP replaces the default client (30 s timeout). Its redirect policy is
	// overridden: the client never follows a redirect, so a token is never
	// sent anywhere but the API.
	HTTP *http.Client
	// UserAgent names the app, such as "Davish/1.17.0 (darwin)".
	UserAgent string
}

// New returns a client for the API at base (see CheckBaseURL).
func New(base string, opts Options) (*Client, error) {
	u, err := CheckBaseURL(base)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{Timeout: defaultTimeout}
	if opts.HTTP != nil {
		c := *opts.HTTP
		hc = &c
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ua := opts.UserAgent
	if ua == "" {
		ua = "Davish"
	}
	return &Client{base: u, hc: hc, userAgent: ua}, nil
}

// call sends one request and decodes a 2xx JSON answer into out (which may be
// nil). token is the access token, or "" for the routes that need none.
func (c *Client) call(ctx context.Context, method, path string, query url.Values, token string, in, out any, limit int64) error {
	return c.callHeader(ctx, method, path, query, token, nil, in, out, limit)
}

// callHeader is call with extra request headers.
func (c *Client) callHeader(ctx context.Context, method, path string, query url.Values, token string, hdr http.Header, in, out any, limit int64) error {
	u := *c.base
	u.Path = path
	u.RawQuery = query.Encode()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("sync api: encode %s: %w", path, err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return fmt.Errorf("sync api: %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("sync api: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	c.observe(resp)

	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return ErrBadResponse
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return readError(resp)
	case out == nil || resp.StatusCode == http.StatusNoContent:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return fmt.Errorf("sync api: read %s: %w", path, err)
	}
	if int64(len(data)) > limit {
		return ErrResponseTooLarge
	}
	if err := json.Unmarshal(data, out); err != nil {
		return ErrBadResponse
	}
	return nil
}

// readError turns a refusal into *Error. Only the code is kept.
func readError(resp *http.Response) error {
	e := &Error{Status: resp.StatusCode}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil && codeShape.MatchString(body.Error.Code) {
		e.Code = body.Error.Code
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && s <= 24*3600 {
			e.RetryAfter = time.Duration(s) * time.Second
		}
	}
	return e
}

// Health checks that the API answers.
func (c *Client) Health(ctx context.Context) error {
	var out struct {
		Status string `json:"status"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/health", nil, "", nil, &out, maxSmallBody); err != nil {
		return err
	}
	if out.Status != "ok" {
		return ErrBadResponse
	}
	return nil
}

// Version tells which API this is and the oldest app it still serves.
func (c *Client) Version(ctx context.Context) (VersionInfo, error) {
	var out VersionInfo
	if err := c.call(ctx, http.MethodGet, "/v1/version", nil, "", nil, &out, maxSmallBody); err != nil {
		return VersionInfo{}, err
	}
	if out.CurrentAPI < 1 || len(out.MinClient) > maxShortField || len(out.Build) > 4*maxShortField {
		return VersionInfo{}, ErrBadResponse
	}
	return out, nil
}

// DeviceCode starts signing in this device (spec 4.3, step 1).
func (c *Client) DeviceCode(ctx context.Context, info DeviceInfo) (DeviceCode, error) {
	if !shortText(info.Name, maxDeviceName) || !shortText(info.OS, maxShortField) || !shortText(info.AppVersion, maxShortField) {
		return DeviceCode{}, fmt.Errorf("sync api: invalid device description")
	}
	var out DeviceCode
	if err := c.call(ctx, http.MethodPost, "/v1/auth/device/code", nil, "", info, &out, maxSmallBody); err != nil {
		return DeviceCode{}, err
	}
	if !out.valid() {
		return DeviceCode{}, ErrBadResponse
	}
	return out, nil
}

// DeviceToken is one poll for the tokens (step 3). Until the person confirms
// it returns ErrAuthorizationPending; ErrSlowDown asks for a longer interval.
func (c *Client) DeviceToken(ctx context.Context, deviceCode string) (Tokens, error) {
	if !tokenShape.MatchString(deviceCode) {
		return Tokens{}, fmt.Errorf("sync api: invalid device code")
	}
	return c.tokens(ctx, "/v1/auth/device/token", map[string]string{"device_code": deviceCode})
}

// Refresh trades the refresh token for a new pair. The old refresh token is
// dead afterwards; using it again revokes the device (spec 4.4).
func (c *Client) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	if !tokenShape.MatchString(refreshToken) {
		return Tokens{}, fmt.Errorf("sync api: invalid refresh token")
	}
	return c.tokens(ctx, "/v1/auth/refresh", map[string]string{"refresh_token": refreshToken})
}

func (c *Client) tokens(ctx context.Context, path string, in any) (Tokens, error) {
	var out Tokens
	if err := c.call(ctx, http.MethodPost, path, nil, "", in, &out, maxSmallBody); err != nil {
		return Tokens{}, err
	}
	if !out.valid() {
		return Tokens{}, ErrBadResponse
	}
	return out, nil
}

// Account reads the signed-in account.
func (c *Client) Account(ctx context.Context, token string) (Account, error) {
	var out Account
	if err := c.call(ctx, http.MethodGet, "/v1/account", nil, token, nil, &out, maxSmallBody); err != nil {
		return Account{}, err
	}
	if !out.valid() {
		return Account{}, ErrBadResponse
	}
	if !AvatarURLAllowed(out.AvatarURL) {
		out.AvatarURL = ""
	}
	return out, nil
}

// SetName changes the account's display name; "" removes it.
func (c *Client) SetName(ctx context.Context, token, name string) error {
	in := map[string]string{"name": name}
	return c.call(ctx, http.MethodPut, "/v1/account/profile", nil, token, in, nil, 0)
}

// AvatarTicket signs one upload of the account's picture.
func (c *Client) AvatarTicket(ctx context.Context, token string) (AvatarTicket, error) {
	var out AvatarTicket
	if err := c.call(ctx, http.MethodPost, "/v1/account/avatar/upload", nil, token, nil, &out, maxSmallBody); err != nil {
		return AvatarTicket{}, err
	}
	if !out.valid() {
		return AvatarTicket{}, ErrBadResponse
	}
	return out, nil
}

// ConfirmAvatar makes an uploaded picture the account's, from the version
// and signature the picture host answered the upload with.
func (c *Client) ConfirmAvatar(ctx context.Context, token string, version int64, signature string) error {
	in := map[string]any{"version": version, "signature": signature}
	return c.call(ctx, http.MethodPut, "/v1/account/avatar", nil, token, in, nil, 0)
}

// RemoveAvatar takes the account's picture away.
func (c *Client) RemoveAvatar(ctx context.Context, token string) error {
	return c.call(ctx, http.MethodDelete, "/v1/account/avatar", nil, token, nil, nil, 0)
}

// MaxAvatarBytes is the largest picture the app uploads or downloads.
const MaxAvatarBytes = 5 << 20

// UploadAvatar sends a picture to the host of a ticket, with no credentials
// of ours, and returns what ConfirmAvatar needs.
func (c *Client) UploadAvatar(ctx context.Context, t AvatarTicket, file []byte, contentType string) (int64, string, error) {
	if !t.valid() || len(file) == 0 || len(file) > MaxAvatarBytes {
		return 0, "", fmt.Errorf("sync api: invalid picture upload")
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	keys := make([]string, 0, len(t.Fields))
	for k := range t.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := w.WriteField(k, t.Fields[k]); err != nil {
			return 0, "", err
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="avatar"`)
	h.Set("Content-Type", contentType)
	part, err := w.CreatePart(h)
	if err != nil {
		return 0, "", err
	}
	if _, err := part.Write(file); err != nil {
		return 0, "", err
	}
	if err := w.Close(); err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, &body)
	if err != nil {
		return 0, "", fmt.Errorf("sync api: picture upload: %w", err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("sync api: picture upload: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
		return 0, "", &Error{Status: resp.StatusCode, Code: "upload_refused"}
	}
	var out struct {
		Version   int64  `json:"version"`
		Signature string `json:"signature"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSmallBody))
	if err != nil {
		return 0, "", fmt.Errorf("sync api: picture upload: %w", err)
	}
	if json.Unmarshal(data, &out) != nil || out.Version <= 0 || out.Signature == "" || len(out.Signature) > maxTicketField {
		return 0, "", ErrBadResponse
	}
	return out.Version, out.Signature, nil
}

// FetchAvatar downloads the picture at u, which must pass AvatarURLAllowed,
// with no credentials of ours. It returns the bytes and their image type.
func (c *Client) FetchAvatar(ctx context.Context, u string) ([]byte, string, error) {
	if !AvatarURLAllowed(u) {
		return nil, "", fmt.Errorf("sync api: picture address not allowed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", fmt.Errorf("sync api: picture: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("sync api: picture: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // read-only
	if resp.StatusCode != http.StatusOK {
		return nil, "", &Error{Status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxAvatarBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("sync api: picture: %w", err)
	}
	if len(data) > MaxAvatarBytes {
		return nil, "", ErrResponseTooLarge
	}
	kind := ImageType(data)
	if kind == "" {
		return nil, "", ErrBadResponse
	}
	return data, kind, nil
}

// ImageType is "image/png", "image/jpeg" or "image/webp" from the first
// bytes of data, or "" for anything else.
func ImageType(data []byte) string {
	switch t := http.DetectContentType(data); t {
	case "image/png", "image/jpeg", "image/webp":
		return t
	}
	return ""
}

// Devices lists the account's devices, revoked ones included.
func (c *Client) Devices(ctx context.Context, token string) ([]Device, error) {
	var out struct {
		Devices []Device `json:"devices"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/devices", nil, token, nil, &out, maxSmallBody); err != nil {
		return nil, err
	}
	if len(out.Devices) > maxDevices {
		return nil, ErrBadResponse
	}
	for _, d := range out.Devices {
		if !d.valid() {
			return nil, ErrBadResponse
		}
	}
	return out.Devices, nil
}

// RevokeDevice signs a device out; id may be this device's own.
func (c *Client) RevokeDevice(ctx context.Context, token, id string) error {
	if !ValidID(id) {
		return fmt.Errorf("sync api: invalid device id")
	}
	return c.call(ctx, http.MethodDelete, "/v1/devices/"+id, nil, token, nil, nil, 0)
}

// SetSystems replaces the kinds of system this device shows on the website;
// none takes them back. The server can read them (spec 7).
func (c *Client) SetSystems(ctx context.Context, token string, systems []string) error {
	if systems == nil {
		systems = []string{}
	}
	in := map[string][]string{"systems": systems}
	return c.call(ctx, http.MethodPut, "/v1/devices/current/systems", nil, token, in, nil, 0)
}

// Keys reads the envelopes. ErrNoKeys means sync was never set up.
func (c *Client) Keys(ctx context.Context, token string) (Keys, error) {
	var out Keys
	if err := c.call(ctx, http.MethodGet, "/v1/keys", nil, token, nil, &out, maxSmallBody); err != nil {
		return Keys{}, err
	}
	if !out.valid() {
		return Keys{}, ErrBadResponse
	}
	return out, nil
}

// PutKeys replaces envelopes with compare-and-swap on the version: ErrConflict
// means another device changed them first.
func (c *Client) PutKeys(ctx context.Context, token string, in PutKeys) (Keys, error) {
	switch {
	case in.Epoch < 1 || in.ExpectedVersion < 0 || (in.Passphrase == nil && in.Recovery == nil):
		return Keys{}, fmt.Errorf("sync keys: nothing to put")
	case in.ExpectedVersion == 0 && (in.Passphrase == nil || in.Recovery == nil || in.Epoch != 1):
		return Keys{}, fmt.Errorf("sync keys: the first keys are a pair at epoch 1")
	case in.Passphrase != nil && !in.Passphrase.valid("passphrase", in.Epoch),
		in.Recovery != nil && !in.Recovery.valid("recovery", in.Epoch):
		return Keys{}, fmt.Errorf("sync keys: invalid envelope")
	}
	return c.putKeys(ctx, token, in)
}

// Rekey moves the account to the next epoch with every record sealed again.
func (c *Client) Rekey(ctx context.Context, token string, in Rekey) (Keys, error) {
	if in.ExpectedVersion < 1 || in.Epoch < 2 ||
		!in.Passphrase.valid("passphrase", in.Epoch) || !in.Recovery.valid("recovery", in.Epoch) {
		return Keys{}, fmt.Errorf("sync rekey: invalid keys")
	}
	if in.Records == nil {
		in.Records = []PushItem{} // an empty account still re-keys; null would not
	}
	for _, it := range in.Records {
		if err := checkItem(it, in.Epoch); err != nil {
			return Keys{}, err
		}
	}
	return c.putKeys(ctx, token, in)
}

func (c *Client) putKeys(ctx context.Context, token string, in any) (Keys, error) {
	var out Keys
	if err := c.call(ctx, http.MethodPut, "/v1/keys", nil, token, in, &out, maxSmallBody); err != nil {
		return Keys{}, err
	}
	if !out.valid() {
		return Keys{}, ErrBadResponse
	}
	return out, nil
}

// Pull reads the records written after cursor ("" for all), at most
// DefaultPull. ErrCursorExpired asks for a full resync (spec 8.2).
func (c *Client) Pull(ctx context.Context, token, cursor string) (PullPage, error) {
	if len(cursor) > maxCursor || !cursorShape.MatchString(cursor) {
		return PullPage{}, fmt.Errorf("sync pull: invalid cursor")
	}
	q := url.Values{"limit": {strconv.Itoa(DefaultPull)}}
	if cursor != "" {
		q.Set("since", cursor)
	}
	var out PullPage
	if err := c.call(ctx, http.MethodGet, "/v1/sync/pull", q, token, nil, &out, maxPullBody); err != nil {
		return PullPage{}, err
	}
	if !out.valid(DefaultPull) {
		return PullPage{}, ErrBadResponse
	}
	return out, nil
}

// Push sends records written here. Each one is applied or refused on its own:
// a result per record, in the order sent.
func (c *Client) Push(ctx context.Context, token string, in Push) ([]PushResult, error) {
	if err := checkPush(in); err != nil {
		return nil, err
	}
	var out struct {
		Results []PushResult `json:"results"`
	}
	if err := c.call(ctx, http.MethodPost, "/v1/sync/push", nil, token, in, &out, maxSmallBody); err != nil {
		return nil, err
	}
	if !resultsMatch(in.Records, out.Results) {
		return nil, ErrBadResponse
	}
	return out.Results, nil
}

func checkPush(in Push) error {
	if !ValidID(in.OpID) || in.Epoch < 1 || len(in.Records) == 0 || len(in.Records) > MaxPushRecords {
		return fmt.Errorf("sync push: invalid push")
	}
	total := 0
	seen := make(map[string]bool, len(in.Records))
	for _, it := range in.Records {
		if err := checkItem(it, in.Epoch); err != nil {
			return err
		}
		if seen[it.ID] {
			return fmt.Errorf("sync push: record %q twice", it.ID)
		}
		seen[it.ID] = true
		total += len(it.Ciphertext)
	}
	if total > MaxPushBytes {
		return fmt.Errorf("sync push: %d bytes is over the limit", total)
	}
	return nil
}

// resultsMatch checks the answer names exactly the records sent, in order,
// each with a known status and a version that can be real.
func resultsMatch(sent []PushItem, got []PushResult) bool {
	if len(sent) != len(got) {
		return false
	}
	for i, r := range got {
		if r.ID != sent[i].ID || r.Version < 0 || r.Seq < 0 {
			return false
		}
		switch r.Status {
		case PushOK:
			if r.Version < 1 {
				return false
			}
		case PushConflict:
		default:
			return false
		}
	}
	return true
}

// History returns the kept versions of one record, newest first.
func (c *Client) History(ctx context.Context, token, id string) ([]Record, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("sync history: invalid record id")
	}
	var out struct {
		Versions []Record `json:"versions"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/records/"+id+"/history", nil, token, nil, &out, maxHistoryBody); err != nil {
		return nil, err
	}
	if len(out.Versions) > maxHistory {
		return nil, ErrBadResponse
	}
	for _, r := range out.Versions {
		if !r.valid() || r.ID != id {
			return nil, ErrBadResponse
		}
	}
	return out.Versions, nil
}

// IsAuth reports whether err means the device must sign in again.
func IsAuth(err error) bool {
	return errors.Is(err, ErrDeviceRevoked) || errors.Is(err, ErrInvalidToken) || errors.Is(err, ErrUnauthorized)
}

// AccessMessage is one sealed Davish Access message waiting for this account
// (GET /v1/access/messages). Body is the sealed bytes.
type AccessMessage struct {
	ID        string    `json:"id"`
	Sender    string    `json:"sender"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// SendAccess posts a sealed message to the account to.
func (c *Client) SendAccess(ctx context.Context, token, to string, body []byte) error {
	in := map[string]string{"to": to, "body": base64.RawURLEncoding.EncodeToString(body)}
	return c.call(ctx, http.MethodPost, "/v1/access/messages", nil, token, in, nil, maxErrorBody)
}

// AccessMessages lists the sealed messages waiting for this account.
func (c *Client) AccessMessages(ctx context.Context, token string) ([]AccessMessage, error) {
	var out struct {
		Messages []AccessMessage `json:"messages"`
	}
	if err := c.call(ctx, http.MethodGet, "/v1/access/messages", nil, token, nil, &out, 8<<20); err != nil {
		return nil, err
	}
	return out.Messages, nil
}

// DeleteAccess removes a message once read.
func (c *Client) DeleteAccess(ctx context.Context, token, id string) error {
	return c.call(ctx, http.MethodDelete, "/v1/access/messages/"+url.PathEscape(id), nil, token, nil, nil, maxErrorBody)
}

// The key handoff relay (ADR 0053): no account, every call after the first
// proves the transfer's secret in a header.

// KeyxSlot is a relay slot as read by the computer or the phone.
type KeyxSlot struct {
	Claim  []byte
	Second bool
	Sealed []byte
}

func keyxHeader(secret []byte) http.Header {
	return http.Header{"X-Keyx-Secret": {base64.RawURLEncoding.EncodeToString(secret)}}
}

func keyxPath(slot []byte) string {
	return "/v1/keyx/" + base64.RawURLEncoding.EncodeToString(slot)
}

// KeyxCreate makes a slot the relay knows by SHA-256 of the secret.
func (c *Client) KeyxCreate(ctx context.Context, slot, verifier []byte) error {
	in := map[string]string{"slot": base64.RawURLEncoding.EncodeToString(slot), "verifier": base64.RawURLEncoding.EncodeToString(verifier)}
	return c.call(ctx, http.MethodPost, "/v1/keyx", nil, "", in, nil, maxErrorBody)
}

// KeyxClaim sends the phone's one claim.
func (c *Client) KeyxClaim(ctx context.Context, slot, secret, claim []byte) error {
	in := map[string]string{"claim": base64.RawURLEncoding.EncodeToString(claim)}
	return c.callHeader(ctx, http.MethodPost, keyxPath(slot)+"/claim", nil, "", keyxHeader(secret), in, nil, maxErrorBody)
}

// KeyxRead reads the slot.
func (c *Client) KeyxRead(ctx context.Context, slot, secret []byte) (KeyxSlot, error) {
	var out struct {
		Claim  string `json:"claim"`
		Second bool   `json:"second"`
		Sealed string `json:"sealed"`
	}
	if err := c.callHeader(ctx, http.MethodGet, keyxPath(slot), nil, "", keyxHeader(secret), nil, &out, 64<<10); err != nil {
		return KeyxSlot{}, err
	}
	claim, err1 := base64.RawURLEncoding.DecodeString(out.Claim)
	sealed, err2 := base64.RawURLEncoding.DecodeString(out.Sealed)
	if err1 != nil || err2 != nil {
		return KeyxSlot{}, ErrBadResponse
	}
	return KeyxSlot{Claim: claim, Second: out.Second, Sealed: sealed}, nil
}

// KeyxPut puts the sealed key, once.
func (c *Client) KeyxPut(ctx context.Context, slot, secret, sealed []byte) error {
	in := map[string]string{"sealed": base64.RawURLEncoding.EncodeToString(sealed)}
	return c.callHeader(ctx, http.MethodPut, keyxPath(slot)+"/key", nil, "", keyxHeader(secret), in, nil, maxErrorBody)
}

// KeyxDelete ends the transfer on the relay.
func (c *Client) KeyxDelete(ctx context.Context, slot, secret []byte) error {
	return c.callHeader(ctx, http.MethodDelete, keyxPath(slot), nil, "", keyxHeader(secret), nil, nil, maxErrorBody)
}
