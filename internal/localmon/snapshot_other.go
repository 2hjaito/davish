//go:build (!linux && !darwin && !windows) || ios

package localmon

import "davish/internal/sysmon"

func snapshot() (sysmon.Snapshot, error) { return sysmon.Snapshot{}, ErrUnsupported }
