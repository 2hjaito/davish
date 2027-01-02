package wsl

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps a console program from opening a console window.
const createNoWindow = 0x08000000

// hide starts wsl.exe without a console window: Davish is a windowed app, and
// a console would flash on screen for every command it runs.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
