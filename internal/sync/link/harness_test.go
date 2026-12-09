package link

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	stdsync "sync"
	"testing"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/fakeapi"
	"davish/internal/sync/records"
	"davish/internal/vault"
)

// memRing is an in-memory keychain. failSet makes Set fail for one account
// name, as a locked keychain would.
type memRing struct {
	mu      stdsync.Mutex
	m       map[string]string
	failSet string
}

func (r *memRing) Set(service, user, secret string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if user == r.failSet {
		return os.ErrPermission
	}
	r.m[service+"|"+user] = secret
	return nil
}

func (r *memRing) Get(service, user string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.m[service+"|"+user]
	if !ok {
		return "", store.ErrNoSecret
	}
	return v, nil
}

func (r *memRing) Delete(service, user string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.m[service+"|"+user]; !ok {
		return store.ErrNoSecret
	}
	delete(r.m, service+"|"+user)
	return nil
}

func (r *memRing) snapshot() map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.m)
}

// computer is one Davish installation: a data folder and a keychain.
type computer struct {
	dir  string
	st   *store.Store
	set  *store.Settings
	sec  *store.Secrets
	ring *memRing
}

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func newComputer(t *testing.T) *computer {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "davish")
	ring := &memRing{m: map[string]string{}}
	sec := store.NewSecrets(ring)
	return &computer{dir: dir, st: store.New(dir, sec), set: store.NewSettings(dir, discard), sec: sec, ring: ring}
}

