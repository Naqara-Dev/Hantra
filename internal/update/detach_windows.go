//go:build windows

package update

import (
	"os/exec"
	"syscall"
)

const detachedProcess = 0x00000008

// detach lets the child outlive Hantra, without a console window.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP, HideWindow: true}
}
