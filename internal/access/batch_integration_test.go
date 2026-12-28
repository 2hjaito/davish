//go:build integration

package access

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/store"
	"davish/internal/testsshd"
)

type countBio struct{ n int }

func (b *countBio) Available() bool { return true }
func (b *countBio) Authenticate(context.Context, string) error {
	b.n++
	return nil
}

type idServer struct{ id string }

func (s idServer) Server(_ context.Context, id string) (store.Server, error) {
	if id != s.id {
		return store.Server{}, errors.New("no such server")
	}
	return store.Server{ID: id, Name: "test"}, nil
}
func (idServer) Save(_ context.Context, s store.Server) (store.Server, error) { return s, nil }

// Several requests approved with one fingerprint check (ADR 0054, step 4):
// each known member gets its own certificate, serial and log line; a
// request from a member whose safety number was never compared is not
// signed, and does not stop the others.
func TestApproveMany(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	om, k, oid := sudoer(t)
	ctx := context.Background()
	kr := memKeyring{}
	ca, err := CreateCA(kr, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := setUp(t, om, k, oid, []ssh.PublicKey{ca.PublicKey()}, om); err != nil {
		t.Fatal(err)
	}
	server := "00000000000000a1"
	u := UserSpec{Name: itUser, Server: server}
	plan, _ := PlanUser(u, false)
	if err := CreateUser(ctx, k, oid, u, false, plan.Create.Command); err != nil {
		t.Fatal(err)
	}
	book, err := OpenBook(filepath.Join(t.TempDir(), "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	bio := &countBio{}
	// The server's id in the owner's store is oid; requests name it.
	s := &Service{kr: kr, sec: secrets(), book: book, now: time.Now, rnd: rand.Reader, pending: map[string]string{},
		root: k, servers: idServer{oid}, bio: bio}
	owner, _ := LoadIdentity(kr, rand.Reader)
	inv := Invite{Server: oid, Name: "test", Host: testsshd.Host, Port: testsshd.Port, User: itUser,
		HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(testsshd.HostKey(t)))),
		CAs:     []string{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))}, Owner: owner.Public()}

	var texts []string
	for i, name := range []string{"An", "Binh", "Stranger"} {
		member := identity(t)
		text, ask, err := MakeRequest(member, inv, edKey(t), time.Hour, "logs", name, "", time.Now(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			if _, err := book.Pin(ask.Member, name, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		texts = append(texts, text)
	}
	out, err := s.ApproveMany(ctx, texts)
	if err != nil {
		t.Fatal(err)
	}
	if bio.n != 1 {
		t.Errorf("fingerprint asked %d times, want once", bio.n)
	}
	if out[0].Reply == "" || out[1].Reply == "" || out[2].Reply != "" || out[2].Error == "" {
		t.Fatalf("results %+v", out)
	}
	log := book.Log()
	if len(log) != 2 || log[0].Serial == log[1].Serial {
		t.Errorf("log %+v", log)
	}
	// Each reply opens on its member's side with its own certificate.
	for i := range 2 {
		if _, err := OpenReply(out[i].Reply, inv); err != nil {
			t.Errorf("reply %d: %v", i, err)
		}
	}
	// A batch of more than 20, or none, is refused before anything runs.
	if _, err := s.ApproveMany(ctx, nil); err == nil {
		t.Error("an empty batch was taken")
	}
}
