package access

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/store"
)

const (
	server = "0123456789abcdef"
	other  = "fedcba9876543210"
	reqID  = "00112233445566778899aabbccddeeff"
)

var now = time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

type memKeyring map[string]string

func (k memKeyring) Set(s, u, v string) error { k[s+"\x00"+u] = v; return nil }
func (k memKeyring) Get(s, u string) (string, error) {
	v, ok := k[s+"\x00"+u]
	if !ok {
		return "", store.ErrNoSecret
	}
	return v, nil
}
func (k memKeyring) Delete(s, u string) error { delete(k, s+"\x00"+u); return nil }

func edKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func newTestCA(t *testing.T) *CA {
	t.Helper()
	ca, err := CreateCA(memKeyring{}, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return ca
}

func member(t *testing.T) string {
	t.Helper()
	return ssh.FingerprintSHA256(edKey(t))
}

func request(t *testing.T) Request {
	t.Helper()
	return Request{ID: reqID, Member: member(t), User: "davish-intern", Server: server, Key: edKey(t)}
}

// verifier accepts certificates as sshd configured by the spec would: user
// certificates signed by this CA, for the principal asked, inside their
// validity. ssh.CertChecker.CheckCert checks all but the authority, which
// Authenticate checks; it is checked here first.
type verifier struct {
	ca *CA
	at time.Time
}

func checker(ca *CA, at time.Time) verifier { return verifier{ca, at} }

func (v verifier) CheckCert(principal string, cert *ssh.Certificate) error {
	if string(cert.SignatureKey.Marshal()) != string(v.ca.PublicKey().Marshal()) {
		return errors.New("not signed by this CA")
	}
	c := &ssh.CertChecker{Clock: func() time.Time { return v.at }}
	return c.CheckCert(principal, cert)
}

func TestSignMakesWhatTheSpecSays(t *testing.T) {
	ca := newTestCA(t)
	r := request(t)
	cert, err := Sign(ca.Signer(), r, now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if cert.CertType != ssh.UserCert {
		t.Errorf("type %d", cert.CertType)
	}
	if want := []string{"davish-intern@" + server}; len(cert.ValidPrincipals) != 1 || cert.ValidPrincipals[0] != want[0] {
		t.Errorf("principals %v", cert.ValidPrincipals)
	}
	if cert.KeyId != "davish:"+r.Member+":"+reqID {
		t.Errorf("key id %q", cert.KeyId)
	}
	if len(cert.CriticalOptions) != 0 {
		t.Errorf("critical options %v", cert.CriticalOptions)
	}
	if len(cert.Extensions) != 1 || cert.Extensions["permit-pty"] != "" {
		t.Errorf("extensions %v", cert.Extensions)
	}
	if got := time.Unix(int64(cert.ValidAfter), 0); !got.Equal(now.Add(-Backdate)) { //nolint:gosec // test time
		t.Errorf("valid after %v", got)
	}
	if got := time.Unix(int64(cert.ValidBefore), 0); !got.Equal(now.Add(DefaultDuration)) { //nolint:gosec // test time
		t.Errorf("valid before %v", got)
	}
	if cert.Serial == 0 {
		t.Error("serial 0")
	}
	if err := checker(ca, now).CheckCert("davish-intern@"+server, cert); err != nil {
		t.Errorf("a fresh certificate is refused: %v", err)
	}
}

// A1: the duration is capped whatever is asked, and an expired certificate
// is refused.
func TestDurationIsCapped(t *testing.T) {
	ca := newTestCA(t)
	cases := []struct {
		ask, want time.Duration
	}{
		{0, DefaultDuration},
		{time.Minute, MinDuration},
		{2 * time.Hour, 2 * time.Hour},
		{48 * time.Hour, MaxDuration},
		{1<<63 - 1, MaxDuration},
	}
	for _, c := range cases {
		r := request(t)
		r.Duration = c.ask
		cert, err := Sign(ca.Signer(), r, now, rand.Reader)
		if err != nil {
			t.Fatalf("%v: %v", c.ask, err)
		}
		if got := time.Unix(int64(cert.ValidBefore), 0).Sub(now); got != c.want { //nolint:gosec // test time
			t.Errorf("asked %v, got %v, want %v", c.ask, got, c.want)
		}
	}
	r := request(t)
	r.Duration = -time.Hour
	if _, err := Sign(ca.Signer(), r, now, rand.Reader); !errors.Is(err, ErrDuration) {
		t.Errorf("negative duration: %v", err)
	}
	cert, err := Sign(ca.Signer(), request(t), now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := checker(ca, now.Add(DefaultDuration+time.Second)).CheckCert("davish-intern@"+server, cert); err == nil {
		t.Error("an expired certificate is accepted")
	}
}

// A1, E4: editing any signed field breaks the CA signature.
func TestTamperedCertificateIsRefused(t *testing.T) {
	ca := newTestCA(t)
	edits := map[string]func(*ssh.Certificate){
		"valid before": func(c *ssh.Certificate) { c.ValidBefore += 3600 * 24 },
		"key id":       func(c *ssh.Certificate) { c.KeyId = "davish:someone-else" },
		"principal":    func(c *ssh.Certificate) { c.ValidPrincipals = []string{"root"} },
		"extension":    func(c *ssh.Certificate) { c.Extensions["permit-port-forwarding"] = "" },
	}
	for name, edit := range edits {
		cert, err := Sign(ca.Signer(), request(t), now, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		edit(cert)
		principal := "davish-intern@" + server
		if name == "principal" {
			principal = "root"
		}
		if err := checker(ca, now).CheckCert(principal, cert); err == nil {
			t.Errorf("%s: a tampered certificate is accepted", name)
		}
	}
}

// A2, C6: only access users get certificates; root and bad names do not.
func TestOnlyAccessUsers(t *testing.T) {
	ca := newTestCA(t)
	for _, u := range []string{
		"root", "tester", "davish-", "davish-a", "davish-Intern", "davish-1x",
		"davish-intern;rm", "davish-intern root", "davish-in\ntern", "davish-abcdefghijklmnopqrstuv",
		"xdavish-intern", "davish-intern\x00",
	} {
		r := request(t)
		r.User = u
		if _, err := Sign(ca.Signer(), r, now, rand.Reader); !errors.Is(err, ErrUser) {
			t.Errorf("user %q: %v", u, err)
		}
	}
	for _, u := range []string{"davish-ab", "davish-intern", "davish-a-1", "davish-abcdefghijklmnopqrstu"} {
		if !ValidUser(u) {
			t.Errorf("user %q refused", u)
		}
	}
}

// A3: a certificate names one server; another server's principal does not
// match it.
func TestBoundToOneServer(t *testing.T) {
	ca := newTestCA(t)
	cert, err := Sign(ca.Signer(), request(t), now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := checker(ca, now).CheckCert("davish-intern@"+other, cert); err == nil {
		t.Error("server A's certificate is accepted for server B")
	}
	if err := checker(ca, now).CheckCert("davish-intern", cert); err == nil {
		t.Error("the bare user name is accepted as the principal")
	}
	for _, s := range []string{"", "0123", "0123456789ABCDEF", "0123456789abcdeg", "0123456789abcdef0", "../../etc/passwd"} {
		r := request(t)
		r.Server = s
		if _, err := Sign(ca.Signer(), r, now, rand.Reader); !errors.Is(err, ErrServer) {
			t.Errorf("server %q: %v", s, err)
		}
	}
}

// A4: another CA's certificate is refused.
func TestOtherCAIsRefused(t *testing.T) {
	ours, theirs := newTestCA(t), newTestCA(t)
	cert, err := Sign(theirs.Signer(), request(t), now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := checker(ours, now).CheckCert("davish-intern@"+server, cert); err == nil {
		t.Error("a certificate by an unknown CA is accepted")
	}
}

// A5: member key types.
func TestMemberKeyTypes(t *testing.T) {
	ca := newTestCA(t)
	mk := func(k any) ssh.PublicKey {
		t.Helper()
		p, err := ssh.NewPublicKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	ecP256, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecP384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	rsa2048, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsa3072, _ := rsa.GenerateKey(rand.Reader, 3072)
	inner, err := Sign(ca.Signer(), request(t), now, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		key  ssh.PublicKey
		ok   bool
	}{
		{"ed25519", edKey(t), true},
		{"ecdsa p256", mk(&ecP256.PublicKey), true},
		{"ecdsa p384", mk(&ecP384.PublicKey), false},
		{"rsa 2048", mk(&rsa2048.PublicKey), false},
		{"rsa 3072", mk(&rsa3072.PublicKey), true},
		{"certificate", inner, false},
		{"none", nil, false},
	}
	for _, c := range cases {
		r := request(t)
		r.Key = c.key
		_, err := Sign(ca.Signer(), r, now, rand.Reader)
		if c.ok && err != nil {
			t.Errorf("%s refused: %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, ErrKeyType) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestRequestFields(t *testing.T) {
	ca := newTestCA(t)
	for _, id := range []string{"", "0011", strings.Repeat("A", 32), strings.Repeat("0", 33), "davish:x"} {
		r := request(t)
		r.ID = id
		if _, err := Sign(ca.Signer(), r, now, rand.Reader); !errors.Is(err, ErrRequestID) {
			t.Errorf("id %q: %v", id, err)
		}
	}
	for _, m := range []string{"", "MD5:aa", "SHA256:short", "SHA256:" + strings.Repeat("a", 42) + ":", "SHA256:" + strings.Repeat("a", 44)} {
		r := request(t)
		r.Member = m
		if _, err := Sign(ca.Signer(), r, now, rand.Reader); !errors.Is(err, ErrMember) {
			t.Errorf("member %q: %v", m, err)
		}
	}
}

// A11: serials are random and distinct.
func TestSerialsDiffer(t *testing.T) {
	ca := newTestCA(t)
	seen := map[uint64]bool{}
	for range 200 {
		cert, err := Sign(ca.Signer(), request(t), now, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if seen[cert.Serial] {
			t.Fatalf("serial %d twice", cert.Serial)
		}
		seen[cert.Serial] = true
	}
	if _, err := randomSerial(strings.NewReader(strings.Repeat("\x00", 64))); err == nil {
		t.Error("a zero-only source gives a serial")
	}
}

func TestCAKeychain(t *testing.T) {
	kr := memKeyring{}
	if _, err := LoadCA(kr); !errors.Is(err, ErrNoCA) {
		t.Fatalf("no CA: %v", err)
	}
	made, err := CreateCA(kr, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateCA(kr, rand.Reader); err == nil {
		t.Error("an existing CA is replaced")
	}
	loaded, err := LoadCA(kr)
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded.PublicKey().Marshal()) != string(made.PublicKey().Marshal()) {
		t.Error("the loaded CA differs")
	}
	kr[keyService+"\x00"+keyCA] = "not base64!"
	if _, err := LoadCA(kr); err == nil || strings.Contains(err.Error(), "not base64") {
		t.Errorf("damaged CA: %v", err)
	}
}

func TestRevocationSpec(t *testing.T) {
	got := RevocationSpec([]uint64{9, 0, 18446744073709551615, 9, 2})
	want := "serial: 2\nserial: 9\nserial: 18446744073709551615\n"
	if got != want {
		t.Errorf("got %q", got)
	}
	if RevocationSpec(nil) != "" {
		t.Error("empty input gives a spec")
	}
}
