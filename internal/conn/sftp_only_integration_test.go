//go:build integration

package conn_test

import (
	"io"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/testsshd"
)

// The Docker server at :2224 is ForceCommand internal-sftp. Files can read
// it, and Davish's client for commands is refused before a session is asked
// for. A direct exec against the same server fails too, so the fixture
// really has no shell.
func TestSFTPOnlyAgainstInternalSFTP(t *testing.T) {
	m, id := testsshd.ConnectSFTP(t)

	sc, err := m.SFTP(id)
	if err != nil {
		t.Fatal(err)
	}
	f, err := sc.Open("/home/sftp/keep/stay.txt")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(f)
	f.Close() //nolint:errcheck // test read
	if err != nil || string(body) != "stay\n" {
		t.Fatalf("read %q, %v", body, err)
	}
	up, err := sc.Create("/home/sftp/keep/uploaded.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(up, "up\n"); err != nil {
		t.Fatal(err)
	}
	if err := up.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := m.Client(id); code(err) != apperr.SFTPOnly {
		t.Fatalf("Client = %v, want SFTP_ONLY", err)
	}

	// The server itself refuses a command. If Davish had run one, this
	// marker would exist; it must not, and a direct exec must fail.
	raw := dialTest(t)
	sess, err := raw.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	err = sess.Run("touch /home/sftp/keep/ran")
	sess.Close() //nolint:errcheck // the command was refused
	if err == nil {
		t.Fatal("internal-sftp ran a shell command")
	}
	if _, err := sc.Stat("/home/sftp/keep/ran"); err == nil {
		t.Fatal("a command created a file on the SFTP-only server")
	}
}

func dialTest(t *testing.T) *ssh.Client {
	t.Helper()
	key, err := os.ReadFile(testsshd.KeyPath())
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ssh.Dial("tcp", net.JoinHostPort(testsshd.Host, strconv.Itoa(testsshd.PortSFTP)), &ssh.ClientConfig{
		User:            testsshd.UserSFTP,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.FixedHostKey(testsshd.HostKey(t)),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() }) //nolint:errcheck // test cleanup
	return c
}
