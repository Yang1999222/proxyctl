package api

import (
	"os"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
)

func TestWindowsTraySession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PROXYCTL_STATE", dir)
	if on, err := DesktopRestorePreference(nil); err != nil || on {
		t.Fatal("restore must default off")
	}
	if err := markCoreDesired(dir, coreDesiredRunning); err != nil {
		t.Fatal(err)
	}
	on := true
	if _, err := DesktopRestorePreference(&on); err != nil {
		t.Fatal(err)
	}
	s, err := loadDesktopSession(dir)
	if err != nil || !shouldRestoreCore(s) {
		t.Fatal("preference clobbered last desired state")
	}
	if err := os.MkdirAll(paths.RuntimeDir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	path := paths.PidPath(dir)
	if DesktopCoreExited() {
		t.Fatal("normal stop flagged as crash")
	}
	if err := core.WritePID(path, core.PidRecord{PID: os.Getpid(), Created: 1}); err != nil {
		t.Fatal(err)
	}
	if !DesktopCoreExited() {
		t.Fatal("reused PID should indicate original child exited")
	}
	if err := markCoreDesired(dir, coreDesiredStopped); err != nil || DesktopCoreExited() {
		t.Fatal("unexpected alert after stop")
	}
}
