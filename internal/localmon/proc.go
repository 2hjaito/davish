package localmon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"davish/internal/sysmon"
)

// procFiles are the sections sysmon.ParseProc reads, by their path under
// /proc. Only diskstats may be missing.
var procFiles = []struct{ section, path string }{
	{"stat", "stat"},
	{"meminfo", "meminfo"},
	{"loadavg", "loadavg"},
	{"uptime", "uptime"},
	{"netdev", "net/dev"},
	{"diskstats", "diskstats"},
}

// readProc reads the Linux counters under procDir (/proc) and the disk
// names in blockDir (/sys/block), the same files the server collector
// prints, and parses them the same way.
func readProc(procDir, blockDir string) (sysmon.Snapshot, error) {
	s := make(map[string][]string, len(procFiles)+1)
	for _, f := range procFiles {
		b, err := os.ReadFile(filepath.Join(procDir, f.path)) //nolint:gosec // fixed names under /proc, or the test fixture
		if err != nil {
			if f.section == "diskstats" {
				continue
			}
			return sysmon.Snapshot{}, fmt.Errorf("read %s: %w", f.path, err)
		}
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		if f.section == "stat" {
			lines = cpuLines(lines)
		}
		s[f.section] = lines
	}
	// Without /sys/block no disk counts as whole, so disk I/O is left out.
	if entries, err := os.ReadDir(blockDir); err == nil {
		for _, e := range entries {
			s["block"] = append(s["block"], e.Name())
		}
	}
	return sysmon.ParseProc(s)
}

// cpuLines keeps the cpu lines of /proc/stat, as the collector's
// grep '^cpu' does; the parser reads nothing else.
func cpuLines(lines []string) []string {
	out := lines[:0:0]
	for _, l := range lines {
		if strings.HasPrefix(l, "cpu") {
			out = append(out, l)
		}
	}
	return out
}
