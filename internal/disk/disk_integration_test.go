//go:build integration

package disk_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/disk"
	"davish/internal/fs"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

type discard struct{}

func (discard) Emit(string, any) {}

func newDisk(m *conn.Manager) *disk.Service {
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	return disk.New(run, fs.New(m, run, testsshd.Quiet()))
}

func TestUsageAndMounts(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := newDisk(m)
	testsshd.Run(t, m, id, `rm -rf ~/du && mkdir -p ~/du/big ~/du/small && head -c 2000000 /dev/zero > ~/du/big/f && head -c 1000 /dev/zero > ~/du/small/f`)
	t.Cleanup(func() { testsshd.Run(t, m, id, `rm -rf ~/du`) })

	u, err := s.Usage(context.Background(), id, "/home/tester/du", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(u.Entries) != 2 || u.Entries[0].Path != "/home/tester/du/big" || u.Entries[0].Size < 1_900_000 {
		t.Fatalf("usage = %+v", u)
	}
	ms, err := s.Mounts(context.Background(), id)
	if err != nil || len(ms) == 0 {
		t.Fatalf("mounts = %+v, %v", ms, err)
	}
	if _, err := s.Cleanups(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func TestCancel(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := newDisk(m)
	go func() {
		time.Sleep(200 * time.Millisecond)
		s.Cancel("scan-1")
	}()
	// / of the whole box takes longer than 200ms.
	_, err := s.Usage(context.Background(), id, "/usr", "scan-1")
	if !errors.Is(err, context.Canceled) {
		t.Skipf("du finished before the cancel (err = %v)", err)
	}
}

func TestOverviewFindsWhatFillsTheDisk(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := newDisk(m)
	// A big file, a deleted file a process still holds, and a folder only
	// root may read.
	testsshd.Run(t, m, id, `rm -rf ~/ov && mkdir ~/ov && head -c 100000000 /dev/zero > ~/ov/big.bin
setsid sh -c 'exec 3>"$HOME/ov/held.log"; head -c 60000000 /dev/zero >&3; rm "$HOME/ov/held.log"; exec sleep 120' </dev/null >/dev/null 2>&1 &
sleep 1`)
	testsshd.Exec(t, "sh", "-c", "mkdir -p /var/lib/davish-secret && head -c 20000000 /dev/zero > /var/lib/davish-secret/f && chmod 700 /var/lib/davish-secret")
	t.Cleanup(func() {
		testsshd.Run(t, m, id, `pkill -u tester -x sleep; rm -rf ~/ov; true`)
		testsshd.Exec(t, "rm", "-rf", "/var/lib/davish-secret")
	})

	o, err := s.Overview(context.Background(), id, "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Root || o.Measured == 0 || o.Mount.Used == 0 {
		t.Fatalf("overview = root %v, measured %d, mount %+v", o.Root, o.Measured, o.Mount)
	}
	found := false
	for _, f := range o.Files {
		found = found || (f.Path == "/home/tester/ov/big.bin" && f.Size == 100000000)
	}
	if !found {
		t.Errorf("big.bin not in %+v", o.Files)
	}
	held := false
	for _, d := range o.Deleted {
		held = held || (d.Path == "/home/tester/ov/held.log" && d.Size == 60000000 && d.PID > 0)
	}
	if !held {
		t.Errorf("held.log not in %+v", o.Deleted)
	}
	if o.SudoMeasure != "sudo du -xh -d 2 -- / 2>/dev/null | sort -h | tail -n 25" {
		t.Errorf("sudo measure = %q", o.SudoMeasure)
	}
	if !slices.Contains(o.Unreadable, "/var/lib/davish-secret") {
		t.Errorf("unreadable = %q", o.Unreadable)
	}
	if len(o.Dirs) == 0 || o.Dirs[0].Size < o.Dirs[len(o.Dirs)-1].Size {
		t.Errorf("dirs not largest first: %d", len(o.Dirs))
	}
}

// tmpCommand is what the tmp cleanup runs, as the user confirmed it.
const tmpCommand = `find /tmp /var/tmp -xdev -type f ! -path '/tmp/systemd-private-*' ! -path '/var/tmp/systemd-private-*' -atime +7 -mtime +7 -delete`

func TestCleanupsSeeCachesAndOldTmp(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := newDisk(m)
	testsshd.Run(t, m, id, `mkdir -p ~/.cache/davish-test && head -c 3000000 /dev/zero > ~/.cache/davish-test/blob
head -c 2000000 /dev/zero > /tmp/davish-old && touch -d '10 days ago' /tmp/davish-old`)
	t.Cleanup(func() { testsshd.Run(t, m, id, `rm -rf ~/.cache/davish-test /tmp/davish-old`) })

	cs, err := s.Cleanups(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]disk.Cleanup{}
	for _, c := range cs {
		got[c.ID] = c
	}
	if c := got["home-cache"]; c.Bytes < 3000000 || c.Root {
		t.Errorf("home cache = %+v", c)
	}
	if c := got["tmp"]; c.Bytes < 2000000 || !c.Root {
		t.Errorf("tmp = %+v", c)
	}
	// What the confirmation lists is what a cleanup would remove: the old
	// file is in the tmp listing, and the cache blob heads the cache one.
	if !got["tmp"].Listable || !got["home-cache"].Listable {
		t.Errorf("tmp and home-cache must be listable: %+v %+v", got["tmp"], got["home-cache"])
	}
	for id2, want := range map[string]string{"tmp": "/tmp/davish-old", "home-cache": "davish-test"} {
		p, err := s.Preview(context.Background(), id, id2)
		if err != nil {
			t.Fatalf("preview %s: %v", id2, err)
		}
		found := false
		for _, f := range p.Files {
			found = found || strings.Contains(f.Path, want)
		}
		if !found {
			t.Errorf("preview %s lacks %s: %+v", id2, want, p.Files)
		}
	}
	// Davish runs a cleanup the user may run, and only the one confirmed.
	if err := s.Clean(context.Background(), id, "home-cache", got["home-cache"].Command); err != nil {
		t.Fatal(err)
	}
	if out := testsshd.Run(t, m, id, `ls -A ~/.cache | wc -l`); strings.TrimSpace(out) != "0" {
		t.Errorf("~/.cache still holds %s entries", out)
	}
}

func TestRemoveAndTruncate(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := newDisk(m)
	ctx := context.Background()
	testsshd.Run(t, m, id, `rm -rf ~/rm && mkdir -p ~/rm/dir && head -c 1000 /dev/zero > ~/rm/dir/f && head -c 5000 /dev/zero > ~/rm/app.log`)
	t.Cleanup(func() { testsshd.Run(t, m, id, `rm -rf ~/rm`) })

	plan, err := s.PlanRemove(ctx, id, "/home/tester/rm/dir")
	if err != nil || !plan.NonEmpty || plan.Command != "rm -r -- /home/tester/rm/dir" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if err := s.Remove(ctx, id, "/home/tester/rm/dir", plan.Command); err != nil {
		t.Fatal(err)
	}
	tp, err := disk.PlanTruncate("/home/tester/rm/app.log")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Truncate(ctx, id, "/home/tester/rm/app.log", tp.Command); err != nil {
		t.Fatal(err)
	}
	if out := testsshd.Run(t, m, id, `ls ~/rm; stat -c %s ~/rm/app.log`); out != "app.log\n0" {
		t.Errorf("after remove and truncate: %q", out)
	}
	// Root's files are left for sudo in a terminal.
	tp, _ = disk.PlanTruncate("/var/log/dpkg.log")
	var ae *apperr.Error
	if err := s.Truncate(ctx, id, "/var/log/dpkg.log", tp.Command); !errors.As(err, &ae) || ae.Code != apperr.FSPermissionDenied {
		t.Errorf("root's file: %v", err)
	}
	if _, err := s.PlanRemove(ctx, id, "/home/tester"); err == nil {
		t.Error("planned removing the home folder")
	}
}

// sudoer measures, cleans and empties what needs root through sudo once
// the password is given (ADR 0018).
func TestSudoerCleansThroughSudo(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	s := disk.New(run, fs.New(m, run, testsshd.Quiet()))
	s.UseRoot(k)

	o, err := s.Overview(ctx, id, "/", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Root || !o.AskSudo || !strings.HasPrefix(o.SudoScan, "sudo sh -c ") {
		t.Fatalf("before the password: root %v, ask %v, scan %q", o.Root, o.AskSudo, o.SudoScan)
	}
	if err := s.Clean(ctx, id, "tmp", tmpCommand); errCode(err) != apperr.SudoPasswordRequired {
		t.Fatalf("clean before the password: %v", err)
	}
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	root := func(line string) string {
		res, err := k.Run(ctx, id, "test", line, nil)
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		return string(res.Stdout)
	}
	old, log := "/tmp/davish-sudo-old", "/var/log/davish-sudo.log"
	root("printf x > " + old + " && chmod 600 " + old + " && touch -d '30 days ago' " + old +
		" && head -c 4096 /dev/zero > " + log + " && chmod 600 " + log)
	t.Cleanup(func() { root("rm -f " + old + " " + log) })

	if o, err = s.Overview(ctx, id, "/", ""); err != nil || !o.Root || o.AskSudo {
		t.Fatalf("after the password: root %v, ask %v, %v", o.Root, o.AskSudo, err)
	}
	cs, err := s.Cleanups(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var tmp *disk.Cleanup
	for i := range cs {
		if cs[i].ID == "tmp" {
			tmp = &cs[i]
		}
	}
	if tmp == nil || !tmp.Root {
		t.Fatalf("root's old /tmp file not measured: %+v", cs)
	}
	if err := s.Clean(ctx, id, tmp.ID, tmp.Command); err != nil {
		t.Fatalf("clean through sudo: %v", err)
	}
	if out := root("test -e " + old + " && echo there || echo gone"); out != "gone\n" {
		t.Errorf("old /tmp file: %s", out)
	}

	plan, err := disk.PlanTruncate(log)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Truncate(ctx, id, log, plan.Command); err != nil {
		t.Fatalf("truncate through sudo: %v", err)
	}
	if out := root("stat -c %s " + log); out != "0\n" {
		t.Errorf("size after truncate: %s", out)
	}
}

func errCode(err error) apperr.Code {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// tester plants /tmp/davish-big.log, a link to a root-only file; sudoer
// emptying "a big log in /tmp" as root would empty that file.
func TestRootTruncateRefusesAPlantedLink(t *testing.T) {
	ctx := context.Background()
	tm, tid := testsshd.Connect(t)
	link := "/tmp/davish-big.log"
	victim := "/etc/davish-truncate-victim"

	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	if res, err := k.Run(ctx, id, "test", "echo keep > "+victim+" && chmod 600 "+victim, nil); err != nil || res.Exit != 0 {
		t.Fatalf("setup: %v %s", err, res.Stderr)
	}
	testsshd.Run(t, tm, tid, "rm -f "+link+" && ln -s "+victim+" "+link)
	t.Cleanup(func() {
		testsshd.Run(t, tm, tid, "rm -f "+link)
		_, _ = k.Run(ctx, id, "test", "rm -f "+victim, nil)
	})

	s := disk.New(run, fs.New(m, run, testsshd.Quiet()))
	s.UseRoot(k)
	plan, err := disk.PlanTruncate(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Truncate(ctx, id, link, plan.Command); errCode(err) != apperr.InvalidInput {
		t.Errorf("truncate through tester's link: %v", err)
	}
	res, err := k.Run(ctx, id, "test", "cat "+victim, nil)
	if err != nil || string(res.Stdout) != "keep\n" {
		t.Fatalf("victim emptied: %q %v", res.Stdout, err)
	}
}

// TestUnusedImagesListIsWhatPruneAllRemoves: the listing shown before
// "docker image prune -a" names an image no container uses and leaves out
// one a stopped container was made from; prune then removes exactly the
// listed one (#680). The prune is narrowed to this test's label so it does
// not take images other tests need.
func TestUnusedImagesListIsWhatPruneAllRemoves(t *testing.T) {
	m, id := testsshd.Connect(t)
	s := newDisk(m)
	clean := `docker rm -f davish-t680 >/dev/null 2>&1; docker rmi -f davish/t680:stopped davish/t680:orphan >/dev/null 2>&1; true`
	testsshd.Run(t, m, id, clean+`
for tag in stopped orphan; do
  docker run --name davish-t680-$tag davish/busybox sh -c "echo $tag > /$tag" >/dev/null
  docker commit --change 'LABEL davish.test=680' davish-t680-$tag davish/t680:$tag >/dev/null
  docker rm davish-t680-$tag >/dev/null
done
docker create --name davish-t680 davish/t680:stopped >/dev/null`)
	t.Cleanup(func() { testsshd.Run(t, m, id, clean) })

	p, err := s.Preview(context.Background(), id, "docker-images-all")
	if err != nil {
		t.Fatal(err)
	}
	listed := func(name string) bool {
		return slices.ContainsFunc(p.Files, func(f disk.PreviewFile) bool { return strings.HasPrefix(f.Path, name+" ") })
	}
	if !listed("davish/t680:orphan") || listed("davish/t680:stopped") || listed("davish/busybox:latest") {
		t.Fatalf("listed %+v", p.Files)
	}
	testsshd.Run(t, m, id, `docker image prune -a -f --filter label=davish.test=680 >/dev/null`)
	out := testsshd.Run(t, m, id, `docker image ls davish/t680 --format '{{.Tag}}'`)
	if strings.TrimSpace(out) != "stopped" {
		t.Errorf("after prune -a: %q, want only the stopped container's image", out)
	}
}
