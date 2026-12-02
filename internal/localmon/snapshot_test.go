//go:build linux || darwin || windows

package localmon

import (
	"testing"
	"time"

	"davish/internal/sysmon"
)

// TestSnapshotThisComputer reads the real counters twice, as the collector
// will, and checks the tick sysmon.Rate makes of them is sane.
func TestSnapshotThisComputer(t *testing.T) {
	s := New()
	first, err := s.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	second, err := s.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	tick := sysmon.Rate("local", first, second)
	if tick.CPU < 0 || tick.CPU > 100 {
		t.Errorf("cpu = %v", tick.CPU)
	}
	if tick.MemTotal == 0 || tick.MemUsed > tick.MemTotal {
		t.Errorf("mem used %d of %d", tick.MemUsed, tick.MemTotal)
	}
	if len(tick.Mounts) != 1 || tick.Mounts[0].Size == 0 || tick.DiskPct < 0 || tick.DiskPct > 100 {
		t.Errorf("mounts = %+v", tick.Mounts)
	}
	for _, n := range second.Ifaces {
		if n.Name == "lo" || n.Name == "lo0" {
			t.Errorf("loopback %s should be left out", n.Name)
		}
	}
	if tick.Load1 < 0 || tick.SwapUsed > tick.SwapTotal {
		t.Errorf("load %v, swap %d of %d", tick.Load1, tick.SwapUsed, tick.SwapTotal)
	}
	if tick.Uptime <= 0 || len(tick.Cores) == 0 {
		t.Errorf("uptime %v, %d cores", tick.Uptime, len(tick.Cores))
	}
}
