package api_test

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"davish/internal/sync/api"
	"davish/internal/sync/fakeapi"
)

func newClient(t *testing.T, srv *fakeapi.Server) *api.Client {
	t.Helper()
	c, err := api.New(srv.URL, api.Options{UserAgent: "Davish/test"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// signIn runs the device flow for a new account and returns its tokens.
func signIn(t *testing.T, srv *fakeapi.Server, c *api.Client, email string) (api.Tokens, string) {
	t.Helper()
	ctx := context.Background()
	userID := srv.AddUser(email)
	code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: "Test Mac", OS: "darwin", AppVersion: "1.17.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Approve(code.UserCode, userID); err != nil {
		t.Fatal(err)
	}
	tok, err := c.DeviceToken(ctx, code.DeviceCode)
	if err != nil {
		t.Fatal(err)
	}
	return tok, userID
}

func random(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func envelopes(t *testing.T, epoch int) (*api.Envelope, *api.Envelope) {
	t.Helper()
	pass := &api.Envelope{
		Kind: "passphrase", Epoch: epoch, Nonce: random(t, api.NonceLen), Wrapped: random(t, 80),
		KDF: &api.KDF{Alg: "argon2id", Salt: random(t, 16), T: 3, M: 65536, P: 4},
	}
	rec := &api.Envelope{Kind: "recovery", Epoch: epoch, Nonce: random(t, api.NonceLen), Wrapped: random(t, 80)}
	if epoch > 1 {
		// The same proof in both, as the server requires.
		pass.Rotation = random(t, 32)
		rec.Rotation = pass.Rotation
	}
	return pass, rec
}

func item(t *testing.T, id string, base int64, epoch int) api.PushItem {
	t.Helper()
	return api.PushItem{ID: id, BaseVersion: base, Epoch: epoch, Ciphertext: random(t, 64), Nonce: random(t, api.NonceLen)}
}

const (
	idA  = "0d1f6c2a-6b1e-8c3d-9e4f-0a1b2c3d4e5f"
	idB  = "1d1f6c2a-6b1e-8c3d-9e4f-0a1b2c3d4e5f"
	opID = "2d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f"
)

// noLeak fails when an error carries the server's own words.
func noLeak(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), fakeapi.ServerMessage) {
		t.Fatalf("error shows the server's message: %v", err)
	}
}

func wantCode(t *testing.T, err, want error) {
	t.Helper()
	noLeak(t, err)
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestHealthAndVersion(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	if err := c.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	v, err := c.Version(context.Background())
	if err != nil || v.CurrentAPI != 1 || v.MinClient != "0.0.0" {
		t.Fatalf("version = %+v, %v", v, err)
	}
}

func TestDeviceFlow(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	userID := srv.AddUser("a@example.com")

	code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: "Test Mac", OS: "darwin", AppVersion: "1.17.0"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.DeviceToken(ctx, code.DeviceCode)
	wantCode(t, err, api.ErrAuthorizationPending)

	srv.SetSlowDown(true)
	_, err = c.DeviceToken(ctx, code.DeviceCode)
	wantCode(t, err, api.ErrSlowDown)
	srv.SetSlowDown(false)

	if err := srv.Approve(code.UserCode, userID); err != nil {
		t.Fatal(err)
	}
	tok, err := c.DeviceToken(ctx, code.DeviceCode)
	if err != nil {
		t.Fatal(err)
	}
	if tok.User.ID != userID || !api.ValidID(tok.DeviceID) {
		t.Fatalf("tokens = %+v", tok)
	}
	// The code is spent once it gave tokens.
	_, err = c.DeviceToken(ctx, code.DeviceCode)
	wantCode(t, err, api.ErrExpired)
}

func TestDeviceFlowDeniedAndExpired(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	info := api.DeviceInfo{Name: "Test Mac", OS: "darwin", AppVersion: "1.17.0"}

	denied, err := c.DeviceCode(ctx, info)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Deny(denied.UserCode); err != nil {
		t.Fatal(err)
	}
	_, err = c.DeviceToken(ctx, denied.DeviceCode)
	wantCode(t, err, api.ErrDenied)

	expired, err := c.DeviceCode(ctx, info)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Expire(expired.UserCode); err != nil {
		t.Fatal(err)
	}
	_, err = c.DeviceToken(ctx, expired.DeviceCode)
	wantCode(t, err, api.ErrExpired)
}

func TestDeviceDescriptionRefusedBeforeSending(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	before := srv.Hits()
	for _, info := range []api.DeviceInfo{
		{Name: "", OS: "darwin", AppVersion: "1"},
		{Name: "line\nbreak", OS: "darwin", AppVersion: "1"},
		{Name: strings.Repeat("x", 300), OS: "darwin", AppVersion: "1"},
	} {
		if _, err := c.DeviceCode(context.Background(), info); err == nil {
			t.Fatalf("accepted %+v", info)
		}
	}
	if srv.Hits() != before {
		t.Fatal("an invalid description reached the server")
	}
}

func TestRefreshRotatesAndReuseRevokes(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	first, _ := signIn(t, srv, c, "a@example.com")

	second, err := c.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if second.RefreshToken == first.RefreshToken || second.DeviceID != first.DeviceID {
		t.Fatal("refresh did not rotate the token")
	}
	// The spent token again: a copy exists somewhere, so the device is out.
	_, err = c.Refresh(ctx, first.RefreshToken)
	wantCode(t, err, api.ErrDeviceRevoked)
	// Every token it holds now says so: the device must sign in again.
	_, err = c.Refresh(ctx, second.RefreshToken)
	wantCode(t, err, api.ErrDeviceRevoked)
	_, err = c.Account(ctx, second.AccessToken)
	wantCode(t, err, api.ErrDeviceRevoked)
	if !api.IsAuth(err) {
		t.Fatal("a revoked device is an auth error")
	}
}

func TestAccountDevicesAndRevoke(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	tok, userID := signIn(t, srv, c, "a@example.com")

	acc, err := c.Account(ctx, tok.AccessToken)
	if err != nil || acc.ID != userID || acc.Email != "a@example.com" {
		t.Fatalf("account = %+v, %v", acc, err)
	}

	// A second device of the same account.
	code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: "Laptop", OS: "linux", AppVersion: "1.17.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Approve(code.UserCode, userID); err != nil {
		t.Fatal(err)
	}
	other, err := c.DeviceToken(ctx, code.DeviceCode)
	if err != nil {
		t.Fatal(err)
	}

	list, err := c.Devices(ctx, tok.AccessToken)
	if err != nil || len(list) != 2 {
		t.Fatalf("devices = %+v, %v", list, err)
	}
	for _, d := range list {
		if d.Current != (d.ID == tok.DeviceID) {
			t.Fatalf("current flag wrong on %+v", d)
		}
	}

	if err := c.RevokeDevice(ctx, tok.AccessToken, other.DeviceID); err != nil {
		t.Fatal(err)
	}
	_, err = c.Keys(ctx, other.AccessToken)
	wantCode(t, err, api.ErrDeviceRevoked)

	err = c.RevokeDevice(ctx, tok.AccessToken, "9d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f")
	wantCode(t, err, api.ErrNotFound)

	_, err = c.Account(ctx, "not-a-real-token-but-long-enough")
	wantCode(t, err, api.ErrInvalidToken)
	_, err = c.Account(ctx, "")
	wantCode(t, err, api.ErrUnauthorized)
}

func TestKeys(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	tok, _ := signIn(t, srv, c, "a@example.com")
	at := tok.AccessToken

	_, err := c.Keys(ctx, at)
	wantCode(t, err, api.ErrNoKeys)

	pass, rec := envelopes(t, 1)
	k, err := c.PutKeys(ctx, at, api.PutKeys{ExpectedVersion: 0, Epoch: 1, Passphrase: pass, Recovery: rec})
	if err != nil || k.Version != 1 || k.Epoch != 1 {
		t.Fatalf("first keys = %+v, %v", k, err)
	}
	// Setting up again must never overwrite keys that exist.
	_, err = c.PutKeys(ctx, at, api.PutKeys{ExpectedVersion: 0, Epoch: 1, Passphrase: pass, Recovery: rec})
	wantCode(t, err, api.ErrConflict)

	got, err := c.Keys(ctx, at)
	if err != nil || string(got.Passphrase.Wrapped) != string(pass.Wrapped) || got.Passphrase.KDF.T != 3 {
		t.Fatalf("keys = %+v, %v", got, err)
	}

	// A passphrase change: compare-and-swap on the version.
	newPass, _ := envelopes(t, 1)
	k, err = c.PutKeys(ctx, at, api.PutKeys{ExpectedVersion: 1, Epoch: 1, Passphrase: newPass})
	if err != nil || k.Version != 2 {
		t.Fatalf("change = %+v, %v", k, err)
	}
	_, err = c.PutKeys(ctx, at, api.PutKeys{ExpectedVersion: 1, Epoch: 1, Passphrase: newPass})
	wantCode(t, err, api.ErrConflict)

	before := srv.Hits()
	for _, bad := range []api.PutKeys{
		{ExpectedVersion: 0, Epoch: 1, Passphrase: pass},                                    // the first keys come as a pair
		{ExpectedVersion: 0, Epoch: 2, Passphrase: pass, Recovery: rec},                     // and at epoch 1
		{ExpectedVersion: 2, Epoch: 1},                                                      // nothing to put
		{ExpectedVersion: 2, Epoch: 1, Passphrase: rec},                                     // wrong kind
		{ExpectedVersion: 2, Epoch: 1, Recovery: &api.Envelope{Kind: "recovery", Epoch: 1}}, // no nonce
	} {
		if _, err := c.PutKeys(ctx, at, bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if srv.Hits() != before {
		t.Fatal("an invalid PutKeys reached the server")
	}
}

func setUp(t *testing.T, srv *fakeapi.Server, c *api.Client) string {
	t.Helper()
	tok, _ := signIn(t, srv, c, "a@example.com")
	pass, rec := envelopes(t, 1)
	if _, err := c.PutKeys(context.Background(), tok.AccessToken, api.PutKeys{Epoch: 1, Passphrase: pass, Recovery: rec}); err != nil {
		t.Fatal(err)
	}
	return tok.AccessToken
}

func TestPushPullConflictAndReplay(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	at := setUp(t, srv, c)

	push := api.Push{OpID: opID, Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 1), item(t, idB, 0, 1)}}
	res, err := c.Push(ctx, at, push)
	if err != nil || len(res) != 2 || res[0].Status != api.PushOK || res[0].Version != 1 {
		t.Fatalf("push = %+v, %v", res, err)
	}
	// The same op_id and body: the stored answer, nothing applied twice.
	again, err := c.Push(ctx, at, push)
	if err != nil || again[1].Version != 1 {
		t.Fatalf("replay = %+v, %v", again, err)
	}
	// The same op_id with another body is refused.
	other := push
	other.Records = []api.PushItem{item(t, idA, 0, 1)}
	_, err = c.Push(ctx, at, other)
	wantCode(t, err, api.ErrOpIDReused)

	page, err := c.Pull(ctx, at, "")
	if err != nil || len(page.Records) != 2 || page.More || page.Epoch != 1 {
		t.Fatalf("pull = %+v, %v", page, err)
	}
	if string(page.Records[0].Ciphertext) != string(push.Records[0].Ciphertext) {
		t.Fatal("pull returned other bytes than were pushed")
	}
	next, err := c.Pull(ctx, at, page.Cursor)
	if err != nil || len(next.Records) != 0 {
		t.Fatalf("pull after cursor = %+v, %v", next, err)
	}

	// Editing from an old version conflicts and keeps nothing.
	res, err = c.Push(ctx, at, api.Push{OpID: "3d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f", Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 1)}})
	if err != nil || res[0].Status != api.PushConflict || res[0].Version != 1 {
		t.Fatalf("conflict = %+v, %v", res, err)
	}
	if page, _ := c.Pull(ctx, at, next.Cursor); len(page.Records) != 0 {
		t.Fatal("a conflicting push was applied")
	}

	_, err = c.Push(ctx, at, api.Push{OpID: "4d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f", Epoch: 2, Records: []api.PushItem{item(t, idA, 1, 2)}})
	wantCode(t, err, api.ErrStaleEpoch)

	srv.ExpireCursors(true)
	_, err = c.Pull(ctx, at, next.Cursor)
	wantCode(t, err, api.ErrCursorExpired)
}

