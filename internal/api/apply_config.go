package api

import (
	"context"
	"os"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// applyStoreConfig writes/compiles config; reloads Mihomo when controller is alive.
func (e env) applyStoreConfig(st store.Store) (reloaded bool, err error) {
	if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
		return false, err
	}
	yamlBytes, err := e.compile(st)
	if err != nil {
		return false, err
	}
	tmpCfg := e.configYAML + ".check"
	if err := store.WriteBytes(tmpCfg, yamlBytes); err != nil {
		return false, err
	}
	defer os.Remove(tmpCfg)
	if bin, err := core.ResolveBinary("", paths.DefaultCore(e.dataRoot)); err == nil {
		if err := core.TestConfig(bin, e.runtimeDir, tmpCfg); err != nil {
			return false, err
		}
	}
	ctrl := core.NewController(e.sock)
	if core.Inspect(e.pid, ctrl).ControllerAlive {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := core.PersistAndReload(ctx, ctrl, e.configYAML, paths.ConfigBackup(e.stateRoot), yamlBytes); err != nil {
			return false, err
		}
		_, _ = core.FlushConnectionsAfterReload(ctx, ctrl, st.Diagnostics.FlushConnectionsAfterReload)
		e.recordApplied(st)
		return true, nil
	}
	if err := store.WriteBytes(e.configYAML, yamlBytes); err != nil {
		return false, err
	}
	e.recordApplied(st)
	return false, nil
}
