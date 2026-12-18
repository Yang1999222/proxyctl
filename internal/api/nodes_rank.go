package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const (
	defaultRankLimit       = 50
	maxRankLimit           = 200
	maxRankProbeNodes      = 800
	defaultRankConcurrency = 8
)

type rankCandidate struct {
	sourceID   string
	sourceName string
	node       store.Node
}

type rankRow struct {
	Rank       int    `json:"rank"`
	NodeID     string `json:"node_id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	DelayMS    int    `json:"delay_ms,omitempty"`
	OK         bool   `json:"ok"`
	Method     string `json:"method"`
	Error      string `json:"error,omitempty"`
}

func (s *Server) handleNodesRank(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SourceID    string `json:"source_id"`
		Limit       int    `json:"limit"`
		Concurrency int    `json:"concurrency"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	if body.Limit <= 0 {
		body.Limit = defaultRankLimit
	}
	if body.Limit > maxRankLimit {
		body.Limit = maxRankLimit
	}
	if body.Concurrency <= 0 {
		body.Concurrency = defaultRankConcurrency
	}
	if body.Concurrency > 32 {
		body.Concurrency = 32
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

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	writeJSON(w, http.StatusOK, nodesRankPayload(ctx, st, body.SourceID, body.Limit, body.Concurrency))
}

func (s *Server) handleNodesRankGET(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("source")
	limit := defaultRankLimit
	if q := r.URL.Query().Get("limit"); q != "" {
		var n int
		if _, err := fmt.Sscanf(q, "%d", &n); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > maxRankLimit {
		limit = maxRankLimit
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
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	writeJSON(w, http.StatusOK, nodesRankPayload(ctx, st, filter, limit, defaultRankConcurrency))
}

func nodesRankPayload(ctx context.Context, st store.Store, sourceID string, limit, concurrency int) map[string]any {
	var cands []rankCandidate
	for _, src := range st.Sources {
		if sourceID != "" && src.ID != sourceID && src.Name != sourceID {
			continue
		}
		for _, n := range src.Nodes {
			if reason := store.BlockedReason(n); reason != "" {
				continue
			}
			cands = append(cands, rankCandidate{src.ID, src.Name, n})
			if len(cands) >= maxRankProbeNodes {
				break
			}
		}
	}
	if len(cands) == 0 {
		return map[string]any{"results": []rankRow{}, "probed": 0, "method": "tcp"}
	}
	rows := probeRankTCP(ctx, cands, concurrency)
	sortRankRows(rows)
	rank := 0
	for i := range rows {
		if rows[i].OK {
			rank++
			rows[i].Rank = rank
		}
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return map[string]any{"results": rows, "probed": len(cands), "method": "tcp"}
}

func probeRankTCP(ctx context.Context, cands []rankCandidate, concurrency int) []rankRow {
	out := make([]rankRow, len(cands))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, c := range cands {
		wg.Add(1)
		go func(i int, c rankCandidate) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			row := rankRow{
				NodeID: c.node.ID, Name: c.node.Name, Type: c.node.Type,
				SourceID: c.sourceID, SourceName: c.sourceName, Method: "tcp",
			}
			host, port, err := store.EndpointHostPort(c.node)
			if err != nil {
				row.Error = err.Error()
				out[i] = row
				return
			}
			d, err := probe.TCP(ctx, host, port)
			if err != nil {
				row.Error = err.Error()
				out[i] = row
				return
			}
			ms := int(d / time.Millisecond)
			if ms < 1 {
				ms = 1
			}
			row.DelayMS = ms
			row.OK = true
			out[i] = row
		}(i, c)
	}
	wg.Wait()
	return out
}

func sortRankRows(rows []rankRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].OK != rows[j].OK {
			return rows[i].OK && !rows[j].OK
		}
		if !rows[i].OK {
			return false
		}
		if rows[i].DelayMS != rows[j].DelayMS {
			return rows[i].DelayMS < rows[j].DelayMS
		}
		return rows[i].NodeID < rows[j].NodeID
	})
}
