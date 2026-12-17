//go:build windows

package mcp

func umask(m int) int { return 0 }
