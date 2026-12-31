package access

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"
	"time"
)

func TestGroupInvite(t *testing.T) {
	owner := identity(t)
	text, g, err := MakeGroupInvite(owner, GroupInvite{Group: "davish-g-intern", Person: " An ", OwnerName: "Dang"}, 0, now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if g.Person != "An" || g.Expires != now.Add(GroupInviteTTL).Unix() || len(g.ID) != 32 {
		t.Errorf("%+v", g)
	}
	// The text and the link read the same; the link holds the text after #.
	for _, in := range []string{text, JoinLink + text, "  " + JoinLink + text + "\n"} {
		if got, err := OpenGroupInvite(in, now); err != nil || got.ID != g.ID {
			t.Errorf("open %q: %+v %v", in[:30], got, err)
		}
	}
	// No server detail travels in it (threat G1: a link may go by email).
	for _, leak := range []string{"host", "hostKey", "cas", "server"} {
		if strings.Contains(text, leak) {
			t.Errorf("the invitation names %q", leak)
		}
	}
	if _, err := OpenGroupInvite(tamper(text), now); err == nil {
		t.Error("a tampered invitation opened")
	}
	if _, err := OpenGroupInvite(text, now.Add(GroupInviteTTL+time.Minute)); err == nil {
		t.Error("an expired invitation opened")
	}
	if _, _, err := MakeGroupInvite(owner, GroupInvite{Group: "davish-g-intern", Person: "An"}, 8*24*time.Hour, now, rand.Reader); err == nil {
		t.Error("an invitation for 8 days was made")
	}
	for _, bad := range []GroupInvite{{Group: "docker", Person: "An"}, {Group: "davish-g-intern"}, {Group: "davish-g-intern", Person: "a\nb"}} {
		if _, _, err := MakeGroupInvite(owner, bad, 0, now, rand.Reader); err == nil {
			t.Errorf("made %+v", bad)
		}
	}
	// A join signed by another key than the one it names is refused.
	j, _, _ := MakeJoin(identity(t), g, "An", "", now, rand.Reader)
	if _, err := OpenJoin(tamper(j), now); err == nil {
		t.Error("a tampered join opened")
	}
	if _, err := OpenJoin(j, now.Add(JoinTTL+time.Minute)); err == nil {
		t.Error("an expired join opened")
	}
}

// The whole step 3 between two devices through the mailbox: the person
// answers the link, the owner sees the join, cannot approve it before
// comparing the safety number, approves it once, and a server invitation
// from that owner then waits on the person's device; one from anyone else
// is dropped.
func TestGroupJoinFlow(t *testing.T) {
	h := &hub{boxes: map[string][]MailMessage{}}
	owner, member := testService(t, h, ownerAccount), testService(t, h, memberAccount)
	ctx := context.Background()
	if _, err := owner.InviteToGroup(ctx, "davish-g-intern", "An", "Dang", 3); err == nil {
		t.Error("invited into a group with no template")
	}
	if _, err := owner.SaveGroup("davish-g-intern", false); err != nil {
		t.Fatal(err)
	}
	inv, err := owner.InviteToGroup(ctx, "davish-g-intern", "An", "Dang", 3)
	if err != nil || !strings.HasPrefix(inv.Link, JoinLink) {
		t.Fatalf("invite %+v %v", inv, err)
	}
	pv, err := member.PreviewGroupInvite(inv.Link)
	if err != nil || pv.Invite.Person != "An" {
		t.Fatalf("preview %+v %v", pv, err)
	}
	joined, err := member.JoinGroup(ctx, inv.Link, "An Nguyen")
	if err != nil || !joined.Sent {
		t.Fatalf("join %+v %v", joined, err)
	}

	// A join answering an invitation this owner never made is not kept.
	stranger := identity(t)
	_, other, _ := MakeGroupInvite(stranger, GroupInvite{Group: "davish-g-intern", Person: "X"}, 0, now, rand.Reader)
	fake, _, _ := MakeJoin(identity(t), other, "X", "", now, rand.Reader)
	oid, _ := LoadIdentity(owner.kr, rand.Reader)
	fbox, _ := SealBox(oid.BoxPublic(), []byte(fake), rand.Reader)
	_ = account{h, "cccccccc-cccc-4ccc-8ccc-cccccccccccc"}.Send(ctx, ownerAccount, fbox)

	in, err := owner.CheckInbox(ctx)
	if err != nil || in.Joins != 1 {
		t.Fatalf("owner inbox %+v %v", in, err)
	}
	joins := owner.PendingJoins()
	if len(joins) != 1 || joins[0] != joined.Request {
		t.Fatalf("joins %v", joins)
	}
	v, err := owner.OpenJoin(joins[0])
	if err != nil || v.Known || v.Person != "An" || v.Safety != pv.Safety {
		t.Fatalf("join view %+v %v (person's number %s)", v, err, pv.Safety)
	}
	// G1: no approval before the numbers were compared.
	if _, err := owner.ApproveJoin(joins[0]); err == nil {
		t.Fatal("a join was approved before the safety number was compared")
	}
	if _, err := owner.MatchJoin(joins[0]); err != nil {
		t.Fatal(err)
	}
	m, err := owner.ApproveJoin(joins[0])
	if err != nil || m.Group != "davish-g-intern" || m.Name != "An" || m.Account != memberAccount {
		t.Fatalf("approve %+v %v", m, err)
	}
	if len(owner.PendingJoins()) != 0 {
		t.Error("an approved join still waits")
	}
	// G1: the invitation is used up; a second answer to it is refused.
	again, _ := member.JoinGroup(ctx, inv.Link, "Someone")
	if _, err := owner.OpenJoin(again.Request); err == nil {
		t.Error("an invitation was accepted twice")
	}

	// The owner sends a server invitation to the member; an impostor does
	// too. Only the owner's waits, and nothing is added by arriving.
	ca := newTestCA(t)
	srvInv := Invite{Server: server, Name: "web", Host: "203.0.113.7", Port: 22, User: "davish-an", HostKey: stringKey(t), CAs: []string{stringCA(ca)}}
	good, _ := MakeInvite(oid, srvInv, now)
	bad, _ := MakeInvite(stranger, srvInv, now)
	for _, text := range []string{good, bad} {
		box, _ := SealBox(m.Box, []byte(text), rand.Reader)
		_ = account{h, ownerAccount}.Send(ctx, memberAccount, box)
	}
	got, err := member.CheckInbox(ctx)
	if err != nil || got.Offers != 1 {
		t.Fatalf("member inbox %+v %v", got, err)
	}
	if offers := member.Offers(); len(offers) != 1 || offers[0] != good {
		t.Fatalf("offers %v", offers)
	}
	if err := member.DropOffer(good); err != nil || len(member.Offers()) != 0 {
		t.Errorf("drop: %v %v", err, member.Offers())
	}
}
