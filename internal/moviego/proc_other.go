//go:build !windows

package moviego

import "syscall"

func bridgeSysProcAttr() *syscall.SysProcAttr { return nil }
