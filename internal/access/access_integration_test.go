//go:build integration

package access

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/testsshd"
)

// These tests run the certificates Sign makes against the real sshd of the
// test container, configured by hand as section 3.1 of docs/access-spec.md
// says (the setup code is a later slice). Each threat they cover is named.

const itUser = "davish-itest"

// The drop-in of spec 3.1. The test container limits logins with
// AllowUsers, which sshd adds up across lines, so access users are allowed
// with one more line, as the setup does on such a server.
const dropIn = `TrustedUserCAKeys /etc/ssh/davish/ca.pub
AuthorizedPrincipalsFile /etc/ssh/davish/principals/%u
RevokedKeys /etc/ssh/davish/revoked.krl
AllowUsers davish-*

Match User davish-*
    AuthorizedKeysFile none
    PasswordAuthentication no
    KbdInteractiveAuthentication no
    AllowTcpForwarding no
    AllowAgentForwarding no
    AllowStreamLocalForwarding no
    X11Forwarding no
    PermitTunnel no
    PermitUserRC no
`

type setup struct {
	ca     *CA
	server string
}

func rootSh(t *testing.T, script string) {
	t.Helper()
	testsshd.Exec(t, "sh", "-ec", script)
}

func configure(t *testing.T) setup {
	t.Helper()
	ca, err := CreateCA(memKeyring{}, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := setup{ca: ca, server: "00000000000000a1"}
	principal, err := Principal(itUser, s.server)
	if err != nil {
		t.Fatal(err)
	}
	caLine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))
	t.Cleanup(func() {
		rootSh(t, `rm -f /etc/ssh/sshd_config.d/50-davish-access.conf
systemctl reload ssh
pkill -KILL -u `+itUser+` || true
for i in $(seq 50); do pgrep -u `+itUser+` >/dev/null || break; sleep 0.1; done
userdel `+itUser+`
rm -rf /etc/ssh/davish /home/`+itUser)
	})
	rootSh(t, fmt.Sprintf(`id %[1]s >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --user-group %[1]s
usermod -p '*' %[1]s
mkdir -p /etc/ssh/davish/principals
echo '%[2]s' > /etc/ssh/davish/ca.pub
echo '%[3]s' > /etc/ssh/davish/principals/%[1]s
ssh-keygen -q -k -f /etc/ssh/davish/revoked.krl
chmod 755 /etc/ssh/davish /etc/ssh/davish/principals
chmod 644 /etc/ssh/davish/ca.pub /etc/ssh/davish/principals/%[1]s /etc/ssh/davish/revoked.krl
cat > /etc/ssh/sshd_config.d/50-davish-access.conf <<'EOF'
%[4]sEOF
sshd -t
systemctl reload ssh`, itUser, caLine, principal, dropIn))
	waitSSHD(t)
	return s
}

