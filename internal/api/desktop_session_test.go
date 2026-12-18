package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShouldRestoreCoreRequiresOptIn(t *testing.T) {
	if shouldRestoreCore(DesktopSession{RestoreCoreOnLaunch: false, LastDesired: coreDesiredRunning}) {
		t.Fatal("opt-out must not restore")
	}
	if shouldRestoreCore(DesktopSession{RestoreCoreOnLaunch: true, LastDesired: coreDesiredStopped}) {
		t.Fatal("last stopped must not restore")
	}
	if !shouldRestoreCore(DesktopSession{RestoreCoreOnLaunch: true, LastDesired: coreDesiredRunning}) {
		t.Fatal("opt-in + last running should restore")
	}
}

func TestDesktopSessionPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PROXYCTL_STATE", dir)
	t.Setenv("PROXYCTL_HOME", t.TempDir())

	def, err := loadDesktopSession(dir)
	if err != nil || def.RestoreCoreOnLaunch {
		t.Fatalf("default: %+v err=%v", def, err)
	}
	if err := markCoreDesired(dir, coreDesiredRunning); err != nil {
		t.Fatal(err)
	}
	sess, err := loadDesktopSession(dir)
	if err != nil || sess.LastDesired != coreDesiredRunning {
		t.Fatalf("loaded: %+v err=%v", sess, err)
	}
	on, err := setRestoreCoreOnLaunch(dir, true)
	if err != nil || !on.RestoreCoreOnLaunch {
		t.Fatalf("set on: %+v err=%v", on, err)
	}
}

func TestRestoreCoreOnLaunchWithoutInitIsNoOp(t *testing.T) {
	t.Setenv("PROXYCTL_HOME", t.TempDir())
	t.Setenv("PROXYCTL_STATE", t.TempDir())
	RestoreCoreOnDesktopLaunch() // no panic; no mihomo without full init
}

func TestDesktopSessionPatchHandler(t *testing.T) {
	st := t.TempDir()
	t.Setenv("PROXYCTL_STATE", st)
	t.Setenv("PROXYCTL_HOME", t.TempDir())

	srv := NewInProcessServer()
	req := httptest.NewRequest(http.MethodPatch, "/api/desktop/session", strings.NewReader(`{"restore_core_on_launch":true}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	req2 := httptest.NewRequest(http.MethodGet, "/api/desktop/session", nil)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), `"restore_core_on_launch":true`) {
		t.Fatalf("get: %d %s", rec2.Code, rec2.Body.String())
	}
}

func TestDesktopSessionConcurrentChanges(t *testing.T) {
	dir := t.TempDir()
	errs := make(chan error, 3)
	go func() { errs <- markCoreDesired(dir, coreDesiredRunning) }()
	go func() {
		_, err := setRestoreCoreOnLaunch(dir, true)
		errs <- err
	}()
	go func() {
		_, err := updateDesktopSession(dir, func(s *DesktopSession) { s.UpdateReminders = true })
		errs <- err
	}()
	for i := 0; i < 3; i++ {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	s, err := loadDesktopSession(dir)
	if err != nil || !s.UpdateReminders || !shouldRestoreCore(s) {
		t.Fatalf("lost a session update: %+v, %v", s, err)
	}
}
