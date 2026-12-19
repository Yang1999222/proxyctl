package core

import (
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsCoreProcessHasNoConsoleWindow(t *testing.T) {
	core := coreProcessAttributes().CreationFlags
	if core&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("core flags %#x: missing CREATE_NO_WINDOW", core)
	}
	if core&syscall.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("core flags %#x: missing CREATE_NEW_PROCESS_GROUP", core)
	}
	if probe := probeProcessAttributes().CreationFlags; probe&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("probe flags %#x: missing CREATE_NO_WINDOW", probe)
	}
}
