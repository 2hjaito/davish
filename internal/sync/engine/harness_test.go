package engine

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	stdsync "sync"
	"testing"
	"time"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/fakeapi"
	"davish/internal/sync/link"
	"davish/internal/sync/records"
	"davish/internal/vault"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

type memRing struct {
	mu stdsync.Mutex
	m  map[string]string
}

func (r *memRing) Set(service, user, secret string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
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
	delete(r.m, service+"|"+user)
	return nil
}

// computer is one Davish installation signed in to the test account.
type computer struct {
	dir    string
	st     *store.Store
	set    *store.Settings
	sec    *store.Secrets
	remote link.Remote
	user   string
	device string
	keys   vault.Keys
	epoch  int // 0 is 1
}

func (c *computer) codec() (*records.Codec, error) {
	return records.NewCodec(c.keys, c.user, max(c.epoch, 1))
}

func (c *computer) save(t *testing.T, s store.Server) store.Server {
	t.Helper()
	s, err := c.st.Save(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (c *computer) server(t *testing.T, name, host string) store.Server {
	t.Helper()
	return c.save(t, store.Server{Name: name, Host: host, Port: 22, User: "deploy", Auth: store.AuthPassword})
}

func (c *computer) byName(t *testing.T) map[string]store.Server {
	t.Helper()
	list, err := c.st.Servers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.Server{}
	for _, s := range list {
		out[s.Name] = s
	}
	return out
}

func (c *computer) setting(t *testing.T, key string, v any) {
	t.Helper()
	all, err := c.set.All()
	if err != nil {
		t.Fatal(err)
	}
	obj := map[string]any{}
	_ = json.Unmarshal([]byte(all["settings"]), &obj)
	obj[key] = v
	b, _ := json.Marshal(obj)
	if err := c.set.Set("settings", string(b)); err != nil {
		t.Fatal(err)
	}
}

func (c *computer) settingOf(t *testing.T, key string) any {
	t.Helper()
	all, err := c.set.All()
	if err != nil {
		t.Fatal(err)
	}
	obj := map[string]any{}
	_ = json.Unmarshal([]byte(all["settings"]), &obj)
	return obj[key]
}

type tokenRemote struct {
	c     *api.Client
	token string
}

func (r tokenRemote) Pull(ctx context.Context, cursor string) (api.PullPage, error) {
	return r.c.Pull(ctx, r.token, cursor)
}

func (r tokenRemote) ServerNow() (time.Time, bool) { return r.c.ServerNow() }

func (r tokenRemote) Push(ctx context.Context, in api.Push) ([]api.PushResult, error) {
	return r.c.Push(ctx, r.token, in)
}

func (r tokenRemote) SetSystems(ctx context.Context, systems []string) error {
	return r.c.SetSystems(ctx, r.token, systems)
}

// account is one account; join signs a new computer in. srv is set for the
// fake API, nil against a real one.
type account struct {
	srv    *fakeapi.Server
	keys   vault.Keys
	signIn func(t *testing.T, name string) (remote link.Remote, user, device string)
}

func newAccount(t *testing.T) *account {
	t.Helper()
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	keys, err := vault.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	userID := srv.AddUser("a@example.com")
	enrolled := false
	return &account{srv: srv, keys: keys, signIn: func(t *testing.T, name string) (link.Remote, string, string) {
		t.Helper()
		ctx := context.Background()
		c, err := api.New(srv.URL, api.Options{UserAgent: "Davish/test"})
		if err != nil {
			t.Fatal(err)
		}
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
		if !enrolled {
			putEnvelopes(t, c, tok.AccessToken)
			enrolled = true
		}
		return tokenRemote{c, tok.AccessToken}, tok.User.ID, tok.DeviceID
	}}
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

// putEnvelopes gives the account an epoch, as turning sync on does (S3).
func putEnvelopes(t *testing.T, c *api.Client, token string) {
	t.Helper()
	pass := &api.Envelope{Kind: "passphrase", Epoch: 1, Nonce: randomBytes(api.NonceLen), Wrapped: randomBytes(80),
		KDF: &api.KDF{Alg: "argon2id", Salt: randomBytes(16), T: 3, M: 65536, P: 4}}
	rec := &api.Envelope{Kind: "recovery", Epoch: 1, Nonce: randomBytes(api.NonceLen), Wrapped: randomBytes(80)}
	if _, err := c.PutKeys(context.Background(), token, api.PutKeys{Epoch: 1, Passphrase: pass, Recovery: rec}); err != nil {
		t.Fatal(err)
	}
}

func (a *account) join(t *testing.T, name string) *computer {
	t.Helper()
	remote, user, device := a.signIn(t, name)
	dir := filepath.Join(t.TempDir(), "davish")
	sec := store.NewSecrets(&memRing{m: map[string]string{}})
	return &computer{
		dir: dir, st: store.New(dir, sec), set: store.NewSettings(dir, discard), sec: sec,
		remote: remote, user: user, device: device, keys: a.keys,
	}
}

// link links the computer with the account (S5), keeping both sides of
// every pair.
func (c *computer) link(t *testing.T) {
	t.Helper()
	codec, err := c.codec()
	if err != nil {
		t.Fatal(err)
	}
	defer codec.Close()
	l := &link.Linker{Dir: c.dir, Store: c.st, Settings: c.set, Secrets: c.sec, Remote: c.remote,
		Codec: codec, Account: c.user, Email: "a@example.com", Device: c.device, Log: discard}
	ctx := context.Background()
	p, err := l.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	joins := map[string]bool{}
	for _, pr := range p.Pairs {
		joins[pr.Here.LocalID] = false
	}
	if _, err := l.Merge(ctx, p.Fingerprint, joins, false); err != nil {
		t.Fatal(err)
	}
}

func (c *computer) engine(remote link.Remote) *Engine {
	if remote == nil {
		remote = c.remote
	}
	return New(Config{Dir: c.dir, Store: c.st, Settings: c.set, Remote: remote, Codec: c.codec,
		Account: c.user, Device: c.device, Log: discard})
}

func cycle(t *testing.T, e *Engine) {
	t.Helper()
	if err := e.Cycle(context.Background()); err != nil {
		t.Fatalf("cycle: %v", err)
	}
}
