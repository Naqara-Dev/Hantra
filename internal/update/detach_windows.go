//go:build windows

package update

import (
	"os/exec"
	"syscall"
)

const (
	createNoWindow         = 0x08000000
	createBreakawayFromJob = 0x01000000
)

// startDetached starts the child so it outlives Hantra, without a console
// window. DETACHED_PROCESS is not used on purpose: PowerShell started with
// no console at all exits before running its script. Breaking away from
// the parent's job keeps the child alive when the job closes with us; a
// job that forbids it gets a plain start instead.
func startDetached(cmd *exec.Cmd) error {
	flags := uint32(createNoWindow | syscall.CREATE_NEW_PROCESS_GROUP)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags | createBreakawayFromJob, HideWindow: true}
	if err := cmd.Start(); err == nil {
		return nil
	}
	retry := exec.Command(cmd.Path, cmd.Args[1:]...)
	retry.Dir, retry.Env = cmd.Dir, cmd.Env
	retry.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
	return retry.Start()
}
