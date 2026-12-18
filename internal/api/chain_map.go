package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/core"
)

func (s *Server) handleChainMap(w http.ResponseWriter, r *http.Request) {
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
	hops, egress, err := compiler.ChainMap(st)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out := map[string]any{
		"hops":               hops,
		"egress_mihomo_name": egress,
		"hop_count":          len(hops),
		"active_chain_id":    st.ActiveChainID,
	}
	if st.ActiveChainID != "" {
		if c, ok := st.FindChain(st.ActiveChainID); ok {
			out["active_chain_name"] = c.Name
		}
	}
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	if cst.ControllerAlive && len(hops) > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if snap, err := core.FetchConnections(ctx, ctrl); err == nil {
			out["live_connections"] = len(snap.Connections)
			stats := map[string]int{}
			for _, c := range snap.Connections {
				stats[chainKey(c.Chains)]++
			}
			samples := []map[string]any{}
			seen := map[string]bool{}
			for _, c := range snap.Connections {
				key := chainKey(c.Chains)
				if seen[key] || len(samples) >= 8 {
					continue
				}
				seen[key] = true
				samples = append(samples, map[string]any{
					"chain":   c.Chains,
					"labeled": compiler.LabelMihomoChain(st, c.Chains),
					"count":   stats[key],
				})
			}
			out["connection_chain_stats"] = stats
			out["connection_chain_samples"] = samples
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func chainKey(chain []string) string {
	if len(chain) == 0 {
		return ""
	}
	out := chain[0]
	for _, p := range chain[1:] {
		out += " → " + p
	}
	return out
}