// waitSSHD waits until sshd answers again after a reload.
func waitSSHD(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(testsshd.Host, fmt.Sprint(testsshd.Port)), time.Second)
		if err == nil {
			_ = c.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("sshd did not come back: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

type memberKey struct {
	signer ssh.Signer
}

func newMember(t *testing.T) memberKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return memberKey{s}
}

func (s setup) cert(t *testing.T, m memberKey, server string, at time.Time, d time.Duration) *ssh.Certificate {
	t.Helper()
	cert, err := Sign(s.ca.Signer(), Request{
		ID: reqID, Member: ssh.FingerprintSHA256(m.signer.PublicKey()),
		User: itUser, Server: server, Key: m.signer.PublicKey(), Duration: d,
	}, at, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func dial(t *testing.T, user string, auth ssh.Signer) (*ssh.Client, error) {
	t.Helper()
	return ssh.Dial("tcp", net.JoinHostPort(testsshd.Host, fmt.Sprint(testsshd.Port)), &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(auth)},
		HostKeyCallback: ssh.FixedHostKey(testsshd.HostKey(t)),
		Timeout:         10 * time.Second,
	})
}

func withCert(t *testing.T, m memberKey, cert *ssh.Certificate) ssh.Signer {
	t.Helper()
	s, err := ssh.NewCertSigner(cert, m.signer)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func run(t *testing.T, c *ssh.Client, cmd string) (string, error) {
	t.Helper()
	sess, err := c.NewSession()
	if err != nil {
		return "", err
	}
	defer func() { _ = sess.Close() }()
	out, err := sess.CombinedOutput(cmd)
	return strings.TrimSpace(string(out)), err
}

func mustRefuse(t *testing.T, what string, c *ssh.Client, err error) {
	t.Helper()
	if err == nil {
		_ = c.Close()
		t.Errorf("%s: the login was accepted", what)
	}
}

func TestCertificateAgainstRealSSHD(t *testing.T) {
	s := configure(t)
	m := newMember(t)
	start := time.Now()

	// A valid certificate opens the access user, which has no sudo and
	// no group but its own (D3 is the setup's own check later; here the
	// user is made plain).
	c, err := dial(t, itUser, withCert(t, m, s.cert(t, m, s.server, start, time.Hour)))
	if err != nil {
		t.Fatalf("a valid certificate is refused: %v", err)
	}
	if out, err := run(t, c, "id -un; id -Gn"); err != nil || out != itUser+"\n"+itUser {
		t.Errorf("id: %q %v", out, err)
	}

	// D2: no port forwarding, even with a valid certificate.
	if conn, err := c.Dial("tcp", "127.0.0.1:22"); err == nil {
		_ = conn.Close()
		t.Error("D2: TCP forwarding is allowed")
	}
	_ = c.Close()

	// A1: an expired certificate.
	old := s.cert(t, m, s.server, start.Add(-3*time.Hour), time.Hour)
	c, err = dial(t, itUser, withCert(t, m, old))
	mustRefuse(t, "A1 expired", c, err)

	// A3: a certificate for another server's principal.
	c, err = dial(t, itUser, withCert(t, m, s.cert(t, m, "00000000000000b2", start, time.Hour)))
	mustRefuse(t, "A3 other server", c, err)

	// A2: the certificate for the access user does not open another user,
	// and a certificate naming root does not either (root has no
	// principals file; Sign refuses it, so it is signed here by hand).
	c, err = dial(t, testsshd.User, withCert(t, m, s.cert(t, m, s.server, start, time.Hour)))
	mustRefuse(t, "A2 another user", c, err)
	rootCert := &ssh.Certificate{
		Key: m.signer.PublicKey(), Serial: 7, CertType: ssh.UserCert, KeyId: "x",
		ValidPrincipals: []string{"root", testsshd.User},
		ValidAfter:      uint64(start.Add(-time.Minute).Unix()), //nolint:gosec // test time
		ValidBefore:     uint64(start.Add(time.Hour).Unix()),    //nolint:gosec // test time
		Permissions:     ssh.Permissions{Extensions: map[string]string{"permit-pty": ""}},
	}
	if err := rootCert.SignCert(rand.Reader, s.ca.Signer()); err != nil {
		t.Fatal(err)
	}
	c, err = dial(t, testsshd.User, withCert(t, m, rootCert))
	mustRefuse(t, "A2 hand-signed certificate for tester", c, err)

	// A4: another CA.
	other, err := CreateCA(memKeyring{}, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	foreign := setup{ca: other, server: s.server}
	c, err = dial(t, itUser, withCert(t, m, foreign.cert(t, m, s.server, start, time.Hour)))
	mustRefuse(t, "A4 unknown CA", c, err)

	// D1: a key added to the access user's authorized_keys is ignored.
	plain := newMember(t)
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(plain.signer.PublicKey())))
	rootSh(t, fmt.Sprintf(`install -d -o %[1]s -g %[1]s -m 700 /home/%[1]s/.ssh
echo '%[2]s' > /home/%[1]s/.ssh/authorized_keys
chown %[1]s:%[1]s /home/%[1]s/.ssh/authorized_keys
chmod 600 /home/%[1]s/.ssh/authorized_keys`, itUser, line))
	c, err = dial(t, itUser, plain.signer)
	mustRefuse(t, "D1 authorized_keys", c, err)

	// A6: a revoked certificate.
	revoked := s.cert(t, m, s.server, start, time.Hour)
	rootSh(t, fmt.Sprintf(`printf '%s' > /tmp/davish-revoke.spec
ssh-keygen -q -k -u -s /etc/ssh/davish/ca.pub -f /etc/ssh/davish/revoked.krl /tmp/davish-revoke.spec
rm -f /tmp/davish-revoke.spec`, RevocationSpec([]uint64{revoked.Serial})))
	c, err = dial(t, itUser, withCert(t, m, revoked))
	mustRefuse(t, "A6 revoked", c, err)
	// A11: revoking one serial leaves another certificate working.
	c, err = dial(t, itUser, withCert(t, m, s.cert(t, m, s.server, start, time.Hour)))
	if err != nil {
		t.Errorf("A11: another certificate is refused after one revocation: %v", err)
	} else {
		_ = c.Close()
	}

	// C2: the owner's own key still logs in with all of this in place.
	key, err := ssh.ParsePrivateKey(mustRead(t, testsshd.KeyPath()))
	if err != nil {
		t.Fatal(err)
	}
	c, err = dial(t, testsshd.User, key)
	if err != nil {
		t.Fatalf("C2: the owner's key is refused: %v", err)
	}
	_ = c.Close()
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // the test key's fixed path
	if err != nil {
		t.Fatalf("read test key: %v", err)
	}
	return b
}
