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
	"github.com/Yang1999222/proxyctl/internal/store"
)

type chainView struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Hops            []store.RouteHop `json:"hops"`
	HopNodes        []store.Node     `json:"hop_nodes,omitempty"`
	LastResolvedIDs []string         `json:"last_resolved_ids,omitempty"`
	Active          bool             `json:"active"`
	RouteMatching   bool             `json:"route_matching"`
}

func redactChains(st store.Store) []chainView {
	out := make([]chainView, 0, len(st.Chains))
	for _, c := range st.Chains {
		v := chainView{
			ID:              c.ID,
			Name:            c.Name,
			Hops:            c.Hops,
			LastResolvedIDs: c.LastResolvedIDs,
			Active:          st.ActiveChainID == c.ID,
			RouteMatching:   st.RouteMatchesChain(c),
		}
		for _, h := range c.Hops {
			if n, ok := st.Find(h.NodeID); ok {
				v.HopNodes = append(v.HopNodes, store.RedactNode(n))
			}
		}
		out = append(out, v)
	}
	return out
}

func (s *Server) handleChainsList(w http.ResponseWriter, _ *http.Request) {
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
	writeJSON(w, http.StatusOK, map[string]any{
		"chains":          redactChains(st),
		"active_chain_id": st.ActiveChainID,
	})
}

func (s *Server) handleChainsUpsert(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string           `json:"name"`
		Hops    []store.RouteHop `json:"hops"`
		HopIDs  []string         `json:"hop_ids"`
		HopIDs2 []string         `json:"hopIds"` // tolerate camelCase clients
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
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
	expected := st.Revision
	var c store.NamedChain
	if len(body.Hops) > 0 {
		c, err = st.UpsertChainHops(body.Name, body.Hops)
	} else {
		hops := body.HopIDs
		if len(hops) == 0 {
			hops = body.HopIDs2
		}
		c, err = st.UpsertChain(body.Name, hops)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chain": c, "chains": redactChains(st)})
}

func (s *Server) handleChainDelete(w http.ResponseWriter, r *http.Request) {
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
	expected := st.Revision
	if err := st.DeleteChain(id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chains": redactChains(st)})
}

func (s *Server) handleChainActivate(w http.ResponseWriter, r *http.Request) {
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
	expected := st.Revision
	ch, ok := st.FindChain(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("命名链路不存在"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	delays := prepareChainActivation(ctx, st, ch, defaultRankConcurrency)
	c, err := st.ActivateChain(id, delays)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"chain":      c,
		"route_hops": st.RouteHops,
		"selected":   st.Selected,
		"active_chain_id": st.ActiveChainID,
	})
}

func (s *Server) handleChainDelay(w http.ResponseWriter, r *http.Request) {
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
	c, ok := st.FindChain(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("命名链路不存在"))
		return
	}
	if !st.RouteMatchesChain(c) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("当前 route 与该链路不一致，请先激活并 apply"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	out := map[string]any{
		"chain_id":   c.ID,
		"chain_name": c.Name,
		"hop_count":  len(c.Hops),
	}
	if !cst.ControllerAlive || len(st.RouteHops) == 0 {
		out["ok"] = false
		out["error"] = "核心未运行或尚无链路"
		writeJSON(w, http.StatusOK, out)
		return
	}
	res, err := core.API(ctx, ctrl, http.MethodGet, exitDelayPath(st), nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	defer res.Body.Close()
	delayBody, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	raw := strings.TrimSpace(string(delayBody))
	out["method"] = "mihomo"
	out["delay_status"] = res.StatusCode
	out["delay_body"] = raw
	if ms, ok := parseMihomoDelay(raw); ok {
		out["delay_ms"] = ms
	}
	out["ok"] = res.StatusCode >= 200 && res.StatusCode < 400
	writeJSON(w, http.StatusOK, out)
}