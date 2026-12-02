package localmon

import (
	"math"

	"davish/internal/sysmon"
)

// mountOf is a filesystem as df reports it, from its size, free bytes and
// bytes available to a normal user. Like df's Capacity, the percent leaves
// out the blocks reserved for root and is rounded up, so the menu bar reads
// the same for this computer as for a server.
func mountOf(path string, size, free, avail uint64) sysmon.Mount {
	m := sysmon.Mount{Path: path, Size: size, Avail: avail}
	if free < size {
		m.Used = size - free
	}
	if usable := m.Used + m.Avail; usable > 0 {
		m.Pct = math.Ceil(100 * float64(m.Used) / float64(usable))
	}
	return m
}
