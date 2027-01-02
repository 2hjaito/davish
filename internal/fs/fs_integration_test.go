//go:build integration

package fs_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/fs"
	"davish/internal/shellx"
	"davish/internal/store"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

type keyring map[string]string

func (k keyring) Set(s, u, v string) error { k[s+u] = v; return nil }
func (k keyring) Get(s, u string) (string, error) {
	if v, ok := k[s+u]; ok {
		return v, nil
	}
	return "", store.ErrNoSecret
}
func (k keyring) Delete(s, u string) error { delete(k, s+u); return nil }

type discard struct{}

func (discard) Emit(string, any) {}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type env struct {
	m   *conn.Manager
	svc *fs.Service
	id  string
	dir string // scratch directory on the server, removed after the test
}

func setup(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	secrets := store.NewSecrets(keyring{})
	st := store.New(dir, secrets)
	srv, err := st.Save(context.Background(), store.Server{
		Name: "test", Host: testsshd.Host, Port: testsshd.Port, User: testsshd.User,
		Auth: store.AuthKey, KeyPath: testsshd.KeyPath(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hk := filepath.Join(dir, "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:2222")}, testsshd.HostKey(t))
	if err := os.WriteFile(hk, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := conn.NewManager(st, secrets, conn.NewHostKeys(hk), discard{}, quiet(), conn.Options{})
	t.Cleanup(m.Close)
	if err := m.Connect(context.Background(), srv.ID); err != nil {
		t.Fatal(err)
	}

	e := env{m: m, svc: fs.New(m, audit.NewRunner(audit.SSHSource(m), audit.New(discard{})), quiet()), id: srv.ID}
	home, err := e.svc.Home(context.Background(), e.id)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	e.dir = path.Join(home, "fs-test-"+hex.EncodeToString(b))
	e.run(t, shellx.Cmd("mkdir", e.dir).String())
	t.Cleanup(func() { e.run(t, shellx.Cmd("rm", "-rf", "--", e.dir).String()) })
	return e
}

func (e env) run(t *testing.T, cmd string) string {
	t.Helper()
	client, err := e.m.Client(e.id)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	out, err := sess.CombinedOutput(cmd)
	if err != nil {
		t.Fatalf("%s: %v\n%s", cmd, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (e env) path(name string) string { return path.Join(e.dir, name) }

func wantCode(t *testing.T, err error, code apperr.Code) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != code {
		t.Fatalf("err = %v; want %s", err, code)
	}
}

func TestListAndStat(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.run(t, "cd "+shellx.Quote(e.dir)+" && mkdir sub && printf hello > 'a file.txt' && chmod 640 'a file.txt' && ln -s sub to-sub && ln -s missing broken")

	list, err := e.svc.List(ctx, e.id, e.dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]fs.Entry{}
	var names []string
	for _, en := range list {
		got[en.Name] = en
		names = append(names, en.Name)
	}
	if strings.Join(names, ",") != "a file.txt,broken,sub,to-sub" {
		t.Fatalf("names = %v", names)
	}
	if f := got["a file.txt"]; f.Kind != fs.KindFile || f.Size != 5 || f.Mode != "-rw-r-----" || f.Perm != 0o640 || f.Path != e.path("a file.txt") {
		t.Errorf("file = %+v", f)
	}
	if d := got["sub"]; d.Kind != fs.KindDir || !d.Dir {
		t.Errorf("dir = %+v", d)
	}
	if l := got["to-sub"]; l.Kind != fs.KindLink || !l.Dir || l.Target != "sub" {
		t.Errorf("link = %+v", l)
	}
	if l := got["broken"]; l.Kind != fs.KindLink || l.Dir || l.Target != "missing" {
		t.Errorf("broken link = %+v", l)
	}

	st, err := e.svc.Stat(ctx, e.id, e.path("to-sub"))
	if err != nil || st.Kind != fs.KindLink || !st.Dir {
		t.Errorf("stat link = %+v, %v", st, err)
	}
	_, err = e.svc.Stat(ctx, e.id, e.path("nope"))
	wantCode(t, err, apperr.NotFound)
	_, err = e.svc.List(ctx, e.id, "relative/path")
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.List(ctx, e.id, "/root")
	wantCode(t, err, apperr.FSPermissionDenied)
}

func TestReadWrite(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	p := e.path("conf")

	if _, err := e.svc.Write(ctx, e.id, p, []byte("v1\n")); err != nil {
		t.Fatal(err)
	}
	e.run(t, "chmod 4751 "+shellx.Quote(p))
	en, err := e.svc.Write(ctx, e.id, p, []byte("v2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if en.Perm != 0o4751 {
		t.Errorf("mode after write = %o; want 4751", en.Perm)
	}
	f, err := e.svc.Read(ctx, e.id, p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.Data, []byte("v2\n")) || f.Size != 3 {
		t.Errorf("read = %q (%d bytes)", f.Data, f.Size)
	}
	if out := e.run(t, "ls -A "+shellx.Quote(e.dir)); out != "conf" {
		t.Errorf("leftovers in dir: %q", out)
	}

	// Writing through a link replaces the file it points to, not the link.
	e.run(t, "cd "+shellx.Quote(e.dir)+" && ln -s conf link")
	if _, err := e.svc.Write(ctx, e.id, e.path("link"), []byte("v3\n")); err != nil {
		t.Fatal(err)
	}
	if out := e.run(t, "cd "+shellx.Quote(e.dir)+" && readlink link && cat conf"); out != "conf\nv3" {
		t.Errorf("after write through link: %q", out)
	}

	_, err = e.svc.Write(ctx, e.id, e.dir, []byte("x"))
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.Read(ctx, e.id, e.dir)
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.Write(ctx, e.id, "/etc/hostname", []byte("x"))
	wantCode(t, err, apperr.FSPermissionDenied)
	_, err = e.svc.Read(ctx, e.id, "/etc/shadow")
	wantCode(t, err, apperr.FSPermissionDenied)

	e.run(t, "head -c 11000000 /dev/zero > "+shellx.Quote(e.path("big")))
	_, err = e.svc.Read(ctx, e.id, e.path("big"))
	wantCode(t, err, apperr.FSTooLarge)
}

func TestCreate(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	if err := e.svc.Create(ctx, e.id, e.path("new.txt")); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.Stat(ctx, e.id, e.path("new.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != 0 || got.Dir {
		t.Fatalf("got %+v, want an empty file", got)
	}
	if _, err := e.svc.Write(ctx, e.id, e.path("kept"), []byte("kept")); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.svc.Create(ctx, e.id, e.path("kept")), apperr.FSExists)
	f, err := e.svc.Read(ctx, e.id, e.path("kept"))
	if err != nil {
		t.Fatal(err)
	}
	if string(f.Data) != "kept" {
		t.Fatalf("content = %q: Create must not touch an existing file", f.Data)
	}
	wantCode(t, e.svc.Create(ctx, e.id, e.path("no/parent")), apperr.NotFound)
}

func TestMkdirRename(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	if err := e.svc.Mkdir(ctx, e.id, e.path("d")); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.svc.Mkdir(ctx, e.id, e.path("d")), apperr.FSExists)
	wantCode(t, e.svc.Mkdir(ctx, e.id, e.path("no/parent")), apperr.NotFound)

	if _, err := e.svc.Write(ctx, e.id, e.path("a"), []byte("a")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Write(ctx, e.id, e.path("b"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.svc.Rename(ctx, e.id, e.path("a"), e.path("b")), apperr.FSExists)
	if err := e.svc.Rename(ctx, e.id, e.path("a"), e.path("d/a")); err != nil {
		t.Fatal(err)
	}
	if out := e.run(t, "cat "+shellx.Quote(e.path("d/a"))+" "+shellx.Quote(e.path("b"))); out != "ab" {
		t.Errorf("after rename: %q", out)
	}
}

func TestRemove(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.run(t, "cd "+shellx.Quote(e.dir)+" && mkdir empty full && touch full/x \"it's\" && ln -s full link")

	tests := []struct {
		name     string
		nonEmpty bool
		prog     string
	}{
		{"it's", false, "rm -- "},
		{"link", false, "rm -- "},
		{"empty", false, "rmdir -- "},
		{"full", true, "rm -r -- "},
	}
	for _, tt := range tests {
		p := e.path(tt.name)
		plan, err := e.svc.PlanRemove(ctx, e.id, p)
		if err != nil {
			t.Fatal(err)
		}
		if want := tt.prog + shellx.Quote(p); plan.Command != want || plan.NonEmpty != tt.nonEmpty {
			t.Errorf("%s: plan = %q nonEmpty=%v; want %q", tt.name, plan.Command, plan.NonEmpty, want)
		}
		if err := e.svc.Remove(ctx, e.id, p, plan.Command); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
	}
	if out := e.run(t, "ls -A "+shellx.Quote(e.dir)); out != "" {
		t.Errorf("left after remove: %q", out)
	}
}

func TestRemoveRefusesStaleOrForeignCommand(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	p := e.path("d")
	e.run(t, "mkdir "+shellx.Quote(p))

	plan, err := e.svc.PlanRemove(ctx, e.id, p)
	if err != nil {
		t.Fatal(err)
	}
	e.run(t, "touch "+shellx.Quote(p+"/new"))
	wantCode(t, e.svc.Remove(ctx, e.id, p, plan.Command), apperr.FSStale)
	wantCode(t, e.svc.Remove(ctx, e.id, p, "rm -rf ~"), apperr.FSStale)

	_, err = e.svc.PlanRemove(ctx, e.id, "/")
	wantCode(t, err, apperr.InvalidInput)

	plan, err = e.svc.PlanRemove(ctx, e.id, "/etc/hostname")
	if err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.svc.Remove(ctx, e.id, "/etc/hostname", plan.Command), apperr.FSPermissionDenied)
	if plan.Sudo != "sudo rm -- /etc/hostname" {
		t.Errorf("sudo = %q", plan.Sudo)
	}
}

func TestCompress(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	src := e.path("my site")
	e.run(t, "mkdir -p "+shellx.Quote(src+"/css")+" && echo hi > "+shellx.Quote(src+"/index.html")+" && echo x > "+shellx.Quote(src+"/css/a.css"))

	for _, f := range []string{fs.FormatZip, fs.FormatTarGz, fs.FormatTar} {
		plan, err := e.svc.PlanCompress(ctx, e.id, src, f)
		if err != nil {
			t.Fatal(err)
		}
		if plan.Output != src+"."+f {
			t.Errorf("%s: output = %q", f, plan.Output)
		}
		if _, err := e.svc.Compress(ctx, e.id, src, f, plan.Command); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	list := e.run(t, "cd "+shellx.Quote(e.dir)+" && zip -sf 'my site.zip' | grep -c 'my site/' && tar -tzf 'my site.tar.gz' | sort && tar -tf 'my site.tar' | wc -l")
	if list != "4\nmy site/\nmy site/css/\nmy site/css/a.css\nmy site/index.html\n4" {
		t.Errorf("archives: %q", list)
	}

	// The next archive of the same thing gets a new name, never overwriting.
	plan, err := e.svc.PlanCompress(ctx, e.id, src, fs.FormatZip)
	if err != nil || plan.Output != src+" (1).zip" {
		t.Errorf("second plan = %+v, %v", plan, err)
	}
	// A plan gone stale is refused.
	e.run(t, "touch "+shellx.Quote(plan.Output))
	_, err = e.svc.Compress(ctx, e.id, src, fs.FormatZip, plan.Command)
	wantCode(t, err, apperr.FSStale)

	_, err = e.svc.PlanCompress(ctx, e.id, src, "rar")
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.PlanCompress(ctx, e.id, "/", fs.FormatTar)
	wantCode(t, err, apperr.InvalidInput)

	_, err = e.svc.PlanCompress(ctx, e.id, e.path("missing"), fs.FormatTar)
	wantCode(t, err, apperr.NotFound)

	// A failed run leaves no partial archive behind.
	locked := e.path("locked")
	e.run(t, "mkdir "+shellx.Quote(locked)+" && echo s > "+shellx.Quote(locked+"/secret")+" && chmod 000 "+shellx.Quote(locked+"/secret"))
	plan, err = e.svc.PlanCompress(ctx, e.id, locked, fs.FormatTar)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Compress(ctx, e.id, locked, fs.FormatTar, plan.Command)
	wantCode(t, err, apperr.FSPermissionDenied)
	if want := shellx.InDir(e.dir, shellx.Cmd("sudo", "tar", "-cf", "locked.tar", "--", "locked")); plan.Sudo != want {
		t.Errorf("sudo = %q, want %q", plan.Sudo, want)
	}
	if out := e.run(t, "ls -A "+shellx.Quote(e.dir)+" | grep -c locked.tar || true"); out != "0" {
		t.Errorf("partial archive left: %s", out)
	}
	e.run(t, "chmod 644 "+shellx.Quote(locked+"/secret"))
}

// Several items go into one archive named Archive, and nothing else from
// their folder does: not a sibling, not one whose name starts like theirs.
func TestCompressMany(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	e.run(t, "cd "+shellx.Quote(e.dir)+" && mkdir site && echo x > site/index.html && echo a > 'a b.txt' && echo keep > keep.txt && echo keep > 'a b.txt.bak'")
	paths := []string{e.path("site"), e.path("a b.txt")}

	for _, f := range []string{fs.FormatZip, fs.FormatTarGz} {
		plan, err := e.svc.PlanCompressMany(ctx, e.id, paths, f)
		if err != nil {
			t.Fatal(err)
		}
		if plan.Output != e.path("Archive."+f) {
			t.Errorf("%s: output = %q", f, plan.Output)
		}
		if _, err := e.svc.CompressMany(ctx, e.id, paths, f, plan.Command); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	list := e.run(t, "cd "+shellx.Quote(e.dir)+" && tar -tzf Archive.tar.gz | sort && zip -sf Archive.zip | sed -n 's/^  //p' | sort")
	want := "a b.txt\nsite/\nsite/index.html\na b.txt\nsite/\nsite/index.html"
	if list != want {
		t.Errorf("archives hold %q, want %q", list, want)
	}
	// The sources stay where they were.
	if out := e.run(t, "cd "+shellx.Quote(e.dir)+" && cat keep.txt 'a b.txt.bak' site/index.html 'a b.txt'"); out != "keep\nkeep\nx\na" {
		t.Errorf("sources changed: %q", out)
	}

	// The next one gets a new name; a plan for other items is refused.
	plan, err := e.svc.PlanCompressMany(ctx, e.id, paths, fs.FormatZip)
	if err != nil || plan.Output != e.path("Archive (1).zip") {
		t.Fatalf("second plan = %+v, %v", plan, err)
	}
	_, err = e.svc.CompressMany(ctx, e.id, []string{e.path("site")}, fs.FormatZip, plan.Command)
	wantCode(t, err, apperr.FSStale)

	_, err = e.svc.PlanCompressMany(ctx, e.id, []string{e.path("site"), "/etc/hostname"}, fs.FormatZip)
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.PlanCompressMany(ctx, e.id, []string{e.path("site"), e.path("missing")}, fs.FormatZip)
	wantCode(t, err, apperr.NotFound)
}

// Only the items named change, a folder's content keeps its modes, a link
// and a folder others can rename things in are refused.
func TestPerm(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	in := "cd " + shellx.Quote(e.dir) + " && "
	e.run(t, in+"echo a > a && echo b > 'b c' && echo k > keep && mkdir sub && echo s > sub/inner && chmod 644 a 'b c' keep sub/inner && ln -s keep link")

	req := fs.PermRequest{Paths: []string{e.path("a"), e.path("b c"), e.path("sub")}, Mode: 0o750}
	plan, err := e.svc.PlanPerm(ctx, e.id, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 3 || plan.Items[0].Perm != 0o644 || plan.SSH {
		t.Errorf("plan = %+v", plan)
	}
	if err := e.svc.Perm(ctx, e.id, req, plan.Command); err != nil {
		t.Fatal(err)
	}
	if out := e.run(t, in+"stat -c '%a %n' a 'b c' keep sub sub/inner"); out != "750 a\n750 b c\n644 keep\n750 sub\n644 sub/inner" {
		t.Errorf("modes: %q", out)
	}

	// The login's own group is always allowed.
	g := e.run(t, "id -gn")
	greq := fs.PermRequest{Paths: []string{e.path("a")}, Mode: fs.KeepMode, Group: g}
	plan, err = e.svc.PlanPerm(ctx, e.id, greq)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Perm(ctx, e.id, greq, plan.Command); err != nil {
		t.Fatal(err)
	}
	// Only the command the user saw runs.
	wantCode(t, e.svc.Perm(ctx, e.id, greq, "chmod 777 -- keep"), apperr.FSStale)

	// A link is refused, and what it points to keeps its mode.
	_, err = e.svc.PlanPerm(ctx, e.id, fs.PermRequest{Paths: []string{e.path("link")}, Mode: 0o777})
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.PlanPerm(ctx, e.id, fs.PermRequest{Paths: []string{e.path("a"), e.path("sub/inner")}, Mode: 0o600})
	wantCode(t, err, apperr.InvalidInput)

	// Others may rename things in this folder: a name could become a link.
	e.run(t, in+"mkdir shared && echo f > shared/f && chmod 644 shared/f && chmod 777 shared")
	_, err = e.svc.PlanPerm(ctx, e.id, fs.PermRequest{Paths: []string{e.path("shared/f")}, Mode: 0o600})
	wantCode(t, err, apperr.FSSharedFolder)
	e.run(t, in+"chmod 755 shared")

	if out := e.run(t, in+"stat -c '%a' keep sub/inner shared/f"); out != "644\n644\n644" {
		t.Errorf("untouched files changed: %q", out)
	}

	accts, err := e.svc.Accounts(ctx, e.id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, gr := range accts.Groups {
		found = found || gr.Name == g
	}
	if !found || len(accts.Users) == 0 {
		t.Errorf("accounts = %+v", accts)
	}
}

// Items move into another folder, never over a name there: one taken name
// stops them all before any moves, and what was in the folder stays.
func TestMove(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	in := "cd " + shellx.Quote(e.dir) + " && "
	e.run(t, in+"mkdir -p src/sub dest deep/er && echo a > src/a && echo b > 'src/b c' && echo i > src/sub/inner && echo k > src/keep && echo old > 'dest/b c' && echo d > dest/mine")
	paths := []string{e.path("src/a"), e.path("src/b c"), e.path("src/sub")}

	plan, err := e.svc.PlanMove(ctx, e.id, paths, e.path("dest"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(plan.Conflicts, "|") != "b c" || plan.Dest != e.path("dest") {
		t.Errorf("plan = %+v", plan)
	}
	wantCode(t, e.svc.Move(ctx, e.id, paths, e.path("dest")), apperr.FSExists)
	if out := e.run(t, in+"ls src | tr '\\n' ' '"); out != "a b c keep sub" {
		t.Errorf("something moved before the refusal: %q", out)
	}

	e.run(t, in+"rm 'dest/b c'")
	if err := e.svc.Move(ctx, e.id, paths, e.path("dest")); err != nil {
		t.Fatal(err)
	}
	if out := e.run(t, in+"ls src && cat dest/a 'dest/b c' dest/sub/inner dest/mine"); out != "keep\na\nb\ni\nd" {
		t.Errorf("after the move: %q", out)
	}

	// Not where they already are, and never into themselves.
	_, err = e.svc.PlanMove(ctx, e.id, []string{e.path("src/keep")}, e.path("src"))
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.PlanMove(ctx, e.id, []string{e.path("deep")}, e.path("deep/er"))
	wantCode(t, err, apperr.InvalidInput)
	_, err = e.svc.PlanMove(ctx, e.id, []string{e.path("src/keep")}, e.path("src/keep"))
	wantCode(t, err, apperr.NotFound)

	// Into a folder others can rename things in, a name could become a link.
	e.run(t, in+"mkdir open && chmod 777 open")
	_, err = e.svc.PlanMove(ctx, e.id, []string{e.path("src/keep")}, e.path("open"))
	wantCode(t, err, apperr.FSSharedFolder)
	e.run(t, in+"chmod 755 open")
}

// The M6 acceptance: edit nginx.conf, save, the mode stays and a backup
// holds the previous version.
func TestSaveNginxConfWithBackup(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	const conf = "/etc/nginx/nginx.conf"
	orig, err := e.svc.Read(ctx, e.id, conf)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := e.svc.Write(ctx, e.id, conf, orig.Data); err != nil {
			t.Errorf("restore nginx.conf: %v", err)
		}
		e.run(t, "rm -f /etc/nginx/nginx.conf.bak-*")
	})

	edited := append(append([]byte(nil), orig.Data...), []byte("\n# edited by davish test\n")...)
	res, err := e.svc.Save(ctx, e.id, conf, edited, fs.SaveOptions{Backup: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Entry.Perm != orig.Perm {
		t.Errorf("mode = %o; want %o", res.Entry.Perm, orig.Perm)
	}
	if !strings.HasPrefix(res.Backup, conf+".bak-") {
		t.Fatalf("backup = %q", res.Backup)
	}
	bak, err := e.svc.Read(ctx, e.id, res.Backup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bak.Data, orig.Data) || bak.Perm != orig.Perm || bak.ModTime != orig.ModTime {
		t.Errorf("backup differs from the previous file: perm %o, mtime %d", bak.Perm, bak.ModTime)
	}
	now, _ := e.svc.Read(ctx, e.id, conf)
	if !bytes.Equal(now.Data, edited) {
		t.Error("saved content differs")
	}

	// A second save in the same second keeps both backups.
	res2, err := e.svc.Save(ctx, e.id, conf, orig.Data, fs.SaveOptions{Backup: true})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Backup == res.Backup || res2.Backup == "" {
		t.Errorf("second backup = %q, first = %q", res2.Backup, res.Backup)
	}

	// Without the option, or for a new file, no backup is made.
	res3, err := e.svc.Save(ctx, e.id, e.path("new.conf"), []byte("x"), fs.SaveOptions{Backup: true})
	if err != nil || res3.Backup != "" {
		t.Errorf("new file: %+v, %v", res3, err)
	}
	res4, err := e.svc.Save(ctx, e.id, e.path("new.conf"), []byte("y"), fs.SaveOptions{})
	if err != nil || res4.Backup != "" {
		t.Errorf("no backup asked: %+v, %v", res4, err)
	}
}

func TestSaveRefusesWhenChangedOnServer(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	p := e.path("app.conf")
	if _, err := e.svc.Write(ctx, e.id, p, []byte("a=1\n")); err != nil {
		t.Fatal(err)
	}
	opened, err := e.svc.Read(ctx, e.id, p)
	if err != nil {
		t.Fatal(err)
	}
	expect := &fs.Expect{ModTime: opened.ModTime, Size: opened.Size}

	// Unchanged: saves, and the new stat is what the next save expects.
	res, err := e.svc.Save(ctx, e.id, p, []byte("a=2\n"), fs.SaveOptions{Expect: expect})
	if err != nil {
		t.Fatal(err)
	}

	// Someone else writes it; a save based on our copy is refused.
	e.run(t, "echo 'b=9' >> "+shellx.Quote(p))
	_, err = e.svc.Save(ctx, e.id, p, []byte("a=3\n"), fs.SaveOptions{Expect: &fs.Expect{ModTime: res.Entry.ModTime, Size: res.Entry.Size}})
	wantCode(t, err, apperr.FSChanged)
	if got := e.run(t, "cat "+shellx.Quote(p)); got != "a=2\nb=9" {
		t.Errorf("file after refused save: %q", got)
	}

	// Deleted meanwhile counts as changed too.
	e.run(t, "rm "+shellx.Quote(p))
	_, err = e.svc.Save(ctx, e.id, p, []byte("a=4\n"), fs.SaveOptions{Expect: expect})
	wantCode(t, err, apperr.FSChanged)

	// Without Expect (the user chose to overwrite), it writes.
	if _, err := e.svc.Save(ctx, e.id, p, []byte("a=5\n"), fs.SaveOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestWritable(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	mine := e.path("mine.conf")
	e.run(t, "touch "+shellx.Quote(mine))
	locked := e.path("locked")
	e.run(t, "mkdir "+shellx.Quote(locked)+" && touch "+shellx.Quote(locked+"/f")+" && chmod 555 "+shellx.Quote(locked))
	t.Cleanup(func() { e.run(t, "chmod 755 "+shellx.Quote(locked)) })

	tests := []struct {
		p    string
		want bool
	}{
		{mine, true},
		{"/etc/nginx/nginx.conf", true}, // owned by tester in the test image
		{"/etc/hostname", false},        // root's
		{"/etc/passwd", false},
		{locked + "/f", false}, // file writable, folder not: no room for the temporary file
		{e.path("missing"), false},
	}
	for _, tt := range tests {
		got, err := e.svc.Access(ctx, e.id, tt.p)
		if err != nil || got.Writable != tt.want {
			t.Errorf("Access(%s) = %+v, %v; want writable %v", tt.p, got, err, tt.want)
		}
	}
	a, _ := e.svc.Access(ctx, e.id, "/etc/my site.conf")
	if a.SudoEdit != "sudoedit -- '/etc/my site.conf'" {
		t.Errorf("SudoEdit = %q", a.SudoEdit)
	}
}

// asSudoer connects as sudoer, who is not root and whose sudo asks for a
// password, with Files using sudo (ADR 0018).
func asSudoer(t *testing.T) (*fs.Service, *sudo.Keeper, string) {
	t.Helper()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	s := fs.New(m, run, quiet())
	s.UseRoot(k)
	return s, k, id
}

func rootRun(t *testing.T, k *sudo.Keeper, id, line string) string {
	t.Helper()
	res, err := k.Run(context.Background(), id, "test", line, nil)
	if err != nil || res.Exit != 0 {
		t.Fatalf("%s: %v %s", line, err, res.Stderr)
	}
	return string(res.Stdout)
}

func errCode(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestSudoerRemovesRootFileThroughSudo(t *testing.T) {
	ctx := context.Background()
	s, k, id := asSudoer(t)
	p := "/etc/davish-sudo-remove.conf"

	// The file is made by a keeper of its own, so s's has no password yet.
	_, setup, sid := asSudoer(t)
	if err := setup.SetPassword(ctx, sid, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	rootRun(t, setup, sid, "echo x > "+p+" && chmod 644 "+p)
	t.Cleanup(func() { _, _ = setup.Run(ctx, sid, "test", "rm -f "+p, nil) })

	plan, err := s.PlanRemove(ctx, id, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, id, p, plan.Command); errCode(err) != apperr.SudoPasswordRequired {
		t.Fatalf("before the password: %v", err)
	}
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, id, p, plan.Command); err != nil {
		t.Fatalf("remove through sudo: %v", err)
	}
	if out := rootRun(t, k, id, "test -e "+p+" && echo there || echo gone"); out != "gone\n" {
		t.Errorf("after remove: %s", out)
	}

	// Never as root, whatever was confirmed.
	for _, vital := range []string{"/etc/passwd", "/etc/ssh"} {
		plan, err := s.PlanRemove(ctx, id, vital)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Remove(ctx, id, vital, plan.Command); errCode(err) != apperr.FSProtected {
			t.Errorf("remove %s: %v", vital, err)
		}
		if out := rootRun(t, k, id, "test -e "+vital+" && echo there"); out != "there\n" {
			t.Fatalf("%s is gone", vital)
		}
	}
}

func TestSudoerSavesRootFileThroughSudo(t *testing.T) {
	ctx := context.Background()
	s, k, id := asSudoer(t)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	p := "/etc/davish it's.conf"
	q := shellx.Quote(p)
	rootRun(t, k, id, "printf 'old\\n' > "+q+" && chown root:adm "+q+" && chmod 2644 "+q)
	t.Cleanup(func() { _, _ = k.Run(ctx, id, "test", "rm -f "+q+" "+q+".bak-* /etc/.davish*", nil) })

	st, err := s.Stat(ctx, id, p)
	if err != nil {
		t.Fatal(err)
	}
	opts := fs.SaveOptions{Backup: true, Expect: &fs.Expect{ModTime: st.ModTime, Size: st.Size}}
	plan, err := s.PlanSaveAsRoot(ctx, id, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(plan.Sudo, "sudo sh -c ") || plan.Target != p || plan.Backup == "" {
		t.Fatalf("plan = %+v", plan)
	}
	// The user cannot write it: the plain save is refused.
	if _, err := s.Save(ctx, id, p, []byte("new\n"), fs.SaveOptions{}); err == nil {
		t.Fatal("sudoer saved a root file without sudo")
	}
	time.Sleep(1100 * time.Millisecond) // the confirmed backup name is kept
	res, err := s.SaveAsRoot(ctx, id, p, []byte("new\nline with 'quotes' and $HOME\n"), opts, plan)
	if err != nil {
		t.Fatalf("save as root: %v", err)
	}
	if res.Backup != plan.Backup {
		t.Errorf("backup %q, planned %q", res.Backup, plan.Backup)
	}
	got := rootRun(t, k, id, "cat "+q+"; stat -c '%U:%G %a' "+q+"; cat "+shellx.Quote(plan.Backup)+"; ls -a /etc | grep -c davish- || true")
	want := "new\nline with 'quotes' and $HOME\nroot:adm 2644\nold\n0\n"
	if got != want {
		t.Errorf("after save:\n%s\nwant\n%s", got, want)
	}

	// The file changed since it was opened: nothing is written.
	if _, err := s.PlanSaveAsRoot(ctx, id, p, opts); errCode(err) != apperr.FSChanged {
		t.Errorf("stale expect: %v", err)
	}
	// A confirmed command that is not the plan's is refused.
	opts.Expect = nil
	plan, err = s.PlanSaveAsRoot(ctx, id, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	forged := plan
	forged.Command = "cat > /etc/shadow"
	if _, err := s.SaveAsRoot(ctx, id, p, []byte("x"), opts, forged); errCode(err) != apperr.FSStale {
		t.Errorf("forged command: %v", err)
	}
	if _, err := s.PlanSaveAsRoot(ctx, id, "/usr/bin/sudo", fs.SaveOptions{}); errCode(err) != apperr.FSProtected {
		t.Errorf("save /usr/bin/sudo: %v", err)
	}
}

// Another user's link on the way must not send root elsewhere: tester
// links /tmp/davish-link to /etc, and sudoer acting on a file "in /tmp"
// would act on /etc as root.
func TestRootRefusesAnotherUsersLinkOnTheWay(t *testing.T) {
	ctx := context.Background()
	tm, tid := testsshd.Connect(t)
	link := "/tmp/davish-link"
	testsshd.Run(t, tm, tid, "rm -f "+link+" && ln -s /etc "+link)
	t.Cleanup(func() { testsshd.Run(t, tm, tid, "rm -f "+link) })

	s, k, id := asSudoer(t)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	victim := "/etc/davish-victim.conf"
	rootRun(t, k, id, "echo keep > "+victim+" && chmod 644 "+victim)
	t.Cleanup(func() { _, _ = k.Run(ctx, id, "test", "rm -f "+victim, nil) })

	p := link + "/davish-victim.conf"
	plan, err := s.PlanRemove(ctx, id, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(ctx, id, p, plan.Command); errCode(err) != apperr.FSProtected {
		t.Errorf("remove through tester's link: %v", err)
	}
	if _, err := s.PlanSaveAsRoot(ctx, id, p, fs.SaveOptions{}); errCode(err) != apperr.FSProtected {
		t.Errorf("save through tester's link: %v", err)
	}
	if out := rootRun(t, k, id, "cat "+victim); out != "keep\n" {
		t.Fatalf("victim changed: %q", out)
	}
}

// A folder others may write lets them rename what is in it between the
// check and root's command, so nothing in it is deleted or saved as root.
func TestRootRefusesAFolderOthersMayWrite(t *testing.T) {
	ctx := context.Background()
	s, k, id := asSudoer(t)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	dir := "/srv/davish-shared"
	f := dir + "/root.conf"
	rootRun(t, k, id, "mkdir -p "+dir+" && chmod 0777 "+dir+" && echo keep > "+f+" && chmod 644 "+f)
	t.Cleanup(func() { _, _ = k.Run(ctx, id, "test", "rm -rf "+dir, nil) })

	plan, err := s.PlanRemove(ctx, id, f)
	if err != nil {
		t.Fatal(err)
	}
	// The user may delete in a folder everyone may write, so this goes
	// through as the user; make the file undeletable for them first.
	rootRun(t, k, id, "chmod 0775 "+dir+" && chgrp 1001 "+dir+" 2>/dev/null || chgrp nogroup "+dir)
	if err := s.Remove(ctx, id, f, plan.Command); errCode(err) != apperr.FSProtected {
		t.Errorf("remove in a shared folder: %v", err)
	}
	if _, err := s.PlanSaveAsRoot(ctx, id, f, fs.SaveOptions{}); errCode(err) != apperr.FSProtected {
		t.Errorf("save in a shared folder: %v", err)
	}
	if out := rootRun(t, k, id, "cat "+f); out != "keep\n" {
		t.Fatalf("file changed: %q", out)
	}
}

func TestSudoerReadsRootOnlyFolderAndFileThroughSudo(t *testing.T) {
	ctx := context.Background()
	s, k, id := asSudoer(t)
	dir := "/opt/davish-asroot"
	q := shellx.Quote(dir)

	// Made by a keeper that already has the password.
	_, setup, sid := asSudoer(t)
	if err := setup.SetPassword(ctx, sid, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	rootRun(t, setup, sid, "rm -rf "+q+" && mkdir -p "+q+"/'sub dir' && chmod 700 "+q+
		" && printf 'secret\\n' > "+q+"/'it'\"'\"'s.conf' && chmod 600 "+q+"/'it'\"'\"'s.conf'"+
		" && ln -s /etc "+q+"/etclink && printf 'x' > "+q+"/'a\tb'")
	t.Cleanup(func() { _, _ = setup.Run(ctx, sid, "test", "rm -rf "+q, nil) })

	// The login user cannot see in.
	if _, err := s.List(ctx, id, dir); errCode(err) != apperr.FSPermissionDenied {
		t.Fatalf("plain list: %v", err)
	}
	if _, err := s.ListAsRoot(ctx, id, dir); errCode(err) != apperr.SudoPasswordRequired {
		t.Fatalf("before the password: %v", err)
	}
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListAsRoot(ctx, id, dir)
	if err != nil {
		t.Fatalf("list as root: %v", err)
	}
	got := map[string]fs.Entry{}
	for _, e := range list {
		got[e.Name] = e
	}
	if len(got) != 4 || !got["sub dir"].Dir || got["etclink"].Target != "/etc" || !got["etclink"].Dir ||
		got["it's.conf"].Mode != "-rw-------" || got["it's.conf"].Size != 7 || got["a\tb"].Size != 1 {
		t.Errorf("listing: %+v", list)
	}

	f, err := s.ReadAsRoot(ctx, id, dir+"/it's.conf")
	if err != nil || string(f.Data) != "secret\n" || f.Size != 7 || f.Perm != 0o600 || f.UID != 0 {
		t.Fatalf("read as root: %+v, %v", f, err)
	}
	// A folder is not a file; a missing one is not found.
	if _, err := s.ReadAsRoot(ctx, id, dir+"/sub dir"); errCode(err) != apperr.InvalidInput {
		t.Errorf("read a folder: %v", err)
	}
	if _, err := s.ListAsRoot(ctx, id, dir+"/missing"); errCode(err) != apperr.NotFound {
		t.Errorf("list a missing folder: %v", err)
	}
	// Reading changed nothing.
	if out := rootRun(t, k, id, "ls -A "+q+" | wc -l"); strings.TrimSpace(out) != "4" {
		t.Errorf("entries after reading: %s", out)
	}
}
