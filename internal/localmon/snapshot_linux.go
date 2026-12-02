package localmon

import (
	"fmt"

	"golang.org/x/sys/unix"

	"davish/internal/sysmon"
)

func snapshot() (sysmon.Snapshot, error) {
	snap, err := readProc("/proc", "/sys/block")
	if err != nil {
		return sysmon.Snapshot{}, err
	}
	var st unix.Statfs_t
	if err := unix.Statfs("/", &st); err != nil {
		return sysmon.Snapshot{}, fmt.Errorf("statfs /: %w", err)
	}
	bs := uint64(st.Bsize) //nolint:gosec // a block size is small and positive
	snap.Mounts = []sysmon.Mount{mountOf("/", st.Blocks*bs, st.Bfree*bs, st.Bavail*bs)}
	return snap, nil
}
