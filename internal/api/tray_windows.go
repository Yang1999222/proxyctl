package api

import (
	"github.com/Yang1999222/proxyctl/internal/core"
)

// DesktopCoreExited excludes normal stops (which remove the PID record)
// and ignores transient read failures and records from older versions.
func DesktopCoreExited() bool {
	e, err := openEnv()
	if err != nil {
		return false
	}
	s, err := loadDesktopSession(e.stateRoot)
	return err == nil && s.LastDesired == coreDesiredRunning && core.RecordedChildExited(e.pid)
}

// DesktopRestorePreference shares the existing setting with the desktop API.
func DesktopRestorePreference(on *bool) (bool, error) {
	e, err := openEnv()
	if err != nil {
		return false, err
	}
	var s DesktopSession
	if on == nil {
		s, err = loadDesktopSession(e.stateRoot)
	} else {
		s, err = setRestoreCoreOnLaunch(e.stateRoot, *on)
	}
	return s.RestoreCoreOnLaunch, err
}