func TestPushNeedsKeysAndVerifiedEmail(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	tok, userID := signIn(t, srv, c, "a@example.com")
	push := api.Push{OpID: opID, Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 1)}}

	_, err := c.Push(ctx, tok.AccessToken, push)
	wantCode(t, err, api.ErrNoKeys)

	srv.SetVerified(userID, false)
	_, err = c.Push(ctx, tok.AccessToken, push)
	wantCode(t, err, api.ErrEmailNotVerified)
}

func TestPushRefusedBeforeSending(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	at := setUp(t, srv, c)

	many := make([]api.PushItem, api.MaxPushRecords+1)
	for i := range many {
		many[i] = item(t, idA, 0, 1)
	}
	short := item(t, idA, 0, 1)
	short.Nonce = short.Nonce[:12]
	big := item(t, idA, 0, 1)
	big.Ciphertext = make([]byte, api.MaxRecordBytes+1)
	upper := item(t, strings.ToUpper(idA), 0, 1)

	before := srv.Hits()
	for name, p := range map[string]api.Push{
		"empty":         {OpID: opID, Epoch: 1},
		"too many":      {OpID: opID, Epoch: 1, Records: many},
		"twice":         {OpID: opID, Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 1), item(t, idA, 0, 1)}},
		"short nonce":   {OpID: opID, Epoch: 1, Records: []api.PushItem{short}},
		"too large":     {OpID: opID, Epoch: 1, Records: []api.PushItem{big}},
		"upper case id": {OpID: opID, Epoch: 1, Records: []api.PushItem{upper}},
		"epoch differs": {OpID: opID, Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 2)}},
		"bad op id":     {OpID: "x", Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 1)}},
	} {
		if _, err := c.Push(context.Background(), at, p); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	if srv.Hits() != before {
		t.Fatal("an invalid push reached the server")
	}
}

