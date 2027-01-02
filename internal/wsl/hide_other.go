//go:build !windows

package wsl

import "os/exec"

// hide does nothing off Windows, where there is no console window to keep off
// the screen (and no wsl.exe to start).
func hide(*exec.Cmd) {}
