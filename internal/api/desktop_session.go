package api

import (
	"encoding/json"
	"errors"
	"os"
	"sync"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	coreDesiredRunning = "running"
	coreDesiredStopped = "stopped"
)

// DesktopSession is persisted desktop launch / core preference (opt-in restore).
type DesktopSession struct {
	RestoreCoreOnLaunch bool `json:"restore_core_on_launch"`
	UpdateReminders     bool `json:"update_reminders"`
	// AdvancedFeatures is filled from the store on API responses. It is not
	// persisted in desktop-session.json; leftover or missing session values stay off.
	AdvancedFeatures bool   `json:"advanced_features"`
	LastDesired      string `json:"last_desired,omitempty"` // running | stopped
}

func defaultDesktopSession() DesktopSession {
	return DesktopSession{RestoreCoreOnLaunch: false, LastDesired: coreDesiredStopped}
}

func loadDesktopSession(stateRoot string) (DesktopSession, error) {
	p := paths.DesktopSessionPath(stateRoot)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultDesktopSession(), nil
		}
		return DesktopSession{}, err
	}
	var s DesktopSession
	if err := json.Unmarshal(b, &s); err != nil {
		return DesktopSession{}, err
	}
	if s.LastDesired == "" {
		s.LastDesired = coreDesiredStopped
	}
	// Session file is not authoritative for the advanced switch.
	s.AdvancedFeatures = false
	return s, nil
}

func saveDesktopSession(stateRoot string, s DesktopSession) error {
	if s.LastDesired != coreDesiredRunning && s.LastDesired != coreDesiredStopped {
		return errors.New("invalid last_desired")
	}
	s.AdvancedFeatures = false
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteBytes(paths.DesktopSessionPath(stateRoot), b)
}

func shouldRestoreCore(sess DesktopSession) bool {
	return sess.RestoreCoreOnLaunch && sess.LastDesired == coreDesiredRunning
}

// Tray actions, HTTP requests and shutdown share the same session file.
// Serialize the entire read-modify-write so changing one field preserves the others.
var desktopSessionMu sync.Mutex

func updateDesktopSession(stateRoot string, change func(*DesktopSession)) (DesktopSession, error) {
	desktopSessionMu.Lock()
	defer desktopSessionMu.Unlock()
	sess, err := loadDesktopSession(stateRoot)
	if err != nil {
		return DesktopSession{}, err
	}
	change(&sess)
	return sess, saveDesktopSession(stateRoot, sess)
}

func markCoreDesired(stateRoot, desired string) error {
	_, err := updateDesktopSession(stateRoot, func(s *DesktopSession) {
		s.LastDesired = desired
	})
	return err
}

func setRestoreCoreOnLaunch(stateRoot string, on bool) (DesktopSession, error) {
	return updateDesktopSession(stateRoot, func(s *DesktopSession) {
		s.RestoreCoreOnLaunch = on
	})
}

func snapshotCoreDesiredFromRuntime(e env) error {
	ctrl := core.NewController(e.sock)
	st := core.Inspect(e.pid, ctrl)
	desired := coreDesiredStopped
	if st.ControllerAlive {
		desired = coreDesiredRunning
	}
	return markCoreDesired(e.stateRoot, desired)
}
