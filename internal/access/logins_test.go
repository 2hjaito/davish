package access

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"davish/internal/audit"
	"davish/internal/store"
)

// logRunner answers the logins read with what out holds, counting reads.
type logRunner struct {
	out   *string
	reads map[string]int
}

func (r logRunner) Run(_ context.Context, id, _, line string, _ []byte) (audit.Result, error) {
	if strings.Contains(line, "Accepted publickey") {
		r.reads[id]++
	}
	return audit.Result{Stdout: []byte(*r.out)}, nil
}
func (r logRunner) State(context.Context, string) (string, error) { return "ready", nil }

type oneServer struct{}

func (oneServer) Server(_ context.Context, id string) (store.Server, error) {
	return store.Server{ID: id, Name: "web"}, nil
}
func (oneServer) Save(_ context.Context, s store.Server) (store.Server, error) { return s, nil }

const loginLine = "2026-12-28T09:12:00+0700 web sshd[1]: Accepted publickey for davish-an from 198.51.100.24 port 50000 ssh2: ED25519-CERT SHA256:k ID davish:SHA256:m:req (serial %s) CA ED25519 SHA256:c\n"

// The first read of a server only notes its logins; a later one tells of
// each new login once, with the member the certificate was issued to. A
// server with no recent certificate, or not connected, is not read.
func TestCheckLogins(t *testing.T) {
	b, err := OpenBook(filepath.Join(t.TempDir(), "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	if err := b.Record(Issued{Time: now, Member: "SHA256:m", MemberName: "An", Server: "s1", User: "davish-an",
		Expires: now.Add(time.Hour), Serial: 42, Request: "req"}, now.Add(time.Minute), now); err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(loginLine, "%s", "41", 1)
	r := logRunner{out: &out, reads: map[string]int{}}
	s := &Service{root: r, servers: oneServer{}, book: b, now: func() time.Time { return now }}
	seen := map[string]map[string]bool{}
	var got []LoginSeen
	found := func(l LoginSeen) { got = append(got, l) }

	s.checkLogins(context.Background(), []string{"s1", "s2"}, seen, found)
	if len(got) != 0 {
		t.Fatalf("the first read told of old logins: %+v", got)
	}
	if r.reads["s2"] != 0 {
		t.Error("a server with no recent certificate was read")
	}
	out += strings.Replace(loginLine, "%s", "42", 1)
	s.checkLogins(context.Background(), []string{"s1"}, seen, found)
	s.checkLogins(context.Background(), []string{"s1"}, seen, found)
	if len(got) != 1 || got[0].Serial != 42 || got[0].Member != "An" || got[0].ServerName != "web" || got[0].User != "davish-an" {
		t.Fatalf("new logins %+v", got)
	}
	// Not connected: not read.
	before := r.reads["s1"]
	s.checkLogins(context.Background(), nil, seen, found)
	if r.reads["s1"] != before {
		t.Error("a server not connected was read")
	}
}
