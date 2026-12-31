//go:build windows

package conn

import (
	"errors"

	"golang.org/x/sys/windows"
)

// pipeBusy tells a pipe whose every instance is taken from a pipe that is not
// there, is not ours, or belongs to an agent that is not running. It reads the
// error code, not the message: Windows translates "All pipe instances are
// busy." on a German or Vietnamese install, and a retry that matches English
// text would never fire there (#666).
func pipeBusy(err error) bool {
	return errors.Is(err, windows.ERROR_PIPE_BUSY)
}
