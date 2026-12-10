package link

import (
	"context"
	"errors"
	"strings"
	"testing"

	"davish/internal/store"
	"davish/internal/sync/api"
	"davish/internal/sync/fakeapi"
)

var errCrash = errors.New("crash")

// crashPoints are every place the saga can stop between two writes.
var crashPoints = []string{"confirmed", "backed_up", "secrets", "settings", "servers", "written", "sent", "pushed"}

// crashed is computer B stopped at one point of a merge with the account of
// computer A, as after a crash.
type crashed struct {
	b                *computer
	d                device
	webA, webB, mail store.Server
	acc              account
}

func crashAt(t *testing.T, point string) crashed {
	t.Helper()
	srv := fakeapi.New()
	t.Cleanup(srv.Close)
	acc := fakeAccount(t, srv, "a@example.com")
	a := newComputer(t)
	webA, _ := seedA(t, a)
	mergeAll(t, linker(a, acc.sign(t, "A")), false)

	b := newComputer(t)
	webB, mail := seedB(t, b)
	d := acc.sign(t, "B")
	l := linker(b, d)
	l.crash = func(p string) error {
		if p == point {
			return errCrash
		}
		return nil
	}
	p, err := l.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Merge(context.Background(), p.Fingerprint, map[string]bool{webB.ID: true}, false); !errors.Is(err, errCrash) {
		t.Fatalf("merge did not stop at %s: %v", point, err)
	}
	return crashed{b: b, d: d, webA: webA, webB: webB, mail: mail, acc: acc}
}

// assertNothingLost: every server B had is here, under its own id or, for
// the joined one, the account's; every saved password is too.
func (c crashed) assertNothingLost(t *testing.T) {
	t.Helper()
	ids := map[string]store.Server{}
	for _, s := range c.b.servers(t) {
		ids[s.ID] = s
	}
	_, old := ids[c.webB.ID]
	_, joined := ids[c.webA.ID]
	if !old && !joined {
		t.Error("B's web server is gone under both ids")
	}
	if _, ok := ids[c.mail.ID]; !ok {
		t.Error("B's mail server is gone")
	}
	if c.b.secret(t, c.webB.ID) != "pw-web-B" && c.b.secret(t, c.webA.ID) != "pw-web-B" {
		t.Error("the web password is gone under both ids")
	}
	if old && c.b.secret(t, c.webB.ID) != "pw-web-B" {
		t.Error("the old id is a server and lost its password")
	}
	if c.b.secret(t, c.mail.ID) != "pw-mail-B" {
		t.Error("the mail password is gone")
	}
	all := c.b.all(t)
	if !strings.Contains(all["logs:"+c.webB.ID]+all["logs:"+c.webA.ID], "syslog") {
		t.Error("the web server's log choice is gone under both ids")
	}
	if !strings.Contains(all["snippets"], `"restart"`) {
		t.Error("B's saved command is gone")
	}
	if !strings.Contains(all["settings"], `"editorWrap":true`) {
		t.Error("B's settings are gone")
	}
}

// A crash at any point, then Resume, ends exactly as a merge that never
// stopped; a crash, then Cancel, deletes nothing.
func TestCrashAtEveryPoint(t *testing.T) {
	for _, point := range crashPoints {
		t.Run(point+"/resume", func(t *testing.T) {
			c := crashAt(t, point)
			c.assertNothingLost(t)
			st, err := ReadState(c.b.dir)
			if err != nil || !st.InProgress() {
				t.Fatalf("after a crash at %s: state %+v, %v", point, st, err)
			}
			if _, err := linker(c.b, c.d).Resume(context.Background()); err != nil {
				t.Fatalf("resume: %v", err)
			}
			c.assertNothingLost(t)
			assertJoined(t, c.b, c.webB.ID, c.webA.ID, c.mail.ID)
			assertLinked(t, c.b)
			items := accountItems(t, c.d)
			for _, k := range []string{"server/" + c.webA.ID, "server/" + c.mail.ID, "setting/editorWrap", "snippet/b1", "snippet/a1"} {
				if _, ok := items[k]; !ok {
					t.Errorf("account lacks %s", k)
				}
			}
			if _, ok := items["server/"+c.webB.ID]; ok {
				t.Error("the joined old id was uploaded")
			}
			if stamps, _ := Backups(c.b.dir); len(stamps) != 1 {
				t.Errorf("backups = %v, want one", stamps)
			}
		})
		t.Run(point+"/cancel", func(t *testing.T) {
			c := crashAt(t, point)
			if err := Cancel(c.b.dir); err != nil {
				t.Fatal(err)
			}
			c.assertNothingLost(t)
			if st, _ := ReadState(c.b.dir); st.InProgress() {
				t.Errorf("still in progress after cancel: %+v", st)
			}
			// And the computer can be linked again from a fresh preview.
			mergeAll(t, linker(c.b, c.d), true)
			c.assertNothingLost(t)
			assertLinked(t, c.b)
		})
	}
}

// failingRemote loses the network for the first n pushes, after the server
// may or may not have applied them.
type failingRemote struct {
	Remote
	n       int
	applied bool
}

func (r *failingRemote) Push(ctx context.Context, in api.Push) ([]api.PushResult, error) {
	if r.n > 0 {
		r.n--
		if r.applied {
			_, _ = r.Remote.Push(ctx, in)
		}
		return nil, errors.New("network down")
	}
	return r.Remote.Push(ctx, in)
}

// A push whose answer is lost is sent again unchanged: same op_id, same
// bytes, so the server replays its answer instead of refusing or applying
// twice.
func TestLostPushAnswer(t *testing.T) {
	for _, applied := range []bool{false, true} {
		srv := fakeapi.New()
		t.Cleanup(srv.Close)
		acc := fakeAccount(t, srv, "a@example.com")
		b := newComputer(t)
		seedB(t, b)
		d := acc.sign(t, "B")
		l := linker(b, d)
		fr := &failingRemote{Remote: d.remote, n: 1, applied: applied}
		l.Remote = fr
		p, err := l.Preview(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.Merge(context.Background(), p.Fingerprint, nil, false); err == nil {
			t.Fatal("merge with the network down succeeded")
		}
		st, _ := ReadState(b.dir)
		if st.Pending == nil {
			t.Fatal("the batch on its way was not kept")
		}
		sent := st.Pending.OpID
		res, err := l.Resume(context.Background())
		if err != nil {
			t.Fatalf("applied=%v: resume: %v", applied, err)
		}
		if res.Uploaded == 0 && !applied {
			t.Error("nothing uploaded")
		}
		if st, _ := ReadState(b.dir); st.Pending != nil || st.Step != StepLinked {
			t.Errorf("state after resume = %+v (sent %s)", st, sent)
		}
		if got := accountItems(t, d); len(got) != 5 {
			t.Errorf("applied=%v: account holds %d records, want 5: %v", applied, len(got), keysOf(got))
		}
	}
}
