//go:build integration

package fs_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"davish/internal/fs"
	"davish/internal/shellx"
	"davish/internal/testsshd"
)

func TestFolderSizes(t *testing.T) {
	e := setup(t)
	e.run(t, "cd "+shellx.Quote(e.dir)+` && mkdir -p real/kid b1 b2 part/in Bücher &&
		head -c 2000000 /dev/zero > real/kid/f && ln -s real lnk &&
		head -c 5000000 /dev/zero > b1/h && ln b1/h b2/h &&
		head -c 1000000 /dev/zero > part/ok && head -c 900000 /dev/zero > Bücher/f &&
		chmod 000 part/in Bücher`)
	t.Cleanup(func() { e.run(t, shellx.Cmd("chmod", "755", e.path("part/in"), e.path("Bücher")).String()) })

	got, err := e.svc.FolderSizes(t.Context(), e.id, e.dir, "")
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]fs.FolderSize{}
	for _, f := range got.Folders {
		sizes[f.Path] = f
	}
	if f := sizes[e.path("real")]; f.Size < 2_000_000 || f.AtLeast {
		t.Errorf("real = %+v", f)
	}
	// One file, hard-linked: both folders hold all of it, as backups do.
	for _, name := range []string{"b1", "b2"} {
		if f := sizes[e.path(name)]; f.Size < 5_000_000 || f.AtLeast {
			t.Errorf("%s = %+v", name, f)
		}
	}
	if f := sizes[e.path("part")]; f.Size < 1_000_000 || !f.AtLeast {
		t.Errorf("part = %+v; want at least", f)
	}
	if !slices.Equal(got.Locked, []string{e.path("Bücher")}) {
		t.Errorf("locked = %q", got.Locked)
	}
	if len(sizes) != 4 || got.Partial {
		t.Errorf("sizes = %+v, partial %v; want 4 folders, the link not among them", got.Folders, got.Partial)
	}

	// A folder opened through a link measures like any other.
	got, err = e.svc.FolderSizes(t.Context(), e.id, e.path("lnk"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Folders) != 1 || got.Folders[0].Path != e.path("lnk/kid") || got.Folders[0].Size < 2_000_000 {
		t.Errorf("through a link = %+v", got.Folders)
	}
}

// What du skips because it is on another disk is missing from the sum.
func TestFolderSizesWithADiskMountedInside(t *testing.T) {
	e := setup(t)
	e.run(t, "cd "+shellx.Quote(e.dir)+" && mkdir -p mnt/backup plain top && ln -s . again")
	inside, top := e.path("mnt/backup"), e.path("top")
	testsshd.Exec(t, "mount", "-t", "tmpfs", "tmpfs", inside)
	t.Cleanup(func() { testsshd.Exec(t, "umount", inside) })
	testsshd.Exec(t, "mount", "-t", "tmpfs", "tmpfs", top)
	t.Cleanup(func() { testsshd.Exec(t, "umount", top) })

	for _, dir := range []string{e.dir, e.path("again")} {
		got, err := e.svc.FolderSizes(t.Context(), e.id, dir, "")
		if err != nil {
			t.Fatal(err)
		}
		atLeast := map[string]bool{}
		for _, f := range got.Folders {
			atLeast[f.Path] = f.AtLeast
		}
		want := map[string]bool{dir + "/mnt": true, dir + "/plain": false}
		if !maps.Equal(atLeast, want) || got.Partial {
			t.Errorf("%s: at least = %v, partial %v; want %v, top not among them", dir, atLeast, got.Partial, want)
		}
	}
}

func TestCancelledFolderSizesLeavesNothingRunning(t *testing.T) {
	e := setup(t)
	t.Cleanup(func() { e.run(t, "pkill -KILL -u tester -x du; true") })
	// du has to be at work when the cancel comes, so it is frozen as soon as
	// it starts. timeout wakes it when it passes the end on.
	frozen := make(chan string, 1)
	go func() {
		client, err := e.m.Client(e.id)
		if err != nil {
			frozen <- err.Error()
			return
		}
		sess, err := client.NewSession()
		if err != nil {
			frozen <- err.Error()
			return
		}
		defer func() { _ = sess.Close() }()
		if err := sess.Run(`for i in $(seq 500); do pkill -STOP -u tester -x du && exit 0; sleep 0.01; done; exit 1`); err != nil {
			frozen <- "du was never seen: " + err.Error()
			return
		}
		frozen <- ""
	}()
	time.Sleep(200 * time.Millisecond) // let that loop start

	done := make(chan error, 1)
	go func() {
		_, err := e.svc.FolderSizes(context.Background(), e.id, "/", "t1")
		done <- err
	}()
	if why := <-frozen; why != "" {
		t.Fatal(why)
	}
	const left = `pgrep -a -u tester -f '[d]u -b -l -D' || true`
	if e.run(t, left) == "" {
		t.Fatal("du is not running before the cancel")
	}
	e.svc.CancelSearch("t1")
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v; want context.Canceled", err)
	}
	var still string
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if still = e.run(t, left); still == "" {
			return
		}
	}
	t.Errorf("still running 4 s after the cancel:\n%s", still)
}
