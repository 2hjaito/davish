package access

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func identity(t *testing.T) *Identity {
	t.Helper()
	id, err := LoadIdentity(memKeyring{}, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func invite(t *testing.T, owner *Identity, ca *CA) (string, Invite) {
	t.Helper()
	text, err := MakeInvite(owner, Invite{
		Server: server, Name: "web-1", Host: "203.0.113.7", Port: 22, User: "davish-intern",
		HostKey:   strings.TrimSpace(string(ssh.MarshalAuthorizedKey(edKey(t)))),
		CAs:       []string{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))},
		OwnerName: "Dang",
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := OpenInvite(text, now)
	if err != nil {
		t.Fatal(err)
	}
	return text, inv
}

// tamper changes one character of a sealed text's body.
func tamper(text string) string {
	i := strings.Index(text, ".") + 5
	c := byte('A')
	if text[i] == 'A' {
		c = 'B'
	}
	return text[:i] + string(c) + text[i+1:]
}

func TestIdentityIsStable(t *testing.T) {
	kr := memKeyring{}
	a, _ := LoadIdentity(kr, rand.Reader)
	b, _ := LoadIdentity(kr, rand.Reader)
	if a.Public() != b.Public() {
		t.Error("the identity changed")
	}
	kr[keyService+"\x00"+keyIdentity] = "!"
	if _, err := LoadIdentity(kr, rand.Reader); err == nil {
		t.Error("a damaged identity loads")
	}
}

// B2: both sides compute the same safety number; another key gives another.
func TestSafetyNumber(t *testing.T) {
	a, b, c := identity(t), identity(t), identity(t)
	ab, ba := SafetyNumber(a.Public(), b.Public()), SafetyNumber(b.Public(), a.Public())
	if ab != ba || len(ab) != 14 {
		t.Errorf("%q %q", ab, ba)
	}
	if SafetyNumber(a.Public(), c.Public()) == ab {
		t.Error("another key gives the same number")
	}
}

func TestInvite(t *testing.T) {
	owner, ca := identity(t), newTestCA(t)
	text, inv := invite(t, owner, ca)
	if inv.Owner != owner.Public() || inv.User != "davish-intern" {
		t.Errorf("%+v", inv)
	}
	if _, err := OpenInvite(tamper(text), now); err == nil {
		t.Error("a tampered invitation opens")
	}
	if _, err := OpenInvite(text, now.Add(InviteTTL+time.Hour)); err == nil {
		t.Error("an expired invitation opens")
	}
	if _, err := OpenInvite(strings.Replace(text, "invite", "request", 1), now); err == nil {
		t.Error("an invitation opens as a request")
	}
	bad := inv
	bad.User = "root"
	if _, err := MakeInvite(owner, bad, now); err == nil {
		t.Error("an invitation for root")
	}
	// An invitation re-signed by someone else with the real owner's line
	// inside fails: the signature must match the line it carries.
	body, _, _ := open(text, "invite")
	forged := prefix + "invite." + base64.RawURLEncoding.EncodeToString(body) + "." + strings.Split(mustSeal(t, identity(t), "invite", inv), ".")[2]
	if _, err := OpenInvite(forged, now); err == nil {
		t.Error("B1: an invitation signed by another key opens")
	}
}

func mustSeal(t *testing.T, id *Identity, kind string, v any) string {
	t.Helper()
	s, err := seal(id, kind, v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRequestApproveReply(t *testing.T) {
	owner, member, ca := identity(t), identity(t), newTestCA(t)
	_, inv := invite(t, owner, ca)
	sec := secrets()
	key, _ := MemberKey(sec, "local1", rand.Reader)
	text, _, err := MakeRequest(member, inv, key, 2*time.Hour, "check the logs", "Intern An", "", now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ask, err := OpenRequest(text, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if ask.Identity != member.Fingerprint() || ask.Seconds != 7200 || ask.Reason != "check the logs" {
		t.Errorf("%+v", ask)
	}
	book, err := OpenBook(filepath.Join(t.TempDir(), "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	// B1: an unknown member cannot be approved.
	if err := book.Check(ask, now); err == nil {
		t.Error("B1: a request from an unmet device passes")
	}
	if _, err := book.Pin(member.Public(), "Intern An", now); err != nil {
		t.Fatal(err)
	}
	if err := book.Check(ask, now); err != nil {
		t.Fatalf("pinned: %v", err)
	}
	cert, err := SignRequest(ca, ask, now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.Record(Issued{Time: now, Member: ask.Identity, Request: ask.ID, Serial: cert.Serial}, time.Unix(ask.Expires, 0), now); err != nil {
		t.Fatal(err)
	}
	// B3: the same request again.
	if err := book.Check(ask, now); err == nil {
		t.Error("B3: an approved request passes again")
	}
	reply, err := MakeReply(owner, ask, cert)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := OpenReply(reply, inv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveGrant(sec, "local1", rep.Cert, now); err != nil {
		t.Errorf("the member cannot use the reply: %v", err)
	}

	// The book survives a reopen.
	again, err := OpenBook(book.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Member(member.Fingerprint()); !ok || len(again.Log()) != 1 || again.Check(ask, now) == nil {
		t.Error("the book did not keep its state")
	}

	// A reply signed by another owner, or with another CA's certificate.
	if _, err := OpenReply(mustSeal(t, identity(t), "reply", rep), inv); err == nil {
		t.Error("a reply from another owner opens")
	}
	otherCert, _ := SignRequest(newTestCA(t), ask, now, rand.Reader)
	if _, err := OpenReply(mustSeal(t, owner, "reply", Reply{Request: ask.ID, Cert: string(ssh.MarshalAuthorizedKey(otherCert))}), inv); err == nil {
		t.Error("a certificate from another CA opens")
	}
}

func TestRequestRefused(t *testing.T) {
	owner, member, ca := identity(t), identity(t), newTestCA(t)
	_, inv := invite(t, owner, ca)
	key := edKey(t)
	text, _, err := MakeRequest(member, inv, key, time.Hour, "", "An", "", now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRequest(tamper(text), now); err == nil {
		t.Error("a tampered request opens")
	}
	if _, err := OpenRequest(text, now.Add(RequestTTL+time.Second)); err == nil {
		t.Error("B3: an expired request opens")
	}
	if _, err := OpenRequest(text, now.Add(-time.Hour)); err == nil {
		t.Error("a request dated far ahead opens")
	}
	if _, err := OpenRequest(strings.Repeat("x", maxMessage+1), now); err == nil {
		t.Error("an oversized text opens")
	}
	if _, _, err := MakeRequest(member, inv, key, time.Hour, strings.Repeat("r", 201), "An", "", now, rand.Reader); err == nil {
		t.Error("a long reason")
	}
	if _, _, err := MakeRequest(member, inv, key, time.Hour, "line\nbreak", "An", "", now, rand.Reader); err == nil {
		t.Error("a control character")
	}
	// A pinned name does not let another identity in under it.
	book, _ := OpenBook(filepath.Join(t.TempDir(), "a.json"))
	_, _ = book.Pin(member.Public(), "An", now)
	impostor := identity(t)
	itext, _, _ := MakeRequest(impostor, inv, key, time.Hour, "", "An", "", now, rand.Reader)
	iask, _ := OpenRequest(itext, now)
	if err := book.Check(iask, now); err == nil {
		t.Error("B1: an impostor with the same name passes")
	}
}

// B5: at most MaxPerHour approvals per member an hour.
func TestRateLimit(t *testing.T) {
	owner, member, ca := identity(t), identity(t), newTestCA(t)
	_, inv := invite(t, owner, ca)
	book, _ := OpenBook(filepath.Join(t.TempDir(), "a.json"))
	_, _ = book.Pin(member.Public(), "An", now)
	for i := range MaxPerHour + 1 {
		text, _, _ := MakeRequest(member, inv, edKey(t), time.Hour, "", "An", "", now, rand.Reader)
		ask, _ := OpenRequest(text, now)
		err := book.Check(ask, now)
		if i < MaxPerHour && err != nil {
			t.Fatalf("approval %d refused: %v", i+1, err)
		}
		if i == MaxPerHour {
			if err == nil {
				t.Error("B5: a sixth approval in the hour passes")
			}
			break
		}
		_ = book.Record(Issued{Time: now, Member: ask.Identity, Request: ask.ID}, time.Unix(ask.Expires, 0), now)
	}
	text, _, _ := MakeRequest(member, inv, edKey(t), time.Hour, "", "An", "", now.Add(61*time.Minute), rand.Reader)
	ask, _ := OpenRequest(text, now.Add(61*time.Minute))
	if err := book.Check(ask, now.Add(61*time.Minute)); err != nil {
		t.Errorf("an hour later: %v", err)
	}
}

func TestParseLogins(t *testing.T) {
	out := `2026-12-27T10:00:01+0000 web sshd[1]: Accepted publickey for davish-intern from 198.51.100.4 port 51122 ssh2: ED25519-CERT SHA256:abc ID davish:SHA256:xyz:00112233445566778899aabbccddeeff (serial 42) CA ED25519 SHA256:ca
2026-12-27T10:05:01+0000 web sshd[2]: Accepted publickey for tester from 198.51.100.4 port 51123 ssh2: ED25519 SHA256:abc
2026-12-27T11:00:01+0000 web sshd[3]: Accepted publickey for davish-intern from 198.51.100.5 port 50000 ssh2: ED25519-CERT SHA256:abc ID davish:SHA256:xyz:ffeeddccbbaa99887766554433221100 (serial 43) CA ED25519 SHA256:ca
`
	ls := ParseLogins([]byte(out))
	if len(ls) != 2 || ls[0].Serial != 43 || ls[1].From != "198.51.100.4" || ls[1].User != "davish-intern" {
		t.Errorf("%+v", ls)
	}
}

func TestPlanRevoke(t *testing.T) {
	ca := stringCA(newTestCA(t))
	p, err := PlanRevoke("davish-intern", []uint64{7, 9}, ca, false)
	if err != nil || !strings.Contains(p.Command, "serial: 7") || !strings.Contains(p.Command, "pkill -KILL -u davish-intern") {
		t.Errorf("%v %q", err, p.Command)
	}
	if _, err := PlanRevoke("root", []uint64{7}, ca, false); err == nil {
		t.Error("revoke for root")
	}
	if _, err := PlanRevoke("davish-intern", nil, ca, false); err == nil {
		t.Error("revoke of nothing")
	}
	if _, err := PlanRevoke("davish-intern", []uint64{7}, "not a key", false); err == nil {
		t.Error("revoke with no CA")
	}
	if !strings.Contains(p.Command, "-s \"$c\"") || strings.Contains(p.Command, "-s /etc/ssh/davish/ca.pub") {
		t.Error("the revoke does not name the signing CA on its own")
	}
}

// Serials go to the frontend as strings: a 64-bit number does not fit
// JavaScript's.
func TestSerialsAsStrings(t *testing.T) {
	b, err := json.Marshal(Issued{Serial: 18446744073709551615})
	if err != nil || !strings.Contains(string(b), `"serial":"18446744073709551615"`) {
		t.Errorf("%s %v", b, err)
	}
	n, err := ParseSerials([]string{"18446744073709551615", "7"})
	if err != nil || n[0] != 18446744073709551615 || n[1] != 7 {
		t.Errorf("%v %v", n, err)
	}
	if _, err := ParseSerials([]string{"-1"}); err == nil {
		t.Error("a negative serial")
	}
}
