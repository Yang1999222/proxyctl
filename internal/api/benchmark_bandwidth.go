package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func (s *Server) handleNodeBandwidth(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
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
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	out, status := sampleNodeBandwidth(ctx, e, st, id)
	if status == http.StatusNotFound || status == http.StatusBadRequest {
		writeErr(w, status, fmt.Errorf("%v", out["error"]))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// sampleNodeBandwidth measures one node through the local authenticated proxy.
// Temporary route changes stay in memory and are always restored; the persisted
// exit is never updated. Sampling never falls back to DIRECT.
func sampleNodeBandwidth(ctx context.Context, e env, st store.Store, id string) (map[string]any, int) {
	if _, ok := st.Find(id); !ok {
		if n, ok := st.FindByName(id); ok {
			id = n.ID
		}
	}
	n, ok := st.Find(id)
	if !ok {
		return map[string]any{"node_id": id, "ok": false, "error": "节点不存在"}, http.StatusNotFound
	}
	if reason := store.BlockedReason(n); reason != "" {
		return map[string]any{"node_id": id, "name": n.Name, "ok": false, "error": reason}, http.StatusBadRequest
	}

	out := map[string]any{
		"node_id":                   n.ID,
		"name":                      n.Name,
		"ok":                        false,
		"route_changed_temporarily": false,
		"route_restored":            true,
		"persisted_selected":        st.Selected,
		"persisted_route_hops":      append([]store.RouteHop(nil), st.RouteHops...),
	}

	benchmarkRouteMu.Lock()
	defer benchmarkRouteMu.Unlock()

	if !benchmarkCoreAlive(e) {
		out["error"] = "core_not_running"
		return out, http.StatusOK
	}
	proxy := st.ProxyURLH()
	if err := authenticatedLoopbackProxy(proxy); err != nil {
		out["error"] = err.Error()
		return out, http.StatusOK
	}

	orig := snapshotRoute(st)
	needRestore := false
	restore := func() error {
		if !needRestore {
			return nil
		}
		restoreRoute(&st, orig)
		if _, err := benchmarkApplyStore(e, st); err != nil {
			return err
		}
		needRestore = false
		return nil
	}
	defer func() {
		if err := restore(); err != nil {
			out["ok"] = false
			out["route_restored"] = false
			out["error"] = "restore_route_failed:" + err.Error()
		}
	}()

	if st.Selected != n.ID || len(st.RouteHops) == 0 {
		if err := st.SetRoute("", n.ID); err != nil {
			out["error"] = err.Error()
			return out, http.StatusOK
		}
		if _, err := benchmarkApplyStore(e, st); err != nil {
			out["error"] = "bandwidth_reload_failed:" + err.Error()
			needRestore = true
			return out, http.StatusOK
		}
		needRestore = true
		out["route_changed_temporarily"] = true
	}

	if err := ctx.Err(); err != nil {
		out["error"] = "bandwidth_cancelled"
		return out, http.StatusOK
	}

	subCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	speed, err := sampleViaAuthenticatedProxy(subCtx, proxy)
	if err != nil {
		if ctx.Err() != nil {
			out["error"] = "bandwidth_cancelled"
			return out, http.StatusOK
		}
		out["error"] = "bandwidth_sample_failed:" + err.Error()
		return out, http.StatusOK
	}
	out["ok"] = true
	out["speed_mb_s"] = round2(speed)
	return out, http.StatusOK
}
