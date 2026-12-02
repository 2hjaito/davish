//go:build !linux && !darwin

package localmon

import "davish/internal/sysmon"

func snapshot() (sysmon.Snapshot, error) { return sysmon.Snapshot{}, ErrUnsupported }
