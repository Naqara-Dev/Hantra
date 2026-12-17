//go:build !windows

package dockerx

import "os/exec"

func hideWindow(*exec.Cmd) {}
