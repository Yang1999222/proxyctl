package api

import (
	"context"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/pipeline"
)

// startCoreEnv applies the same checks as POST /api/start (no HTTP).
// Start always recompiles from intent; a leftover config.yaml is never booted.
func startCoreEnv(e env) error {
	if err := VerifyAndMigrateStartup(); err != nil {
		return err
	}
	st, err := e.loadStore()
	if err != nil {
		return err
	}
	if _, err := pipeline.Apply(context.Background(), pipeline.ApplyRequest{
		Paths: e.pipelinePaths(),
		Store: st,
	}); err != nil {
		return err
	}
	resolved, err := core.ResolveCore("", paths.DefaultCore(e.dataRoot))
	if err != nil {
		return err
	}
	bin := resolved.Path
	lockPath, err := core.FindLockPath()
	if err != nil {
		return err
	}
	lock, err := core.LoadLock(lockPath)
	if err != nil {
		return err
	}
	if err := core.VerifyResolved(resolved, lock); err != nil {
		return err
	}
	if err := core.TestConfig(bin, e.runtimeDir, e.configYAML); err != nil {
		return err
	}
	ctrl := core.NewController(e.sock)
	if core.Inspect(e.pid, ctrl).ControllerAlive {
		return nil
	}
	if err := core.Start(core.Paths{
		Binary: bin, HomeDir: e.runtimeDir, Config: e.configYAML,
		PidFile: e.pid, LogFile: e.log, Controller: e.sock,
	}); err != nil {
		return err
	}
	if err := ensurePortListening(st.Port); err != nil {
		_ = core.Stop(e.pid, e.sock, e.runtimeDir, bin)
		return err
	}
	return markCoreDesired(e.stateRoot, coreDesiredRunning)
}
