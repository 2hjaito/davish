package localmon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadProcFixture(t *testing.T) {
	snap, err := readProc("testdata/proc", "testdata/block")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(snap.Cores); got != 15 {
		t.Errorf("cores = %d, want 15", got)
	}
	if snap.CPU.User != 8599 || snap.CPU.Idle != 8422285 {
		t.Errorf("cpu = %+v", snap.CPU)
	}
	if snap.Mem.Total != 8125796*1024 || snap.Mem.Available != 7500692*1024 {
		t.Errorf("mem = %+v", snap.Mem)
	}
	if snap.Uptime != 5630.33 || snap.Load1 != 0.02 || snap.Procs != 339 {
		t.Errorf("uptime %v load1 %v procs %d", snap.Uptime, snap.Load1, snap.Procs)
	}
	for _, n := range snap.Ifaces {
		if n.Name == "lo" || n.Name == "tunl0" {
			t.Errorf("interface %s should be left out", n.Name)
		}
	}
	// loop0, ram0 and nbd0 are in /sys/block too, but are not disks.
	var disks []string
	for _, d := range snap.Disks {
		disks = append(disks, d.Name)
	}
	if len(disks) != 2 || disks[0] != "vda" || disks[1] != "vdb" {
		t.Errorf("disks = %v, want [vda vdb]", disks)
	}
	if len(snap.Mounts) != 0 || len(snap.GPUs) != 0 || snap.Health != nil {
		t.Errorf("readProc should leave mounts, GPUs and health to others: %+v", snap)
	}
}

// copyProc copies the fixture without the named files.
func copyProc(t *testing.T, without ...string) string {
	t.Helper()
	dir := t.TempDir()
	skip := map[string]bool{}
	for _, w := range without {
		skip[w] = true
	}
	for _, f := range procFiles {
		if skip[f.path] {
			continue
		}
		b, err := os.ReadFile(filepath.Join("testdata/proc", f.path)) //nolint:gosec // the fixture's own files
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(dir, f.path)
		// dst is under t.TempDir, named from procFiles.
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil { //nolint:gosec // see above
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, b, 0o600); err != nil { //nolint:gosec // see above
			t.Fatal(err)
		}
	}
	return dir
}

func TestReadProcWithoutDiskstats(t *testing.T) {
	snap, err := readProc(copyProc(t, "diskstats"), "testdata/block")
	if err != nil {
		t.Fatalf("a missing diskstats should only drop disk I/O: %v", err)
	}
	if len(snap.Disks) != 0 {
		t.Errorf("disks = %v", snap.Disks)
	}
}

func TestReadProcWithoutBlock(t *testing.T) {
	snap, err := readProc("testdata/proc", filepath.Join(t.TempDir(), "none"))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Disks) != 0 {
		t.Errorf("no disk is whole without /sys/block: %v", snap.Disks)
	}
}

func TestReadProcMissingRequiredFile(t *testing.T) {
	for _, f := range []string{"stat", "meminfo", "loadavg", "uptime", "net/dev"} {
		if _, err := readProc(copyProc(t, f), "testdata/block"); err == nil {
			t.Errorf("no error without %s", f)
		}
	}
}

func TestMountOf(t *testing.T) {
	const gib = 1 << 30
	tests := []struct {
		name              string
		size, free, avail uint64
		used              uint64
		pct               float64
	}{
		// 5% reserved for root: 50 used of 95 usable is 52.6%, rounded up.
		{"reserved blocks", 100 * gib, 50 * gib, 45 * gib, 50 * gib, 53},
		{"empty", 100 * gib, 100 * gib, 100 * gib, 0, 0},
		{"full", 100 * gib, 0, 0, 100 * gib, 100},
		{"nothing", 0, 0, 0, 0, 0},
		{"free over size", 10, 20, 20, 0, 0},
	}
	for _, tc := range tests {
		m := mountOf("/", tc.size, tc.free, tc.avail)
		if m.Used != tc.used || m.Pct != tc.pct || m.Path != "/" || m.Size != tc.size || m.Avail != tc.avail {
			t.Errorf("%s: got %+v, want used %d pct %v", tc.name, m, tc.used, tc.pct)
		}
	}
}
