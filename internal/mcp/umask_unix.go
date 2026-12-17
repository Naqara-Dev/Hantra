//go:build !windows

package mcp

import "syscall"

func umask(m int) int { return syscall.Umask(m) }
