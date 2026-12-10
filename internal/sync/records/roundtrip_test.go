package records

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"davish/internal/sync/api"
	"davish/internal/sync/fakeapi"
)

// device is one computer signed in to the account.
type device struct {
	c     *api.Client
	token string
	codec *Codec
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func newOpID(t *testing.T) string {
	h := hex.EncodeToString(randomBytes(t, 16))
	return h[0:8] + "-" + h[8:12] + "-4" + h[13:16] + "-a" + h[17:20] + "-" + h[20:32]
}

// putEnvelopes stores key envelopes so the account has an epoch. Their
// content does not matter here: the server cannot read them anyway.
func putEnvelopes(t *testing.T, d device) {
	t.Helper()
	pass := &api.Envelope{
		Kind: "passphrase", Epoch: 1, Nonce: randomBytes(t, api.NonceLen), Wrapped: randomBytes(t, 80),
		KDF: &api.KDF{Alg: "argon2id", Salt: randomBytes(t, 16), T: 3, M: 65536, P: 4},
	}
	rec := &api.Envelope{Kind: "recovery", Epoch: 1, Nonce: randomBytes(t, api.NonceLen), Wrapped: randomBytes(t, 80)}
	if _, err := d.c.PutKeys(context.Background(), d.token, api.PutKeys{Epoch: 1, Passphrase: pass, Recovery: rec}); err != nil {
		t.Fatal(err)
	}
}

func pullAll(t *testing.T, d device, cursor string) ([]api.Record, string) {
	t.Helper()
	var out []api.Record
	for {
		page, err := d.c.Pull(context.Background(), d.token, cursor)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, page.Records...)
		cursor = page.Cursor
		if !page.More {
			return out, cursor
		}
	}
}

func push(t *testing.T, d device, items ...api.PushItem) []api.PushResult {
	t.Helper()
	res, err := d.c.Push(context.Background(), d.token, api.Push{OpID: newOpID(t), Epoch: 1, Records: items})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Status != api.PushOK {
			t.Fatalf("push %s: %s", r.ID, r.Status)
		}
	}
	return res
}

// exchange runs the S4 acceptance on two computers of one account: one sends
// every kind of record, the other reads them back exactly, an edit and a
// delete travel the other way, and nothing readable reaches the server.
func exchange(t *testing.T, a, b device) {
	t.Helper()
	putEnvelopes(t, a)

	all := appSettings(t)
	srv, err := FromServer(testServer())
	if err != nil {
		t.Fatal(err)
	}
	snippets, _ := FromSnippets(all)
	local := append(append([]Item{srv}, FromSettings(all)...), snippets...)
	var batch []api.PushItem
	for _, it := range local {
		p, err := a.codec.Seal(stamped(it), 0)
		if err != nil {
			t.Fatalf("seal %s %s: %v", it.Type, it.LocalID, err)
		}
		batch = append(batch, p)
	}
	push(t, a, batch...)

	got, cursor := pullAll(t, b, "")
	if len(got) != len(local) {
		t.Fatalf("pulled %d records, pushed %d", len(got), len(local))
	}
	opened := map[string]Opened{}
	for _, r := range got {
		// Nothing readable is on the server: not the host, not a setting
		// name or value, not a command.
		for _, word := range []string{"203.0.113.7", "deploy", "theme", "dark", "journalctl", "server", "setting"} {
			if bytes.Contains(r.Ciphertext, []byte(word)) {
				t.Fatalf("record %s holds %q in the clear", r.ID, word)
			}
		}
		o, err := b.codec.Open(r)
		if err != nil {
			t.Fatalf("open %s: %v", r.ID, err)
		}
		opened[o.Type+"/"+o.LocalID] = o
	}
	want := testServer()
	want.Version = 0
	if s := opened[TypeServer+"/0123456789abcdef"].Server; s != want {
		t.Fatalf("server on the other computer = %+v", s)
	}
	if v := opened[TypeSetting+"/theme"].Setting.Value; string(v) != `"dark"` {
		t.Fatalf("theme on the other computer = %s", v)
	}
	if s := opened[TypeSnippet+"/c3"].Snippet; s.Command != "journalctl -f" || s.Alias != "jf" {
		t.Fatalf("snippet on the other computer = %+v", s)
	}

	// The other computer edits a setting and deletes a command.
	theme := opened[TypeSetting+"/theme"]
	edit := stamped(Item{Type: TypeSetting, LocalID: "theme", Data: []byte(`{"key":"theme","value":"light"}`)})
	pe, err := b.codec.Seal(edit, theme.Version)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := b.codec.Seal(stamped(Item{Type: TypeSnippet, LocalID: "a1", Deleted: true}), opened[TypeSnippet+"/a1"].Version)
	if err != nil {
		t.Fatal(err)
	}
	push(t, b, pe, gone)

	back, _ := pullAll(t, a, cursor)
	if len(back) != 2 {
		t.Fatalf("pulled %d changes, want 2", len(back))
	}
	for _, r := range back {
		o, err := a.codec.Open(r)
		if err != nil {
			t.Fatalf("open change %s: %v", r.ID, err)
		}
		switch o.Type + "/" + o.LocalID {
		case TypeSetting + "/theme":
			if o.Version != 2 || string(o.Setting.Value) != `"light"` {
				t.Fatalf("edited theme = v%d %s", o.Version, o.Setting.Value)
			}
		case TypeSnippet + "/a1":
			if !o.Deleted || o.Version != 2 {
				t.Fatalf("deleted command = %+v", o)
			}
		default:
			t.Fatalf("unexpected change %s/%s", o.Type, o.LocalID)
		}
	}

	// A computer of another account sees nothing it can open.
	stranger := testCodec(t, testKeys(t), a.codec.userID, 1)
	for _, r := range got {
		if _, err := stranger.Open(r); err == nil {
			t.Fatal("another key opened a record")
		}
	}
}

func TestExchangeThroughFakeAPI(t *testing.T) {
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	userID := srv.AddUser("a@example.com")
	keys := testKeys(t)
	sign := func(name string) device {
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
		return device{c: c, token: tok.AccessToken, codec: testCodec(t, keys, tok.User.ID, 1)}
	}
	exchange(t, sign("Mac"), sign("Linux"))
}
