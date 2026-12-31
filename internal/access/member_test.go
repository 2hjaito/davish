package access

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

func secrets() *store.Secrets { return store.NewSecrets(memKeyring{}) }

func codeOf(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func grantFor(t *testing.T, ca *CA, key ssh.PublicKey, at time.Time, d time.Duration) string {
	t.Helper()
	cert, err := Sign(ca.Signer(), Request{ID: reqID, Member: ssh.FingerprintSHA256(key), User: "davish-intern", Server: server, Key: key, Duration: d}, at, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(ssh.MarshalAuthorizedKey(cert))
}

func TestMemberKeyIsMadeOnce(t *testing.T) {
	sec := secrets()
	a, err := MemberKey(sec, "srv1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b, err := MemberKey(sec, "srv1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(a.Marshal()) != string(b.Marshal()) {
		t.Error("a second call made another key")
	}
	c, _ := MemberKey(sec, "srv2", rand.Reader)
	if string(a.Marshal()) == string(c.Marshal()) {
		t.Error("two servers share a key")
	}
}

func TestSaveGrant(t *testing.T) {
	sec := secrets()
	ca := newTestCA(t)
	if _, err := SaveGrant(sec, "srv1", "x", now); err == nil {
		t.Error("a grant with no key on this device")
	}
	key, _ := MemberKey(sec, "srv1", rand.Reader)
	g, err := SaveGrant(sec, "srv1", grantFor(t, ca, key, now, 2*time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if g.User != "davish-intern" || !g.Expires.Equal(now.Add(2*time.Hour)) || g.Serial == 0 {
		t.Errorf("%+v", g)
	}
	if l, err := LoadGrant(sec, "srv1"); err != nil || l != g {
		t.Errorf("load %+v %v", l, err)
	}
	if _, err := Signer(sec, "srv1", now.Add(time.Hour)); err != nil {
		t.Errorf("signer within validity: %v", err)
	}
	if _, err := Signer(sec, "srv1", now.Add(3*time.Hour)); codeOf(err) != apperr.ConnAccessExpired {
		t.Errorf("signer after expiry: %v", err)
	}

	// Refused: another key's certificate, an expired one, a host
	// certificate, a plain key, garbage.
	other := edKey(t)
	cases := map[string]string{
		"other key": grantFor(t, ca, other, now, time.Hour),
		"expired":   grantFor(t, ca, key, now.Add(-3*time.Hour), time.Hour),
		"plain key": string(ssh.MarshalAuthorizedKey(key)),
		"garbage":   "ssh-ed25519-cert-v01@openssh.com AAAA",
	}
	host := &ssh.Certificate{Key: key, CertType: ssh.HostCert, ValidPrincipals: []string{"davish-intern@" + server},
		ValidBefore: uint64(now.Add(time.Hour).Unix())} //nolint:gosec // test time
	if err := host.SignCert(rand.Reader, ca.Signer()); err != nil {
		t.Fatal(err)
	}
	cases["host certificate"] = string(ssh.MarshalAuthorizedKey(host))
	for name, text := range cases {
		if _, err := SaveGrant(sec, "srv1", text, now); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// The good grant is still the stored one.
	if l, _ := LoadGrant(sec, "srv1"); l != g {
		t.Error("a refused grant replaced the stored one")
	}
}

func TestSignerWithoutGrant(t *testing.T) {
	sec := secrets()
	if _, err := Signer(sec, "srv1", now); codeOf(err) != apperr.ConnAccessExpired {
		t.Errorf("no key: %v", err)
	}
	if _, err := MemberKey(sec, "srv1", rand.Reader); err != nil {
		t.Fatal(err)
	}
	if _, err := Signer(sec, "srv1", now); codeOf(err) != apperr.ConnAccessExpired {
		t.Errorf("no certificate: %v", err)
	}
}
