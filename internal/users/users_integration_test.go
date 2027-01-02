//go:build integration

package users

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/audit"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

type discardLog struct{}

func (discardLog) Emit(string, any) {}

// sh runs a script as root in the test container and returns its output.
func sh(t *testing.T, script string) string {
	t.Helper()
	compose := filepath.Join(testsshd.Root(), "test", "sshd", "compose.yml")
	out, err := exec.Command("docker", "compose", "-f", compose, "exec", "-T", "sshd", "sh", "-ec", script).CombinedOutput() //nolint:gosec // fixed test command
	if err != nil {
		t.Fatalf("exec in test sshd: %v\n%s", err, out)
	}
	return string(out)
}

func service(t *testing.T) (*Service, string) {
	t.Helper()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	k := sudo.New(audit.NewRunner(audit.SSHSource(m), audit.New(discardLog{})))
	if err := k.SetPassword(context.Background(), id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	return New(k), id
}

// others is what must not change: the accounts that were there, their
// groups and keys, and the group file apart from Davish's own lines.
const others = `for u in tester sudoer; do getent passwd "$u"; id -Gn "$u"; sha256sum "/home/$u/.ssh/authorized_keys" 2>/dev/null || true; done
getent group | grep -v -e '^itu-' -e '^davish-users:' | sort`

func clean(t *testing.T) {
	sh(t, `for u in itu-hood itu-grp itu-skel; do pkill -KILL -u "$u" 2>/dev/null || true; userdel -r "$u" 2>/dev/null || true; done
groupdel itu-grp 2>/dev/null || true
rm -rf /etc/skel/.ssh /tmp/itu-victim
getent group davish-users | grep -q ':$' && groupdel davish-users || true`)
}

func signer(t *testing.T) (ssh.Signer, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(s.PublicKey()))) + " hood@laptop"
}

func TestCreateOnRealServer(t *testing.T) {
	clean(t)
	t.Cleanup(func() { clean(t) })
	before := sh(t, others)
	s, id := service(t)
	ctx := context.Background()

	key, line := signer(t)
	sp := Spec{Name: "itu-hood", Key: line, Expires: time.Now().AddDate(0, 1, 0).Format("2006-01-02")}
	p, err := s.PlanCreate(ctx, id, sp)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatalf("create: %v", err)
	}

	ls, err := s.List(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	us := ls.Users
	var got *User
	for i := range us {
		if us[i].Name == "itu-hood" {
			got = &us[i]
		}
		if us[i].Name == testsshd.User && us[i].Davish {
			t.Error("an account Davish did not make is marked as Davish's")
		}
	}
	if got == nil || !got.Davish || got.Keys != 1 || !got.Locked || got.Expires != sp.Expires || got.Shell != "/bin/bash" {
		t.Fatalf("listed %+v", got)
	}
	// The test sshd allows only tester and sudoer: the list says so.
	if got.Login != "no" {
		t.Errorf("login %q with AllowUsers %v", got.Login, ls.AllowUsers)
	}
	sh(t, `echo 'AllowUsers itu-hood' > /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)
	t.Cleanup(func() { sh(t, `rm -f /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`) })
	if perm := strings.TrimSpace(sh(t, `stat -c '%a %U' /home/itu-hood/.ssh /home/itu-hood/.ssh/authorized_keys`)); perm != "700 itu-hood\n600 itu-hood" {
		t.Errorf("modes %q", perm)
	}

	// The key logs in; the account has no password to try.
	c, err := ssh.Dial("tcp", net.JoinHostPort(testsshd.Host, fmt.Sprint(testsshd.Port)), &ssh.ClientConfig{
		User: "itu-hood", Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyCallback: ssh.FixedHostKey(testsshd.HostKey(t)), Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("key login: %v", err)
	}
	_ = c.Close()

	if err := s.Create(ctx, id, sp, p.Command); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second create: %v", err)
	}

	if after := sh(t, others); after != before {
		t.Errorf("other accounts changed:\n%s\n---\n%s", before, after)
	}
}

func TestCreateStopsOnATakenGroupName(t *testing.T) {
	clean(t)
	t.Cleanup(func() { clean(t) })
	sh(t, `groupadd itu-grp`)
	before := sh(t, others+`; getent group itu-grp`)
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-grp"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err == nil || !strings.Contains(err.Error(), "group") {
		t.Fatalf("create over a group: %v", err)
	}
	if out := sh(t, `getent passwd itu-grp || echo none`); strings.TrimSpace(out) != "none" {
		t.Errorf("account made: %s", out)
	}
	if after := sh(t, others+`; getent group itu-grp`); after != before {
		t.Errorf("groups changed:\n%s\n---\n%s", before, after)
	}
}

// A .ssh link in /etc/skel would make the key write land elsewhere: the
// create stops, undoes the account, and the link's target is untouched.
func TestCreateUndoesOnALinkInSkel(t *testing.T) {
	clean(t)
	t.Cleanup(func() { clean(t) })
	sh(t, `mkdir -p /tmp/itu-victim && echo keep > /tmp/itu-victim/authorized_keys && ln -s /tmp/itu-victim /etc/skel/.ssh`)
	before := sh(t, others)
	s, id := service(t)
	ctx := context.Background()
	_, line := signer(t)
	sp := Spec{Name: "itu-skel", Key: line}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err == nil {
		t.Fatal("created through a link")
	}
	if out := strings.TrimSpace(sh(t, `getent passwd itu-skel || echo none; [ -e /home/itu-skel ] && echo home || echo nohome; cat /tmp/itu-victim/authorized_keys`)); out != "none\nnohome\nkeep" {
		t.Errorf("after undo: %q", out)
	}
	if after := sh(t, others); after != before {
		t.Errorf("other accounts changed:\n%s\n---\n%s", before, after)
	}
}
