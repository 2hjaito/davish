//go:build !windows

package assistant

import "os/exec"

// hide does nothing outside Windows, where no console window opens.
func hide(*exec.Cmd) {}
