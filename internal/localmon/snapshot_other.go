//go:build !linux && !darwin && !windows

package localmon

import "davish/internal/sysmon"

func snapshot() (sysmon.Snapshot, error) { return sysmon.Snapshot{}, ErrUnsupported }
