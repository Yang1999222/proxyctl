package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/store"
	"github.com/Yang1999222/proxyctl/internal/unlockprobe"
)

const (
	maxUnlockProbeIDs         = 10
	defaultUnlockProbeTimeout = 15 * time.Second
	maxUnlockProbeTimeout     = 60 * time.Second
	maxUnlockProbeConcurrency = 4
)

// Test hooks. Production paths keep the defaults.
var (
	unlockProbeCoreAlive = func(e env) bool {
		ctrl := core.NewController(e.sock)
		return core.Inspect(e.pid, ctrl).ControllerAlive
	}
	unlockProbeFetch unlockprobe.FetchFunc = unlockprobe.Fetch
)

func (s *Server) handleNodesUnlockProbe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NodeIDs         []string `json:"node_ids"`
		Targets         []string `json:"targets"`
		Concurrency     int      `json:"concurrency"`
		TimeoutMS       int      `json:"timeout_ms"`
		Persist         *bool    `json:"persist"`
		OverwriteManual bool     `json:"overwrite_manual"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效 JSON"))
		return
	}
	ids, err := normalizeUnlockProbeIDs(body.NodeIDs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Diagnostics.NormalizeDiagnostics(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !st.Diagnostics.UnlockProbeEnabled {
		writeErr(w, http.StatusForbidden, fmt.Errorf("解锁探测未启用"))
		return
	}

	targets, err := unlockprobe.ResolveTargets(body.Targets, st.Diagnostics.UnlockProbeTargets)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	if !unlockProbeCoreAlive(e) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("核心未运行"))
		return
	}
	if len(st.RouteHops) == 0 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("空链路"))
		return
	}
	if strings.TrimSpace(st.Selected) == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("未选择出口"))
		return
	}
	proxyURL := st.ProxyURLH()
	if _, err := exitgate.ValidateProxyURL(proxyURL); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("本地代理未就绪"))
		return
	}

	timeout := defaultUnlockProbeTimeout
	if body.TimeoutMS > 0 {
		timeout = time.Duration(body.TimeoutMS) * time.Millisecond
	}
	if timeout > maxUnlockProbeTimeout {
		timeout = maxUnlockProbeTimeout
	}
	persist := true
	if body.Persist != nil {
		persist = *body.Persist
	}
	_ = body.Concurrency // A1 probes only the selected exit; concurrency is accepted then ignored.
	if body.Concurrency > maxUnlockProbeConcurrency {
		body.Concurrency = maxUnlockProbeConcurrency
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout*time.Duration(len(targets))+5*time.Second)
	defer cancel()

	results := make([]map[string]any, 0, len(ids))
	var persistPatch map[string]store.UnlockEntry
	persistNode := ""
	for _, id := range ids {
		n, ok := st.Find(id)
		if !ok {
			n, ok = st.FindByName(id)
		}
		if !ok {
			results = append(results, map[string]any{"node_id": id, "ok": false, "error": "节点不存在"})
			continue
		}
		if n.ID != st.Selected {
			results = append(results, map[string]any{
				"node_id": n.ID,
				"name":    n.Name,
				"ok":      false,
				"error":   "A1 仅探测当前选中出口",
			})
			continue
		}
		probed, err := unlockprobe.ProbeTargets(ctx, unlockprobe.Options{
			ProxyURL: proxyURL,
			Targets:  targets,
			Timeout:  timeout,
			Fetch:    unlockProbeFetch,
		})
		if err != nil {
			results = append(results, map[string]any{
				"node_id": n.ID, "name": n.Name, "ok": false, "error": err.Error(),
			})
			continue
		}
		row := map[string]any{
			"node_id":    n.ID,
			"name":       n.Name,
			"ok":         true,
			"route_mode": "selected_exit",
			"targets":    probed,
			"persisted":  false,
		}
		if persist {
			persistPatch = unlockprobe.ProbeUnlockMap(probed)
			persistNode = n.ID
		}
		results = append(results, row)
	}

	if persist && persistNode != "" && len(persistPatch) > 0 {
		expected := st.Revision
		changed, err := st.MergeNodeUnlock(persistNode, persistPatch, body.OverwriteManual)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if changed {
			if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
				writeErr(w, http.StatusConflict, err)
				return
			}
			for i := range results {
				if results[i]["node_id"] == persistNode && results[i]["ok"] == true {
					results[i]["persisted"] = true
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true,
		"count":   len(results),
		"results": results,
	})
}

func normalizeUnlockProbeIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("node_ids 不能为空")
	}
	if len(ids) > maxUnlockProbeIDs {
		return nil, fmt.Errorf("node_ids 最多 %d 个", maxUnlockProbeIDs)
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = trimID(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("node_ids 无效")
	}
	return out, nil
}
