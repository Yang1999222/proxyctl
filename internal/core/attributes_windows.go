package core

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// The desktop build is a GUI process, so a console child would otherwise get its own
// visible console window, and closing that window kills the core.
func coreProcessAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}

func probeProcessAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
