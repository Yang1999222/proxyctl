package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/pipeline"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func writeApplyErr(w http.ResponseWriter, err error) {
	if err != nil && strings.Contains(err.Error(), "配置已被其他进程修改") {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeErr(w, http.StatusBadRequest, err)
}

func (e env) pipelinePaths() pipeline.Paths {
	return pipeline.Paths{
		ConfigRoot: e.configRoot,
		StateRoot:  e.stateRoot,
		DataRoot:   e.dataRoot,
		StorePath:  e.storePath,
		LockPath:   e.lockPath,
		RuntimeDir: e.runtimeDir,
		ConfigYAML: e.configYAML,
		Sock:       e.sock,
		PID:        e.pid,
		Log:        e.log,
	}
}

// applyStoreConfig writes/compiles config; reloads Mihomo when controller is alive.
func (e env) applyStoreConfig(st store.Store) (reloaded bool, err error) {
	res, err := pipeline.Apply(context.Background(), pipeline.ApplyRequest{
		Paths: e.pipelinePaths(),
		Store: st,
	})
	if err != nil {
		return false, err
	}
	return res.Reloaded, nil
}
