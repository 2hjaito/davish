// Package localmon reads the counters of the computer Davish runs on, for
// the menu bar and widgets while no server is connected (ADR 0037). It
// reads only what the operating system already counts: it runs no command,
// writes nothing and sends nothing anywhere.
package localmon

import (
	"errors"

	"davish/internal/sysmon"
)

// ErrUnsupported is returned on a system localmon cannot read.
var ErrUnsupported = errors.New("local metrics are not supported on this system")

// Sampler reads the counters one snapshot at a time. They are cumulative,
// like a server's: sysmon.Rate turns two snapshots into a tick.
type Sampler struct{}

// New returns a sampler for this computer.
func New() *Sampler { return &Sampler{} }

// Snapshot reads the counters now.
func (*Sampler) Snapshot() (sysmon.Snapshot, error) { return snapshot() }
