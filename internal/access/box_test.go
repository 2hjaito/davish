package access

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestBox(t *testing.T) {
	a, b := identity(t), identity(t)
	box, err := SealBox(a.BoxPublic(), []byte("hello"), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if msg, err := a.OpenBox(box); err != nil || string(msg) != "hello" {
		t.Fatalf("%q %v", msg, err)
	}
	if _, err := b.OpenBox(box); err == nil {
		t.Error("B6: another identity opens the box")
	}
	box[len(box)-1] ^= 1
	if _, err := a.OpenBox(box); err == nil {
		t.Error("B6: a tampered box opens")
	}
	if _, err := a.OpenBox([]byte("DAB1short")); err == nil {
		t.Error("a short box opens")
	}
	if _, err := SealBox("not a key", []byte("x"), rand.Reader); err == nil {
		t.Error("sealed to garbage")
	}
}

// hub is an in-memory account mailbox shared by fake accounts.
type hub struct{ boxes map[string][]MailMessage }

type account struct {
	h  *hub
	id string
}

func (a account) Me(context.Context) (string, error) { return a.id, nil }
func (a account) Send(_ context.Context, to string, body []byte) error {
	a.h.boxes[to] = append(a.h.boxes[to], MailMessage{ID: to + "-" + strconv.Itoa(len(a.h.boxes[to])), Sender: a.id, Body: body})
	return nil
}
func (a account) List(context.Context) ([]MailMessage, error) { return a.h.boxes[a.id], nil }
func (a account) Delete(_ context.Context, id string) error {
	var keep []MailMessage
	for _, m := range a.h.boxes[a.id] {
		if m.ID != id {
			keep = append(keep, m)
		}
	}
	a.h.boxes[a.id] = keep
	return nil
}

const (
	ownerAccount  = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	memberAccount = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

func testService(t *testing.T, h *hub, acct string) *Service {
	t.Helper()
	b, err := OpenBook(filepath.Join(t.TempDir(), "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{kr: memKeyring{}, sec: secrets(), book: b, now: func() time.Time { return now }, rnd: rand.Reader, pending: map[string]string{}, accountPending: map[string]string{}}
	s.UseMailbox(account{h, acct})
	return s
}

// The online flow of step 7 between two services: the member's request
// reaches the owner's pending list through the mailbox, and the owner's
// reply comes back and is saved as the member's certificate.
func TestMailboxFlow(t *testing.T) {
	h := &hub{boxes: map[string][]MailMessage{}}
	owner, member := testService(t, h, ownerAccount), testService(t, h, memberAccount)
	ctx := context.Background()
	ca := newTestCA(t)
	oid, _ := LoadIdentity(owner.kr, rand.Reader)

	inviteText, err := MakeInvite(oid, Invite{
		Server: server, Name: "web", Host: "203.0.113.7", Port: 22, User: "davish-intern",
		HostKey: stringKey(t), CAs: []string{stringCA(ca)},
		Account: ownerAccount, Box: oid.BoxPublic(),
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := OpenInvite(inviteText, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := member.book.SaveInvite("local1", inv); err != nil {
		t.Fatal(err)
	}
	asked, err := member.Ask(ctx, "local1", time.Hour, "logs", "An")
	if err != nil || !asked.Sent {
		t.Fatalf("ask %+v %v", asked, err)
	}

	in, err := owner.CheckInbox(ctx)
	if err != nil || in.Requests != 1 {
		t.Fatalf("owner inbox %+v %v", in, err)
	}
	if len(h.boxes[ownerAccount]) != 0 {
		t.Error("the read message stays on the server")
	}
	pending := owner.Pending()
	if len(pending) != 1 || pending[0] != asked.Request {
		t.Fatalf("pending %v", pending)
	}
	ask, err := OpenRequest(pending[0], now)
	if err != nil || ask.Account != memberAccount || ask.Box == "" {
		t.Fatalf("ask %+v %v", ask, err)
	}

	// The owner approves (Approve itself needs the server; its reply path
	// is what matters here) and seals the reply to the member.
	cert, err := SignRequest(ca, ask, now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	reply, _ := MakeReply(oid, ask, cert)
	box, _ := SealBox(ask.Box, []byte(reply), rand.Reader)
	_ = account{h, ownerAccount}.Send(ctx, memberAccount, box)

	// A reply signed by someone else, sealed to the member, is dropped.
	impostor := identity(t)
	fake, _ := MakeReply(impostor, ask, cert)
	fbox, _ := SealBox(ask.Box, []byte(fake), rand.Reader)
	_ = account{h, "cccccccc-cccc-4ccc-8ccc-cccccccccccc"}.Send(ctx, memberAccount, fbox)

	got, err := member.CheckInbox(ctx)
	if err != nil || len(got.Granted) != 1 || got.Granted[0] != "local1" {
		t.Fatalf("member inbox %+v %v", got, err)
	}
	if g, err := LoadGrant(member.sec, "local1"); err != nil || g.Serial != cert.Serial {
		t.Errorf("grant %+v %v", g, err)
	}
	if len(h.boxes[memberAccount]) != 0 {
		t.Error("messages stay on the server")
	}
}

// Without an account on the member's device, the request is only shown to
// copy; nothing is sent.
func TestAskWithoutAccount(t *testing.T) {
	h := &hub{boxes: map[string][]MailMessage{}}
	member := testService(t, h, "")
	member.mail = nil
	oid := identity(t)
	ca := newTestCA(t)
	text, _ := MakeInvite(oid, Invite{Server: server, Name: "web", Host: "203.0.113.7", Port: 22, User: "davish-intern",
		HostKey: stringKey(t), CAs: []string{stringCA(ca)}, Account: ownerAccount, Box: oid.BoxPublic()}, now)
	inv, _ := OpenInvite(text, now)
	_ = member.book.SaveInvite("local1", inv)
	asked, err := member.Ask(context.Background(), "local1", time.Hour, "", "An")
	if err != nil || asked.Sent || asked.Request == "" {
		t.Errorf("%+v %v", asked, err)
	}
}

func stringKey(t *testing.T) string {
	t.Helper()
	b := ssh.MarshalAuthorizedKey(edKey(t))
	return string(b[:len(b)-1])
}

func stringCA(ca *CA) string {
	b := ssh.MarshalAuthorizedKey(ca.PublicKey())
	return string(b[:len(b)-1])
}
