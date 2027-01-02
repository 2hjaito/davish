//go:build integration

package access

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

type discardLog struct{}

func (discardLog) Emit(string, any) {}

// sudoer connects as the test container's admin, whose sudo asks for a
// password, as on most servers.
func sudoer(t *testing.T) (*conn.Manager, *sudo.Keeper, string) {
	t.Helper()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discardLog{}))
	k := sudo.New(run)
	if err := k.SetPassword(context.Background(), id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	return m, k, id
}

// cleanSetup puts the container back as it was, whatever a test left.
func cleanSetup(t *testing.T) {
	t.Helper()
	rootSh(t, `rm -f `+DropIn+` `+pending+` /etc/ssh/sshd_config.d/40-other-ca.conf
for u in $(getent passwd | cut -d: -f1 | grep '^davish-'); do pkill -KILL -u "$u" || true; sleep 0.3; userdel "$u"; rm -rf "/home/$u"; done
for g in $(getent group | cut -d: -f1 | grep '^davish-g-'); do groupdel "$g"; done
[ -L `+Dir+` ] && rm -f `+Dir+`
rm -rf `+Dir+` /tmp/davish-link-target
systemctl reload ssh`)
	waitSSHD(t)
}

func caKeys(t *testing.T) (*CA, []ssh.PublicKey) {
	t.Helper()
	ca, err := CreateCA(memKeyring{}, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return ca, []ssh.PublicKey{ca.PublicKey()}
}

func setUp(t *testing.T, _ *conn.Manager, k *sudo.Keeper, id string, cas []ssh.PublicKey, keys KeyChecker) error {
	t.Helper()
	ctx := context.Background()
	st, err := ReadStatus(ctx, k, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanSetup(cas, st, false)
	if err != nil {
		t.Fatal(err)
	}
	return Setup(ctx, k, keys, id, cas, false, plan.Setup.Command, time.Now())
}

func fileExists(t *testing.T, m *conn.Manager, id, p string) bool {
	t.Helper()
	return testsshd.Run(t, m, id, "[ -e "+p+" ] && echo yes || echo no") == "yes"
}

func TestSetupAndRemove(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	m, k, id := sudoer(t)
	ctx := context.Background()

	st, err := ReadStatus(ctx, k, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Blocked) != 0 || !st.AllowUsers || st.Ours {
		t.Fatalf("fresh container: %+v", st)
	}

	ca, cas := caKeys(t)
	if err := setUp(t, m, k, id, cas, m); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if fileExists(t, m, id, pending) {
		t.Error("the rollback marker is still there after a confirmed setup")
	}
	st, err = ReadStatus(ctx, k, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !st.Ours || len(st.Blocked) != 0 || len(st.BadModes) != 0 {
		t.Errorf("after setup: %+v", st)
	}

	// The setup works: an access user made by hand logs in with a
	// certificate, and the owner's key still does (C2).
	s := setup{ca: ca, server: "00000000000000a1"}
	principal, _ := Principal(itUser, s.server)
	rootSh(t, fmt.Sprintf(`useradd --create-home --shell /bin/bash --user-group %[1]s
usermod -p '*' %[1]s
echo '%[2]s' > %[3]s/%[1]s && chmod 644 %[3]s/%[1]s`, itUser, principal, Principals))
	mk := newMember(t)
	c, err := dial(t, itUser, withCert(t, mk, s.cert(t, mk, s.server, time.Now(), time.Hour)))
	if err != nil {
		t.Fatalf("a certificate login after setup: %v", err)
	}
	_ = c.Close()
	if err := m.CheckKeyLogin(ctx, id); err != nil {
		t.Fatalf("C2: the owner's key after setup: %v", err)
	}

	// Remove refuses while access users exist.
	plan, _ := PlanSetup(cas, st, false)
	if err := Remove(ctx, k, id, false, plan.Remove.Command); err == nil {
		t.Error("remove ran with an access user left")
	}
	rootSh(t, `pkill -KILL -u `+itUser+` || true; sleep 0.3; userdel `+itUser+`; rm -rf /home/`+itUser+` `+Principals+`/`+itUser)

	// D12: a file Davish did not write stays, with its folder; the test
	// container's own drop-in stays.
	rootSh(t, `echo keep > `+Dir+`/owner-notes.txt`)
	if err := Remove(ctx, k, id, false, plan.Remove.Command); err != nil {
		t.Fatalf("remove: %v", err)
	}
	for p, want := range map[string]bool{
		DropIn: false, CAFile: false, KRLFile: false,
		Dir + "/owner-notes.txt":                  true,
		"/etc/ssh/sshd_config.d/davish-test.conf": true,
	} {
		if got := fileExists(t, m, id, p); got != want {
			t.Errorf("after remove, %s exists = %v, want %v", p, got, want)
		}
	}
	if err := m.CheckKeyLogin(ctx, id); err != nil {
		t.Errorf("C2: the owner's key after remove: %v", err)
	}
}

// lockedOut lets the key in before the change and refuses it after, as a
// change that locked the owner out would.
type lockedOut struct {
	inner KeyChecker
	calls int
}

func (l *lockedOut) CheckKeyLogin(ctx context.Context, id string) error {
	l.calls++
	if l.calls == 1 {
		return l.inner.CheckKeyLogin(ctx, id)
	}
	return errors.New("refused")
}

// C1: a change after which the key no longer logs in is undone.
func TestSetupUndoneWhenLockedOut(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	m, k, id := sudoer(t)
	_, cas := caKeys(t)
	saved := afterReloadTries
	afterReloadTries = 2
	t.Cleanup(func() { afterReloadTries = saved })

	err := setUp(t, m, k, id, cas, &lockedOut{inner: m})
	if !codeIs(err, apperr.SecKeyLoginLost) {
		t.Fatalf("err = %v", err)
	}
	if fileExists(t, m, id, DropIn) || fileExists(t, m, id, pending) {
		t.Error("the drop-in or the marker is still there after the undo")
	}
	if err := m.CheckKeyLogin(context.Background(), id); err != nil {
		t.Errorf("the owner's key after the undo: %v", err)
	}
}

// C1: when Davish never confirms (the app crashed, the network fell), the
// server undoes the change by itself.
func TestRollbackTimer(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	m, k, id := sudoer(t)
	_, cas := caKeys(t)
	saved := RollbackAfter
	RollbackAfter = 3 * time.Second
	t.Cleanup(func() { RollbackAfter = saved })

	st, err := ReadStatus(context.Background(), k, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// The setup script alone, never confirmed.
	res, err := k.Run(context.Background(), id, app, setupLine(mustLines(cas), st.AllowUsers), nil)
	if err != nil || !strings.Contains(string(res.Stdout), "DAVISH_PENDING") {
		t.Fatalf("setup script: %v %s %s", err, res.Stdout, res.Stderr)
	}
	if !fileExists(t, m, id, DropIn) {
		t.Fatal("no drop-in after the script")
	}
	deadline := time.Now().Add(15 * time.Second)
	for fileExists(t, m, id, DropIn) {
		if time.Now().After(deadline) {
			t.Fatal("the timer did not undo the change")
		}
		time.Sleep(500 * time.Millisecond)
	}
	waitSSHD(t)
	if err := m.CheckKeyLogin(context.Background(), id); err != nil {
		t.Errorf("the owner's key after the timer: %v", err)
	}
}

// C3, C5, C7: what blocks the setup blocks it on the real server, and Setup
// refuses there without writing.
func TestSetupBlocked(t *testing.T) {
	cases := []struct {
		name, prepare, want string
	}{
		{"C3 another CA", `echo 'TrustedUserCAKeys /etc/ssh/other_ca.pub' > /etc/ssh/sshd_config.d/40-other-ca.conf && touch /etc/ssh/other_ca.pub && systemctl reload ssh`, BlockCAExists},
		{"C5 link", `mkdir -p /tmp/davish-link-target && ln -s /tmp/davish-link-target ` + Dir, BlockSymlink},
		{"C7 user", `useradd --no-create-home davish-old`, BlockUsers},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cleanSetup(t)
			t.Cleanup(func() {
				rootSh(t, `rm -f /etc/ssh/other_ca.pub`)
				cleanSetup(t)
			})
			rootSh(t, c.prepare)
			waitSSHD(t)
			m, k, id := sudoer(t)
			st, err := ReadStatus(context.Background(), k, id, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(st.Blocked, c.want) {
				t.Fatalf("blocked %v, want %s", st.Blocked, c.want)
			}
			_, cas := caKeys(t)
			plan, _ := PlanSetup(cas, st, false)
			if err := Setup(context.Background(), k, m, id, cas, false, plan.Setup.Command, time.Now()); err == nil {
				t.Error("setup ran on a blocked server")
			}
			if fileExists(t, m, id, DropIn) {
				t.Error("a blocked setup wrote the drop-in")
			}
			if c.want == BlockSymlink && testsshd.Run(t, m, id, "ls -A /tmp/davish-link-target | wc -l") != "0" {
				t.Error("C5: something was written through the link")
			}
		})
	}
}

// A command that no longer matches the server's state is refused.
func TestSetupStaleCommand(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	m, k, id := sudoer(t)
	_, cas := caKeys(t)
	_, other := caKeys(t)
	st, _ := ReadStatus(context.Background(), k, id, time.Now())
	plan, _ := PlanSetup(other, st, false)
	err := Setup(context.Background(), k, m, id, cas, false, plan.Setup.Command, time.Now())
	if !codeIs(err, apperr.FSStale) {
		t.Errorf("err = %v", err)
	}
}

func codeIs(err error, c apperr.Code) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == c
}
