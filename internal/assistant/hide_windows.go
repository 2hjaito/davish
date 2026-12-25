package assistant

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps a console program from opening a console window.
const createNoWindow = 0x08000000

// hide starts the agent without a console window.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
