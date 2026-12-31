//go:build integration

package access

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"davish/internal/testsshd"
)

// The access user's limits, checked from inside its own session with plain
// ssh, not through Davish (threat E1).
func TestAccessUserOnRealServer(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() {
		cleanSetup(t)
		rootSh(t, `rm -rf /srv/itest /var/www/itest /home/davish-itest`)
	})
	rootSh(t, `mkdir -p /srv/itest/share/sub /srv/itest/private /var/www/itest
echo shared > /srv/itest/share/sub/readme.txt && chmod 640 /srv/itest/share/sub/readme.txt
echo secret > /srv/itest/private/notes && chmod 700 /srv/itest/private
echo DB_PASSWORD=x > /var/www/itest/.env && chmod 644 /var/www/itest/.env
echo DB_PASSWORD=x > /var/www/itest/.env.hidden && chmod 600 /var/www/itest/.env.hidden
setfacl -m u:tester:rX /srv/itest/share`)
	m, k, id := sudoer(t)
	ctx := context.Background()
	ca, cas := caKeys(t)
	if err := setUp(t, m, k, id, cas, m); err != nil {
		t.Fatal(err)
	}

	// D4: the scan lists the world-readable .env, not the 0600 one.
	sc, err := ScanServer(ctx, k, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sc.Secrets, "/var/www/itest/.env") || slices.Contains(sc.Secrets, "/var/www/itest/.env.hidden") || !sc.ACL {
		t.Errorf("scan %+v", sc)
	}

	u := UserSpec{Name: itUser, Server: "00000000000000a1", Folders: []string{"/srv/itest/share"}}
	plan, err := PlanUser(u, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateUser(ctx, k, id, u, false, plan.Create.Command); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := CreateUser(ctx, k, id, u, false, plan.Create.Command); err == nil {
		t.Error("the same account was created twice")
	}

	s := setup{ca: ca, server: u.Server}
	mk := newMember(t)
	c, err := dial(t, itUser, withCert(t, mk, s.cert(t, mk, s.server, time.Now(), time.Hour)))
	if err != nil {
		t.Fatalf("certificate login: %v", err)
	}
	defer func() { _ = c.Close() }()
	sh := func(cmd string) (string, error) { return run(t, c, cmd) }
	expect := func(what, cmd string, ok bool) {
		t.Helper()
		out, err := sh(cmd)
		if ok && err != nil {
			t.Errorf("%s: %v %s", what, err, out)
		}
		if !ok && err == nil {
			t.Errorf("%s: allowed (%s)", what, out)
		}
	}
	// D3: only its own group, no sudo.
	if out, _ := sh("id -Gn"); out != itUser {
		t.Errorf("D3 groups %q", out)
	}
	expect("D3 sudo", "sudo -n true", false)
	// The shared folder reads, recursively; it does not write; the folder
	// beside it stays closed.
	expect("read shared", "cat /srv/itest/share/sub/readme.txt", true)
	expect("write shared", "touch /srv/itest/share/new", false)
	expect("read private", "cat /srv/itest/private/notes", false)
	// D7: no cron. D9: the process limit. D11: no writing logs.
	expect("D7 crontab", "echo '* * * * * true' | crontab -", false)
	if out, _ := sh("ulimit -u"); out != "256" {
		t.Errorf("D9 ulimit -u = %q", out)
	}
	expect("D11 write log", "echo x >> /var/log/syslog", false)
	expect("D11 journal", "journalctl -n 1 --no-pager -q -u ssh | grep -q .", false)

	// D7: a background process that outlives the session, and a file in
	// the home folder.
	if _, err := sh("nohup sleep 300 >/dev/null 2>&1 & echo started; echo mine > ~/mine.txt"); err != nil {
		t.Fatal(err)
	}
	_ = c.Close()

	r, err := ListRemoval(ctx, k, id, itUser)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Account || !r.Principal || !slices.Equal(r.Folders, []string{"/srv/itest/share"}) || len(r.Processes) == 0 ||
		len(r.Deny) == 0 || !r.Limits || r.Home != "used" {
		t.Errorf("listed %+v", r)
	}
	uid := testsshd.Run(t, m, id, "id -u "+itUser)
	kept, err := RemoveUser(ctx, k, id, itUser, false, plan.Remove.Command)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if kept != "/home/"+itUser {
		t.Errorf("kept home %q", kept)
	}
	// D12: what Davish added is gone; the folder's files, the other ACL
	// entry and the used home folder stay.
	// Checked as root: the home folder is 0750.
	check := func(what, cmd, want string) {
		t.Helper()
		res, err := k.Run(ctx, id, app, cmd, nil)
		if got := strings.TrimSpace(string(res.Stdout)); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", what, got, err, want)
		}
	}
	check("account", "getent passwd "+itUser+" >/dev/null && echo yes || echo no", "no")
	check("process", "pgrep -U "+uid+" >/dev/null && echo yes || echo no", "no")
	check("principal", "[ -e "+Principals+"/"+itUser+" ] && echo yes || echo no", "no")
	check("cron.deny", "grep -cx "+itUser+" /etc/cron.deny || true", "0")
	check("our acl", "getfacl -R -p /srv/itest/share 2>/dev/null | grep -cE '^(default:)?user:("+itUser+"|"+uid+"):' || true", "0")
	check("other acl", "getfacl -p /srv/itest/share 2>/dev/null | grep -c '^user:tester:'", "1")
	check("files", "ls /srv/itest/share/sub", "readme.txt")
	check("home", "[ -f /home/"+itUser+"/mine.txt ] && echo yes || echo no", "yes")

	// Removing it again says there is no such account.
	if _, err := RemoveUser(ctx, k, id, itUser, false, plan.Remove.Command); err == nil {
		t.Error("removing a missing account succeeded")
	}
	// A certificate for it no longer logs in.
	if c, err := dial(t, itUser, withCert(t, mk, s.cert(t, mk, s.server, time.Now(), time.Hour))); err == nil {
		_ = c.Close()
		t.Error("a certificate logs in after removal")
	}
}

// A plain home folder (only what useradd put there) is removed with the
// account.
func TestPlainHomeRemoved(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	m, k, id := sudoer(t)
	ctx := context.Background()
	_, cas := caKeys(t)
	if err := setUp(t, m, k, id, cas, m); err != nil {
		t.Fatal(err)
	}
	u := UserSpec{Name: itUser, Server: "00000000000000a1"}
	plan, err := PlanUser(u, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateUser(ctx, k, id, u, false, plan.Create.Command); err != nil {
		t.Fatal(err)
	}
	kept, err := RemoveUser(ctx, k, id, itUser, false, plan.Remove.Command)
	if err != nil || kept != "" {
		t.Fatalf("remove: %q %v", kept, err)
	}
	if testsshd.Run(t, m, id, "[ -d /home/"+itUser+" ] && echo yes || echo no") != "no" {
		t.Error("the plain home folder is still there")
	}
}
