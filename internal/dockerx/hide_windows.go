//go:build windows

package dockerx

import (
	"os/exec"
	"syscall"
)

// hideWindow stops a console window flashing for every docker call.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
