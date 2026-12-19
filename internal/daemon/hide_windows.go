package daemon

import (
	"os/exec"
	"syscall"
)

// hideWindow stops a console helper from flashing a window.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000, HideWindow: true} // CREATE_NO_WINDOW
}
