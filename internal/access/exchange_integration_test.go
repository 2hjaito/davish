//go:build integration

package access

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/testsshd"
)

// The whole flow of spec 5 between two devices, on the real server: the
// owner sets up, creates the account and invites; the member asks; the
// owner pins the member, approves and replies; the member connects; the
// owner sees the login and revokes; the member is refused.
func TestInviteAskApproveRevoke(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	om, k, oid := sudoer(t)
	ctx := context.Background()
	ca, cas := caKeys(t)
	if err := setUp(t, om, k, oid, cas, om); err != nil {
		t.Fatal(err)
	}
	u := UserSpec{Name: itUser, Server: "00000000000000a1"}
	plan, _ := PlanUser(u, false)
	if err := CreateUser(ctx, k, oid, u, false, plan.Create.Command); err != nil {
		t.Fatal(err)
	}

	owner, member := identity(t), identity(t)
	inviteText, err := MakeInvite(owner, Invite{
		Server: u.Server, Name: "test", Host: testsshd.Host, Port: testsshd.Port, User: itUser,
		HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(testsshd.HostKey(t)))),
		CAs:     []string{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	// The member's device.
	inv, err := OpenInvite(inviteText, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m, sec, id := memberManager(t, inv.User)
	key, err := MemberKey(sec, id, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	askText, _, err := MakeRequest(member, inv, key, time.Hour, "read the nginx logs", "An", "", time.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	// The owner's device.
	book, err := OpenBook(filepath.Join(t.TempDir(), "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	ask, err := OpenRequest(askText, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if SafetyNumber(owner.Public(), ask.Member) != SafetyNumber(inv.Owner, member.Public()) {
		t.Fatal("the two screens show different safety numbers")
	}
	if _, err := book.Pin(ask.Member, ask.Name, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := book.Check(ask, time.Now()); err != nil {
		t.Fatal(err)
	}
	cert, err := SignRequest(ca, ask, time.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.Record(Issued{Time: time.Now(), Member: ask.Identity, MemberName: ask.Name, Server: u.Server, User: ask.User,
		Expires: time.Unix(int64(cert.ValidBefore), 0), Reason: ask.Reason, Serial: cert.Serial, Request: ask.ID}, //nolint:gosec // cert time
		time.Unix(ask.Expires, 0), time.Now()); err != nil {
		t.Fatal(err)
	}
	replyText, err := MakeReply(owner, ask, cert)
	if err != nil {
		t.Fatal(err)
	}

	// The member's device again.
	rep, err := OpenReply(replyText, inv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveGrant(sec, id, rep.Cert, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := m.Connect(ctx, id); err != nil {
		t.Fatalf("the member cannot connect: %v", err)
	}
	m.Disconnect(id)

	// The owner sees the login with the member and the request in it.
	logins, err := Logins(ctx, k, oid)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range logins {
		if l.Serial == cert.Serial && strings.Contains(l.KeyID, ask.ID) && strings.Contains(l.KeyID, member.Fingerprint()) {
			found = true
		}
	}
	if !found {
		t.Errorf("the login is not in the log: %+v", logins)
	}

	// Revoking: the member is refused, the log says revoked.
	caLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))
	rp, err := PlanRevoke(itUser, []uint64{cert.Serial}, caLine, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Revoke(ctx, k, oid, itUser, []uint64{cert.Serial}, caLine, false, rp.Command); err != nil {
		t.Fatal(err)
	}
	if err := book.MarkRevoked(cert.Serial); err != nil || !book.Log()[0].Revoked {
		t.Errorf("log not marked: %v", err)
	}
	if err := m.Connect(ctx, id); err == nil {
		t.Error("A6: the member connects after the revoke")
	}
}

// A6 with two owner devices: the server trusts both CAs, and revoking a
// certificate of the second CA works (ssh-keygen -s reads one key, so the
// signing CA must be named on its own), while the first CA's certificate
// with the same serial still logs in.
func TestRevokeWithTwoCAs(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	om, k, oid := sudoer(t)
	ctx := context.Background()
	first, _ := caKeys(t)
	second, _ := caKeys(t)
	cas := []ssh.PublicKey{first.PublicKey(), second.PublicKey()}
	if err := setUp(t, om, k, oid, cas, om); err != nil {
		t.Fatal(err)
	}
	u := UserSpec{Name: itUser, Server: "00000000000000a1"}
	plan, _ := PlanUser(u, false)
	if err := CreateUser(ctx, k, oid, u, false, plan.Create.Command); err != nil {
		t.Fatal(err)
	}
	m := newMember(t)
	signAs := func(ca *CA, serial uint64) *ssh.Certificate {
		t.Helper()
		// Fixed serials, so both CAs issue the same number.
		c, err := Sign(ca.Signer(), Request{ID: reqID, Member: ssh.FingerprintSHA256(m.signer.PublicKey()), User: itUser, Server: u.Server,
			Key: m.signer.PublicKey(), Duration: time.Hour}, time.Now(), &fixedSerial{serial})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	fromFirst, fromSecond := signAs(first, 77), signAs(second, 77)

	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(second.PublicKey())))
	rp, err := PlanRevoke(itUser, []uint64{77}, line, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Revoke(ctx, k, oid, itUser, []uint64{77}, line, false, rp.Command); err != nil {
		t.Fatal(err)
	}
	if c, err := dial(t, itUser, withCert(t, m, fromSecond)); err == nil {
		_ = c.Close()
		t.Error("the second CA's revoked certificate still logs in")
	}
	c, err := dial(t, itUser, withCert(t, m, fromFirst))
	if err != nil {
		t.Errorf("the first CA's certificate with the same serial is refused: %v", err)
	} else {
		_ = c.Close()
	}

	// A CA the server does not trust is refused before anything changes.
	stranger, _ := caKeys(t)
	sline := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(stranger.PublicKey())))
	sp, _ := PlanRevoke(itUser, []uint64{1}, sline, false)
	if err := Revoke(ctx, k, oid, itUser, []uint64{1}, sline, false, sp.Command); err == nil {
		t.Error("revoked with a CA the server does not trust")
	}
}

// fixedSerial is a random source whose first 8 bytes are a chosen serial
// and the rest real randomness, for Sign.
type fixedSerial struct{ serial uint64 }

func (f *fixedSerial) Read(p []byte) (int, error) {
	if f.serial != 0 && len(p) == 8 {
		binary.BigEndian.PutUint64(p, f.serial)
		f.serial = 0
		return 8, nil
	}
	return rand.Read(p)
}
