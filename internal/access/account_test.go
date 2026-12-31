package access

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"
)

func accountInvite(t *testing.T, id *Identity, s *Service, user string) (string, AccountInvite) {
	t.Helper()
	iid, _ := newID(rand.Reader)
	inv := AccountInvite{ID: iid, Server: server, Name: "web", Host: "203.0.113.7", Port: 22, User: user, HostKey: stringKey(t), OwnerName: "Dang"}
	if s != nil {
		inv.Account, inv.Box = ownerAccount, id.BoxPublic()
		if err := s.book.SaveAccountInvite(SentAccountInvite{ID: iid, Server: server, User: user, Expires: now.Add(AccountTTL).Unix()}); err != nil {
			t.Fatal(err)
		}
	}
	text, err := MakeAccountInvite(id, inv, now)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := OpenAccountInvite(text, now)
	if err != nil {
		t.Fatal(err)
	}
	return text, opened
}

func TestAccountInviteChecks(t *testing.T) {
	owner := identity(t)
	text, inv := accountInvite(t, owner, nil, "hood")
	if inv.Owner != owner.Public() || inv.User != "hood" {
		t.Errorf("%+v", inv)
	}
	if _, err := OpenAccountInvite(tamper(text), now); err == nil {
		t.Error("a tampered invitation opens")
	}
	if _, err := OpenAccountInvite(text, now.Add(AccountTTL+time.Minute)); err == nil {
		t.Error("an expired invitation opens")
	}
	// An Access invitation is not an account invitation, and back.
	if _, err := OpenInvite(text, now); err == nil {
		t.Error("an account invitation opens as an access one")
	}
	for _, u := range []string{"", "Hood", "1a", "davish-x", "a b", "-x", strings.Repeat("a", 33)} {
		iid, _ := newID(rand.Reader)
		if _, err := MakeAccountInvite(owner, AccountInvite{ID: iid, Server: server, Name: "w", Host: "h.example", Port: 22, User: u, HostKey: stringKey(t)}, now); err == nil {
			t.Errorf("invited %q", u)
		}
	}
}

func TestAccountRequestTakesAPlainKeyOnly(t *testing.T) {
	owner, member := identity(t), identity(t)
	_, inv := accountInvite(t, owner, nil, "hood")
	key := stringKey(t)
	text, ask, err := MakeAccountRequest(member, inv, key+" hood@laptop", "Hood", "", now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if ask.Key != key || ask.Invite != inv.ID {
		t.Errorf("%+v", ask)
	}
	opened, err := OpenAccountRequest(text, now)
	if err != nil || opened.Identity == "" {
		t.Fatalf("%+v %v", opened, err)
	}
	for _, bad := range []string{`command="sh" ` + key, `from="1.2.3.4" ` + key, "not a key", key + "\n" + key} {
		if _, _, err := MakeAccountRequest(member, inv, bad, "Hood", "", now, rand.Reader); err == nil {
			t.Errorf("request with %q", bad)
		}
	}
	if _, err := OpenAccountRequest(tamper(text), now); err == nil {
		t.Error("a tampered request opens")
	}
	if _, err := OpenAccountRequest(text, now.Add(AccountTTL+2*time.Minute)); err == nil {
		t.Error("an expired request opens")
	}
	// Both sides see the same safety number.
	if SafetyNumber(owner.Public(), member.Public()) != SafetyNumber(inv.Owner, member.Public()) {
		t.Error("safety numbers differ")
	}
}

// The whole online flow: the request reaches the owner's pending list, the
// owner approves it once (install runs once), the reply marks the member's
// server approved; a second request on the same invitation is refused.
func TestAccountMailboxFlow(t *testing.T) {
	h := &hub{boxes: map[string][]MailMessage{}}
	owner, member := testService(t, h, ownerAccount), testService(t, h, memberAccount)
	ctx := context.Background()
	oid, _ := LoadIdentity(owner.kr, rand.Reader)
	mid, _ := LoadIdentity(member.kr, rand.Reader)
	_, inv := accountInvite(t, oid, owner, "hood")

	req, ask, err := MakeAccountRequest(mid, inv, stringKey(t), "Hood", memberAccount, now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := member.book.SaveAccountJoin("local1", inv); err != nil {
		t.Fatal(err)
	}
	box, _ := SealBox(inv.Box, []byte(req), rand.Reader)
	_ = account{h, memberAccount}.Send(ctx, ownerAccount, box)

	in, err := owner.CheckInbox(ctx)
	if err != nil || in.Accounts != 1 {
		t.Fatalf("owner inbox %+v %v", in, err)
	}
	if p := owner.PendingAccounts(); len(p) != 1 || p[0] != req {
		t.Fatalf("pending %v", p)
	}

	installed := 0
	install := func(a AccountAsk) error {
		if a.User != "hood" || a.Key != ask.Key {
			t.Errorf("install %+v", a)
		}
		installed++
		return nil
	}
	got, err := owner.ApproveAccount(ctx, req, install)
	if err != nil || !got.Sent || installed != 1 {
		t.Fatalf("approve %+v %v installed %d", got, err, installed)
	}
	if len(owner.PendingAccounts()) != 0 {
		t.Error("an approved request still waits")
	}
	if _, err := owner.ApproveAccount(ctx, req, install); err == nil || installed != 1 {
		t.Error("the same invitation was used twice")
	}
	req2, _, _ := MakeAccountRequest(identity(t), inv, stringKey(t), "Mallory", "", now, rand.Reader)
	if _, err := owner.ApproveAccount(ctx, req2, install); err == nil || installed != 1 {
		t.Error("a second request on a used invitation was approved")
	}

	in, err = member.CheckInbox(ctx)
	if err != nil || len(in.Approved) != 1 || in.Approved[0] != "local1" {
		t.Fatalf("member inbox %+v %v", in, err)
	}
	if !member.AccountJoins()["local1"] {
		t.Error("the member's server is not marked approved")
	}
}

func TestAccountApproveStopsWhenInstallFails(t *testing.T) {
	h := &hub{boxes: map[string][]MailMessage{}}
	owner := testService(t, h, ownerAccount)
	oid, _ := LoadIdentity(owner.kr, rand.Reader)
	_, inv := accountInvite(t, oid, owner, "hood")
	req, _, _ := MakeAccountRequest(identity(t), inv, stringKey(t), "Hood", "", now, rand.Reader)
	boom := errors.New("server refused")
	if _, err := owner.ApproveAccount(context.Background(), req, func(AccountAsk) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	// The invitation stays usable for another try.
	if sent, _ := owner.book.AccountInvite(inv.ID); sent.Used {
		t.Error("a failed install used the invitation")
	}
}

// A request for an invitation this device never made, or for another
// account than its invitation, is refused.
func TestAccountRequestMustAnswerOwnInvite(t *testing.T) {
	h := &hub{boxes: map[string][]MailMessage{}}
	owner := testService(t, h, ownerAccount)
	oid, _ := LoadIdentity(owner.kr, rand.Reader)
	_, foreign := accountInvite(t, oid, nil, "hood")
	req, _, _ := MakeAccountRequest(identity(t), foreign, stringKey(t), "X", "", now, rand.Reader)
	if _, err := owner.checkAccountAsk(req); err == nil {
		t.Error("a request for an unknown invitation passed")
	}
	_, inv := accountInvite(t, oid, owner, "hood")
	other := inv
	other.User = "root"
	req2, _, _ := MakeAccountRequest(identity(t), other, stringKey(t), "X", "", now, rand.Reader)
	if _, err := owner.checkAccountAsk(req2); err == nil {
		t.Error("a request for another account passed")
	}
}
