//go:build !windows

package core

import "syscall"

func coreProcessAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

func probeProcessAttributes() *syscall.SysProcAttr { return nil }
