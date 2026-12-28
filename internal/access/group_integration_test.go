//go:build integration

package access

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

const itGroup = "davish-g-itest"

// An access group on the test server: a member reads the group's folders,
// folders made later too; removal takes back the group's entries on the
// folders it recorded and nothing else (ADR 0054, threats G2–G5).
func TestAccessGroupOnRealServer(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() {
		cleanSetup(t)
		rootSh(t, `rm -rf /srv/gtest; groupdel gtest-other 2>/dev/null; true`)
	})
	rootSh(t, `rm -rf /srv/gtest; groupdel gtest-other 2>/dev/null || true
mkdir -p /srv/gtest/share/sub /srv/gtest/private /srv/gtest/outside
echo shared > /srv/gtest/share/sub/readme.txt && chmod 640 /srv/gtest/share/sub/readme.txt
echo secret > /srv/gtest/private/notes && chmod 700 /srv/gtest/private
echo out > /srv/gtest/outside/f && chmod 700 /srv/gtest/outside
groupadd gtest-other
setfacl -m g:gtest-other:rX /srv/gtest/share
setfacl -m u:tester:rX /srv/gtest/share`)
	m, k, id := sudoer(t)
	ctx := context.Background()
	ca, cas := caKeys(t)
	if err := setUp(t, m, k, id, cas, m); err != nil {
		t.Fatal(err)
	}
	check := func(what, cmd, want string) {
		t.Helper()
		res, err := k.Run(ctx, id, app, cmd, nil)
		if got := strings.TrimSpace(string(res.Stdout)); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", what, got, err, want)
		}
	}

	g := GroupSpec{Name: itGroup, Folders: []string{"/srv/gtest/share"}}
	gp, err := PlanGroup(g, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetUpGroup(ctx, k, id, g, false, gp.SetUp.Command); err != nil {
		t.Fatalf("set up group: %v", err)
	}
	if err := SetUpGroup(ctx, k, id, g, false, gp.SetUp.Command); err == nil {
		t.Error("the same group was set up twice")
	}
	gid := strings.TrimSpace(rootOut(t, k, id, "getent group "+itGroup+" | cut -d: -f3"))
	// G4 bait: an entry for the group on a folder outside its grants, made
	// by hand; removal must leave it.
	rootSh(t, `setfacl -m g:`+itGroup+`:rX /srv/gtest/outside`)

	// G3: a group Davish did not set up is refused, for joining and removal.
	rootSh(t, `groupadd davish-g-fake`)
	fake := UserSpec{Name: "davish-fake", Server: "00000000000000a1", Group: "davish-g-fake"}
	if fp, err := PlanUser(fake, false); err != nil {
		t.Fatal(err)
	} else if err := CreateUser(ctx, k, id, fake, false, fp.Create.Command); err == nil {
		t.Error("G3: joined a group Davish did not set up")
	}
	if err := RemoveGroup(ctx, k, id, "davish-g-fake", false, form(removeGroupLine("davish-g-fake"), false).Command); err == nil {
		t.Error("removed a group Davish did not set up")
	}
	check("fake user", "getent passwd davish-fake >/dev/null && echo yes || echo no", "no")
	rootSh(t, `groupdel davish-g-fake`)

	u := UserSpec{Name: itUser, Server: "00000000000000a1", Group: itGroup}
	up, err := PlanUser(u, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateUser(ctx, k, id, u, false, up.Create.Command); err != nil {
		t.Fatalf("create member: %v", err)
	}
	// A folder made after the setup is read too (default ACL).
	rootSh(t, `mkdir /srv/gtest/share/later && echo later > /srv/gtest/share/later/f && chmod 640 /srv/gtest/share/later/f`)

	s := setup{ca: ca, server: u.Server}
	mk := newMember(t)
	c, err := dial(t, itUser, withCert(t, mk, s.cert(t, mk, s.server, time.Now(), time.Hour)))
	if err != nil {
		t.Fatalf("certificate login: %v", err)
	}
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
	out, _ := sh("id -Gn")
	got := strings.Fields(out)
	slices.Sort(got)
	if strings.Join(got, " ") != itGroup+" "+itUser {
		t.Errorf("G3 groups %q", out)
	}
	expect("read shared", "cat /srv/gtest/share/sub/readme.txt", true)
	expect("read later", "cat /srv/gtest/share/later/f", true)
	expect("write shared", "touch /srv/gtest/share/new", false)
	expect("read private", "cat /srv/gtest/private/notes", false)
	expect("sudo", "sudo -n true", false)
	_ = c.Close()

	r, err := ListGroupRemoval(ctx, k, id, itGroup)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Group || !slices.Equal(r.Members, []string{itUser}) || !slices.Equal(r.Folders, []string{"/srv/gtest/share"}) {
		t.Errorf("listed %+v", r)
	}
	if err := RemoveGroup(ctx, k, id, itGroup, false, gp.Remove.Command); err == nil {
		t.Error("removed a group that still has a member")
	}
	if _, err := RemoveUser(ctx, k, id, itUser, false, up.Remove.Command); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	if err := RemoveGroup(ctx, k, id, itGroup, false, gp.Remove.Command); err != nil {
		t.Fatalf("remove group: %v", err)
	}

	// G4: our entries on the recorded folder are gone, in every file and
	// the defaults; the other group's, the other user's and the hand-made
	// entry outside the grants stay, and so do the files.
	check("group", "getent group "+itGroup+" >/dev/null && echo yes || echo no", "no")
	check("grants", "[ -e "+grants+"/"+itGroup+" ] && echo yes || echo no", "no")
	check("our acl", "getfacl -R -p -n /srv/gtest/share 2>/dev/null | grep -cE '^(default:)?group:"+gid+":' || true", "0")
	check("other group", "getfacl -p /srv/gtest/share 2>/dev/null | grep -c '^group:gtest-other:'", "1")
	check("other user", "getfacl -p /srv/gtest/share 2>/dev/null | grep -c '^user:tester:'", "1")
	check("outside", "getfacl -p -n /srv/gtest/outside 2>/dev/null | grep -c '^group:"+gid+":'", "1")
	check("files", "ls /srv/gtest/share/sub /srv/gtest/share/later | tr '\\n' ' '", "/srv/gtest/share/later: f  /srv/gtest/share/sub: readme.txt")
}

// rootOut runs cmd as root and returns its output.
func rootOut(t *testing.T, k Runner, id, cmd string) string {
	t.Helper()
	res, err := k.Run(context.Background(), id, app, cmd, nil)
	if err != nil || res.Exit != 0 {
		t.Fatalf("%s: %v %s", cmd, err, res.Stderr)
	}
	return string(res.Stdout)
}

// Changing a group's folders: the status shows the group; a grants file
// changed since the listing stops the change; the change gives the new
// folder and takes back the group's entry on the dropped one only.
func TestAccessGroupChangeOnRealServer(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() {
		cleanSetup(t)
		rootSh(t, `rm -rf /srv/gchg; groupdel gchg-other 2>/dev/null; true`)
	})
	rootSh(t, `rm -rf /srv/gchg; groupdel gchg-other 2>/dev/null || true
mkdir -p /srv/gchg/one/sub /srv/gchg/two
echo a > /srv/gchg/one/sub/f
groupadd gchg-other
setfacl -m g:gchg-other:rX /srv/gchg/one
setfacl -m u:tester:rX /srv/gchg/one`)
	m, k, id := sudoer(t)
	ctx := context.Background()
	_, cas := caKeys(t)
	if err := setUp(t, m, k, id, cas, m); err != nil {
		t.Fatal(err)
	}
	g := GroupSpec{Name: itGroup, Folders: []string{"/srv/gchg/one"}}
	gp, err := PlanGroup(g, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetUpGroup(ctx, k, id, g, false, gp.SetUp.Command); err != nil {
		t.Fatal(err)
	}
	st, err := ReadStatus(ctx, k, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Groups) != 1 || st.Groups[0].Name != itGroup || !slices.Equal(st.Groups[0].Folders, g.Folders) {
		t.Fatalf("status groups %+v", st.Groups)
	}
	gid := strings.TrimSpace(rootOut(t, k, id, "getent group "+itGroup+" | cut -d: -f3"))

	want := GroupSpec{Name: itGroup, Folders: []string{"/srv/gchg/two"}}
	c, err := PlanGroupChange(want, st.Groups[0].Folders, st.Groups[0].Members, false)
	if err != nil {
		t.Fatal(err)
	}
	// Someone edits the grants file after the listing: the change stops.
	rootSh(t, `printf '/srv/gchg/one\n/srv/gchg/two\n' > `+grants+`/`+itGroup)
	if err := ChangeGroup(ctx, k, id, want, c.Old, false, c.Plan.Command); err == nil {
		t.Fatal("a change went ahead on a grants file changed since the listing")
	}
	rootSh(t, `printf '/srv/gchg/one\n' > `+grants+`/`+itGroup)
	if err := ChangeGroup(ctx, k, id, want, c.Old, false, c.Plan.Command); err != nil {
		t.Fatalf("change: %v", err)
	}
	check := func(what, cmd, wantOut string) {
		t.Helper()
		if got := strings.TrimSpace(rootOut(t, k, id, cmd)); got != wantOut {
			t.Errorf("%s: %q, want %q", what, got, wantOut)
		}
	}
	check("dropped", "getfacl -R -p -n /srv/gchg/one 2>/dev/null | grep -cE '^(default:)?group:"+gid+":' || true", "0")
	check("other group", "getfacl -p /srv/gchg/one | grep -c '^group:gchg-other:'", "1")
	check("other user", "getfacl -p /srv/gchg/one | grep -c '^user:tester:'", "1")
	check("added", "getfacl -p /srv/gchg/two | grep -cE '^(default:)?group:"+itGroup+":r-x'", "2")
	check("grants", "cat "+grants+"/"+itGroup, "/srv/gchg/two")
	check("files", "cat /srv/gchg/one/sub/f", "a")
}