func TestRekey(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	at := setUp(t, srv, c)
	if _, err := c.Push(ctx, at, api.Push{OpID: opID, Epoch: 1, Records: []api.PushItem{item(t, idA, 0, 1), item(t, idB, 0, 1)}}); err != nil {
		t.Fatal(err)
	}
	pass, rec := envelopes(t, 2)

	_, err := c.Rekey(ctx, at, api.Rekey{ExpectedVersion: 1, Epoch: 2, Passphrase: *pass, Recovery: *rec,
		Records: []api.PushItem{item(t, idA, 1, 2)}})
	wantCode(t, err, api.ErrRekeyIncomplete)

	k, err := c.Rekey(ctx, at, api.Rekey{ExpectedVersion: 1, Epoch: 2, Passphrase: *pass, Recovery: *rec,
		Records: []api.PushItem{item(t, idA, 1, 2), item(t, idB, 1, 2)}})
	if err != nil || k.Epoch != 2 || k.Version != 2 || string(k.Passphrase.Rotation) != string(pass.Rotation) {
		t.Fatalf("rekey = %+v, %v", k, err)
	}
	page, err := c.Pull(ctx, at, "")
	if err != nil || page.Epoch != 2 {
		t.Fatalf("pull = %+v, %v", page, err)
	}
	for _, r := range page.Records {
		if r.Epoch != 2 || r.Version != 2 {
			t.Fatalf("record not re-keyed: %+v", r)
		}
	}
}

