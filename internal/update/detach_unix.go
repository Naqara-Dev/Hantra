//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

// startDetached starts the child in its own session so it outlives Hantra.
func startDetached(cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}
