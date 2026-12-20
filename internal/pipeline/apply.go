// Package pipeline is the single runtime-config apply path:
// intent (sources.json) -> compile -> redline verification -> core SHA-256
// gate -> persist / hot reload, rolling back to the last good YAML on failure.
package pipeline

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// Paths groups the on-disk locations used by apply and start.
type Paths struct {
	ConfigRoot string
	StateRoot  string
	DataRoot   string
	StorePath  string
	LockPath   string
	RuntimeDir string
	ConfigYAML string
	Sock       string
	PID        string
	Log        string
}

// ApplyRequest is one intent-to-runtime apply.
type ApplyRequest struct {
	Paths            Paths
	Store            store.Store
	ExplicitCore     string
	SaveStore        bool
	ExpectedRevision int
}

// ApplyResult reports whether Mihomo was hot-reloaded.
type ApplyResult struct {
	Reloaded          bool
	ConnectionsClosed int
	YAML              []byte
}

var compileStore = func(s store.Store, opt compiler.Options) ([]byte, error) {
	return compiler.Compile(s, opt)
}

// SetCompileHookForTest replaces the compile step. Tests must restore it.
func SetCompileHookForTest(fn func(store.Store, compiler.Options) ([]byte, error)) (restore func()) {
	prev := compileStore
	if fn == nil {
		compileStore = func(s store.Store, opt compiler.Options) ([]byte, error) {
			return compiler.Compile(s, opt)
		}
	} else {
		compileStore = fn
	}
	return func() { compileStore = prev }
}

// Apply compiles intent, checks redlines and the core digest, then writes or
// hot-reloads runtime YAML. Compile/redline/SHA failure writes nothing.
// Reload failure restores the previous YAML.
func Apply(ctx context.Context, req ApplyRequest) (ApplyResult, error) {
	p := req.Paths
	if err := paths.EnsureDirs(p.ConfigRoot, p.StateRoot); err != nil {
		return ApplyResult{}, err
	}
	yamlBytes, err := compileIntent(req.Store, p.Sock)
	if err != nil {
		return ApplyResult{}, err
	}
	if err := preflightCore(p, req.ExplicitCore, yamlBytes); err != nil {
		return ApplyResult{}, err
	}

	oldYAML, _ := os.ReadFile(p.ConfigYAML)
	ctrl := core.NewController(p.Sock)
	alive := core.Inspect(p.PID, ctrl).ControllerAlive
	reloaded := false
	closed := 0
	if alive {
		if ctx == nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
		}
		if err := core.PersistAndReload(ctx, ctrl, p.ConfigYAML, paths.ConfigBackup(p.StateRoot), yamlBytes); err != nil {
			return ApplyResult{}, err
		}
		reloaded = true
		closed, _ = core.FlushConnectionsAfterReload(ctx, ctrl, req.Store.Diagnostics.FlushConnectionsAfterReload)
	} else if err := store.WriteBytes(p.ConfigYAML, yamlBytes); err != nil {
		return ApplyResult{}, err
	}

	if req.SaveStore {
		st := req.Store
		if err := st.Save(p.StorePath, p.LockPath, req.ExpectedRevision); err != nil {
			_ = restoreYAML(ctx, p, ctrl, alive, oldYAML)
			return ApplyResult{}, err
		}
	}
	_ = store.SaveAppliedRuntime(paths.AppliedRoute(p.StateRoot), req.Store)
	return ApplyResult{Reloaded: reloaded, ConnectionsClosed: closed, YAML: yamlBytes}, nil
}

func compileIntent(st store.Store, sock string) ([]byte, error) {
	if err := st.NormalizeRoute(); err != nil {
		return nil, err
	}
	yamlBytes, err := compileStore(st, compiler.Options{Controller: sock})
	if err != nil {
		return nil, err
	}
	if err := compiler.VerifyRuntimeRedlines(yamlBytes); err != nil {
		return nil, fmt.Errorf("红线校验失败：%w", err)
	}
	return yamlBytes, nil
}

func preflightCore(p Paths, explicitCore string, yamlBytes []byte) error {
	resolved, err := core.ResolveCore(explicitCore, paths.DefaultCore(p.DataRoot))
	if err != nil {
		return nil
	}
	lockPath, lerr := core.FindLockPath()
	if lerr != nil {
		return lerr
	}
	lock, lerr := core.LoadLock(lockPath)
	if lerr != nil {
		return lerr
	}
	if err := core.VerifyResolvedDigest(resolved, lock); err != nil {
		return err
	}
	tmpCfg := p.ConfigYAML + ".check"
	if err := store.WriteBytes(tmpCfg, yamlBytes); err != nil {
		return err
	}
	defer os.Remove(tmpCfg)
	return core.TestConfig(resolved.Path, p.RuntimeDir, tmpCfg)
}

func restoreYAML(ctx context.Context, p Paths, ctrl core.Controller, wasAlive bool, oldYAML []byte) error {
	if len(oldYAML) == 0 {
		return nil
	}
	if err := store.WriteBytes(p.ConfigYAML, oldYAML); err != nil {
		return err
	}
	if wasAlive {
		if ctx == nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
		}
		_ = core.ReloadYAML(ctx, ctrl, oldYAML)
	}
	return nil
}