func TestRekeyEmptyAccount(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	at := setUp(t, srv, c)
	pass, rec := envelopes(t, 2)
	// No records at all: the request must still say "records": [] to be a re-key.
	k, err := c.Rekey(context.Background(), at, api.Rekey{ExpectedVersion: 1, Epoch: 2, Passphrase: *pass, Recovery: *rec})
	if err != nil || k.Epoch != 2 {
		t.Fatalf("rekey = %+v, %v", k, err)
	}
}

func TestHistory(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	c := newClient(t, srv)
	ctx := context.Background()
	at := setUp(t, srv, c)
	first := item(t, idA, 0, 1)
	second := item(t, idA, 1, 1)
	if _, err := c.Push(ctx, at, api.Push{OpID: opID, Epoch: 1, Records: []api.PushItem{first}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Push(ctx, at, api.Push{OpID: "3d1f6c2a-6b1e-4c3d-9e4f-0a1b2c3d4e5f", Epoch: 1, Records: []api.PushItem{second}}); err != nil {
		t.Fatal(err)
	}
	vs, err := c.History(ctx, at, idA)
	if err != nil || len(vs) != 2 || vs[0].Version != 2 || string(vs[1].Ciphertext) != string(first.Ciphertext) {
		t.Fatalf("history = %+v, %v", vs, err)
	}
	_, err = c.History(ctx, at, idB)
	wantCode(t, err, api.ErrNotFound)
}

func TestRateLimited(t *testing.T) {
	srv := fakeapi.New()
	defer srv.Close()
	srv.Limit("/v1/health", 7)
	err := newClient(t, srv).Health(context.Background())
	wantCode(t, err, api.ErrRateLimited)
	var e *api.Error
	if !errors.As(err, &e) || e.RetryAfter != 7*time.Second || e.Status != 429 {
		t.Fatalf("error = %#v", err)
	}
}

func TestServerNowFollowsTheDateHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", "Wed, 09 Dec 2026 10:00:00 GMT")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()
	c, err := api.New(srv.URL, api.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.ServerNow(); ok {
		t.Fatal("a server time before any answer")
	}
	if err := c.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	now, ok := c.ServerNow()
	want := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	if !ok || now.Before(want) || now.After(want.Add(5*time.Second)) {
		t.Fatalf("ServerNow = %v, %v", now, ok)
	}
}