func (c *computer) server(t *testing.T, name, host, user string, port int) store.Server {
	t.Helper()
	s, err := c.st.Save(context.Background(), store.Server{Name: name, Host: host, Port: port, User: user, Auth: store.AuthPassword})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (c *computer) password(t *testing.T, id, pw string) {
	t.Helper()
	if err := c.sec.Set(id, store.SecretPassword, pw); err != nil {
		t.Fatal(err)
	}
}

func (c *computer) setting(t *testing.T, key string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.set.Set(key, string(b)); err != nil {
		t.Fatal(err)
	}
}

func (c *computer) servers(t *testing.T) []store.Server {
	t.Helper()
	s, err := c.st.Servers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (c *computer) byName(t *testing.T) map[string]store.Server {
	t.Helper()
	out := map[string]store.Server{}
	for _, s := range c.servers(t) {
		if _, dup := out[s.Name]; dup {
			t.Fatalf("two servers named %q", s.Name)
		}
		out[s.Name] = s
	}
	return out
}

func (c *computer) all(t *testing.T) map[string]string {
	t.Helper()
	a, err := c.set.All()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (c *computer) secret(t *testing.T, id string) string {
	t.Helper()
	v, err := c.sec.Get(id, store.SecretPassword)
	if err != nil {
		return ""
	}
	return v
}

// files is every file of the data folder with its content.
func (c *computer) files(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(c.dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}

// device is a computer signed in to an account.
type device struct {
	remote Remote
	user   string
	email  string
	device string
	codec  *records.Codec
}

// tokenRemote serves an api.Client with a fixed token as a Remote.
type tokenRemote struct {
	c     *api.Client
	token string
}

func (r tokenRemote) Pull(ctx context.Context, cursor string) (api.PullPage, error) {
	return r.c.Pull(ctx, r.token, cursor)
}

func (r tokenRemote) Push(ctx context.Context, in api.Push) ([]api.PushResult, error) {
	return r.c.Push(ctx, r.token, in)
}

// account is one davish.app account and a way to sign a computer in.
type account struct {
	keys vault.Keys
	sign func(t *testing.T, name string) device
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// putEnvelopes stores key envelopes, as turning sync on does (S3), so the
// account has an epoch. The server cannot read them; their content does not
// matter here.
func putEnvelopes(t *testing.T, c *api.Client, token string) {
	t.Helper()
	pass := &api.Envelope{
		Kind: "passphrase", Epoch: 1, Nonce: randomBytes(t, api.NonceLen), Wrapped: randomBytes(t, 80),
		KDF: &api.KDF{Alg: "argon2id", Salt: randomBytes(t, 16), T: 3, M: 65536, P: 4},
	}
	rec := &api.Envelope{Kind: "recovery", Epoch: 1, Nonce: randomBytes(t, api.NonceLen), Wrapped: randomBytes(t, 80)}
	if _, err := c.PutKeys(context.Background(), token, api.PutKeys{Epoch: 1, Passphrase: pass, Recovery: rec}); err != nil {
		t.Fatal(err)
	}
}

func newCodec(t *testing.T, keys vault.Keys, user string) *records.Codec {
	t.Helper()
	c, err := records.NewCodec(keys, user, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

// fakeAccount is an account on an in-memory davish-api.
func fakeAccount(t *testing.T, srv *fakeapi.Server, email string) account {
	t.Helper()
	userID := srv.AddUser(email)
	keys, err := vault.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	enveloped := false
	return account{keys: keys, sign: func(t *testing.T, name string) device {
		t.Helper()
		c, err := api.New(srv.URL, api.Options{UserAgent: "Davish/test"})
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		code, err := c.DeviceCode(ctx, api.DeviceInfo{Name: name, OS: "darwin", AppVersion: "1.17.0"})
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
		if !enveloped {
			putEnvelopes(t, c, tok.AccessToken)
			enveloped = true
		}
		return device{remote: tokenRemote{c, tok.AccessToken}, user: tok.User.ID, email: email,
			device: tok.DeviceID, codec: newCodec(t, keys, tok.User.ID)}
	}}
}

var testNow = time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)

func linker(c *computer, d device) *Linker {
	return &Linker{
		Dir: c.dir, Store: c.st, Settings: c.set, Secrets: c.sec,
		Remote: d.remote, Codec: d.codec, Account: d.user, Email: d.email, Device: d.device,
		Now: func() time.Time { return testNow }, Log: discard,
	}
}

// accountItems is what the account holds, opened, by type/localId; a
// tombstone is marked "deleted".
func accountItems(t *testing.T, d device) map[string]string {
	t.Helper()
	out := map[string]string{}
	cursor := ""
	for {
		page, err := d.remote.Pull(context.Background(), cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Records {
			o, err := d.codec.Open(r)
			if err != nil {
				t.Fatalf("account record %s does not open: %v", r.ID, err)
			}
			v := string(o.Data)
			if o.Deleted {
				v = "deleted"
			}
			out[o.Type+"/"+o.LocalID] = v
		}
		cursor = page.Cursor
		if !page.More {
			return out
		}
	}
}

func keysOf(m map[string]string) []string {
	k := slices.Collect(maps.Keys(m))
	sort.Strings(k)
	return k
}

// mergeAll previews and merges, joining every pair when join is true.
func mergeAll(t *testing.T, l *Linker, join bool) (Preview, Result) {
	t.Helper()
	ctx := context.Background()
	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ans := map[string]bool{}
	for _, pr := range p.Pairs {
		ans[pr.Here.LocalID] = join
	}
	res, err := l.Merge(ctx, p.Fingerprint, ans, p.PreviousAccount != "")
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	return p, res
}

// mustItem is a setting record sealed by codec, ready to push.
func mustItem(t *testing.T, codec *records.Codec) api.PushItem {
	t.Helper()
	it := records.Item{Type: records.TypeSetting, LocalID: "theme", Data: json.RawMessage(`{"key":"theme","value":"dark"}`),
		UpdatedAt: "2026-12-01T00:00:00Z", DeviceID: "dev-1"}
	p, err := codec.Seal(it, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func apiPush(t *testing.T, items ...api.PushItem) api.Push {
	t.Helper()
	id, err := newOpID()
	if err != nil {
		t.Fatal(err)
	}
	return api.Push{OpID: id, Epoch: 1, Records: items}
}
