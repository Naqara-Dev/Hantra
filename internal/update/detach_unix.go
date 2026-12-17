//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

// detach lets the child outlive Hantra.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
