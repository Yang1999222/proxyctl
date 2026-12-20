package api

import (
	"bytes"
	"os"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func (e env) recordApplied(st store.Store) {
	_ = store.SaveAppliedRuntime(paths.AppliedRoute(e.stateRoot), st)
}

func (e env) runtimeApplyView(st store.Store) (pending bool, applied store.AppliedRuntime) {
	compiled, compileErr := e.compile(st)
	disk, readErr := os.ReadFile(e.configYAML)
	if compileErr == nil && readErr == nil && bytes.Equal(compiled, disk) {
		return false, store.SnapshotApplied(st)
	}
	if snap, err := store.LoadAppliedRuntime(paths.AppliedRoute(e.stateRoot)); err == nil {
		snap.RefreshAppliedNames(st)
		return true, snap
	}
	pending = st.Selected != "" || len(st.RouteHops) > 0
	if readErr == nil {
		// Runtime config exists but no snapshot: treat as pending when compile drifted.
		pending = true
	}
	return pending, store.AppliedRuntime{Hops: []store.AppliedHop{}}
}
