//go:build integration

package conn_test

import (
	"context"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/fs"
	"davish/internal/testsshd"
)

// The Docker server at :2224 only runs sftp-server (a forced command in
// authorized_keys). Files can read it, and Davish's client for commands is
// refused before a session is asked for. A direct exec against the same
// server leaves no trace, so the fixture really has no shell.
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

	// The server itself never runs a command: the forced command in
	// authorized_keys starts sftp-server in its place, which sees no SFTP
	// on stdin and exits 0. So the exec's result says nothing; the marker
	// file is the check.
	raw := dialTest(t)
	sess, err := raw.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	_ = sess.Run("touch /home/sftp/keep/ran")
	sess.Close() //nolint:errcheck,gosec // sftp-server ran in its place
	if _, err := sc.Stat("/home/sftp/keep/ran"); err == nil {
		t.Fatal("a command created a file on the SFTP-only server")
	}

	// Delete goes through the SFTP subsystem, the same path Files uses.
	// A runner that is called means a shell was asked for.
	files := fs.New(m, forbidRun{t}, testsshd.Quiet())
	ctx := context.Background()
	note := "/home/sftp/keep/gone-" + strconv.FormatInt(time.Now().UnixNano(), 36) + ".txt"
	created, err := sc.Create(note)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(created, "bye\n"); err != nil {
		t.Fatal(err)
	}
	if err := created.Close(); err != nil {
		t.Fatal(err)
	}
	plan, err := files.PlanRemove(ctx, id, note)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plan.Command, "sftp remove ") || plan.Sudo != "" {
		t.Fatalf("file plan = %+v", plan)
	}
	if err := files.Remove(ctx, id, note, plan.Command); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Lstat(note); !os.IsNotExist(err) {
		t.Fatalf("deleted file still there: %v", err)
	}

	// A folder that still has something in it is refused. Walking its names
	// could follow a link swapped in during the delete.
	dir := "/home/sftp/keep/box-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := sc.Mkdir(dir); err != nil {
		t.Fatal(err)
	}
	inner, err := sc.Create(dir + "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(inner, "a\n"); err != nil {
		t.Fatal(err)
	}
	if err := inner.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = files.PlanRemove(ctx, id, dir); code(err) != apperr.SFTPDirNotEmpty {
		t.Fatalf("non-empty dir = %v, want SFTP_DIR_NONEMPTY", err)
	}
	if _, err := sc.Lstat(dir + "/a.txt"); err != nil {
		t.Fatalf("refusing the folder removed a file: %v", err)
	}

	empty := dir + "-empty"
	if err := sc.Mkdir(empty); err != nil {
		t.Fatal(err)
	}
	plan, err = files.PlanRemove(ctx, id, empty)
	if err != nil {
		t.Fatal(err)
	}
	if plan.NonEmpty || !strings.HasPrefix(plan.Command, "sftp rmdir ") {
		t.Fatalf("empty directory plan = %+v", plan)
	}
	if err := files.Remove(ctx, id, empty, plan.Command); err != nil {
		t.Fatal(err)
	}
	if _, err := sc.Lstat(empty); !os.IsNotExist(err) {
		t.Fatalf("deleted directory still there: %v", err)
	}
	if _, err := sc.Lstat("/home/sftp/keep/stay.txt"); err != nil {
		t.Fatalf("a file outside the directory was removed: %v", err)
	}
}

// forbidRun fails the test if a file operation tries to run a command.
type forbidRun struct{ t *testing.T }

func (f forbidRun) RunLine(context.Context, string, string, string) (audit.Result, error) {
	f.t.Helper()
	f.t.Fatal("an SFTP-only file operation ran a command")
	return audit.Result{}, nil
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
