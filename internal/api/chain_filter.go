package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func chainNeedsDelayProbe(hops []store.RouteHop) bool {
	for _, h := range hops {
		if h.Filter != nil && h.Filter.MaxDelayMS > 0 {
			return true
		}
	}
	return false
}

func chainFilterCandidates(st store.Store, hops []store.RouteHop) []rankCandidate {
	seen := map[string]bool{}
	var out []rankCandidate
	for _, h := range hops {
		if store.HopFilterEmpty(h.Filter) {
			continue
		}
		for _, src := range st.Sources {
			for _, n := range src.Nodes {
				if seen[n.ID] {
					continue
				}
				if store.NodeMatchesFilter(n, src, *h.Filter) {
					seen[n.ID] = true
					out = append(out, rankCandidate{src.ID, src.Name, n})
				}
			}
		}
	}
	return out
}

func tcpDelaysForNodes(ctx context.Context, cands []rankCandidate, concurrency int) map[string]int {
	if concurrency <= 0 {
		concurrency = defaultRankConcurrency
	}
	rows := probeRankTCP(ctx, cands, concurrency)
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		if r.OK {
			out[r.NodeID] = r.DelayMS
		}
	}
	return out
}

func (s *Server) handleChainsResolve(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hops        []store.RouteHop `json:"hops"`
		Concurrency int              `json:"concurrency"`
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
	norm, err := st.NormalizeChainHops(body.Hops)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	delays := map[string]int{}
	if chainNeedsDelayProbe(norm) || chainHasSelectableFilter(norm) {
		cands := chainFilterCandidates(st, norm)
		delays = tcpDelaysForNodes(ctx, cands, body.Concurrency)
	}
	resolved, err := st.ResolveHops(norm, delays)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"resolved_hops": resolved,
		"resolved_ids":  hopIDsFromRoute(resolved),
		"delays":        delays,
	})
}

func chainHasSelectableFilter(hops []store.RouteHop) bool {
	for _, h := range hops {
		if !store.HopFilterEmpty(h.Filter) {
			return true
		}
	}
	return false
}

func hopIDsFromRoute(hops []store.RouteHop) []string {
	out := make([]string, 0, len(hops))
	for _, h := range hops {
		if h.NodeID != "" {
			out = append(out, h.NodeID)
		}
	}
	return out
}

func prepareChainActivation(ctx context.Context, st store.Store, chain store.NamedChain, concurrency int) map[string]int {
	if !chainNeedsDelayProbe(chain.Hops) && !chainHasSelectableFilter(chain.Hops) {
		return nil
	}
	cands := chainFilterCandidates(st, chain.Hops)
	if len(cands) == 0 {
		return map[string]int{}
	}
	return tcpDelaysForNodes(ctx, cands, concurrency)
}