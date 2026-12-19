package api

import (
	"fmt"
	"os"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
)

// DesktopLaunchHooks runs first-start provisioning and optional core restore on Wails startup.
func DesktopLaunchHooks() {
	bootstrapStoreOnWindowsDesktop()
	RestoreCoreOnDesktopLaunch()
}

// RestoreCoreOnDesktopLaunch restarts Mihomo only when the user opted in and last session was running.
// Refuses to start core if startup ACL/reparse verification fails; other errors are best effort.
func RestoreCoreOnDesktopLaunch() {
	if err := VerifyAndMigrateStartup(); err != nil {
		fmt.Fprintf(os.Stderr, "error: startup security verification failed: %v\n", err)
		return
	}
	e, err := openEnv()
	if err != nil {
		return
	}
	sess, err := loadDesktopSession(e.stateRoot)
	if err != nil || !shouldRestoreCore(sess) {
		return
	}
	_ = startCoreEnv(e)
}

// SnapshotDesktopCoreBeforeQuit records running/stopped before optional stop on window close.
func SnapshotDesktopCoreBeforeQuit() {
	e, err := openEnv()
	if err != nil {
		return
	}
	_ = snapshotCoreDesiredFromRuntime(e)
}

// StopCoreBestEffort stops a running Mihomo child if proxyctl state is initialized.
func StopCoreBestEffort() {
	e, err := openEnv()
	if err != nil {
		return
	}
	bin, _ := core.ResolveBinary("", paths.DefaultCore(e.dataRoot))
	_ = core.Stop(e.pid, e.sock, e.runtimeDir, bin)
}