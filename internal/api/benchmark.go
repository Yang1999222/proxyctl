package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *Server) handleBenchmarkRelays(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Scope          string `json:"scope"`
		SourceID       string `json:"source_id"`
		ResidentialHop int    `json:"residential_hop"`
		MaxPerSource   int    `json:"max_per_source"`
		Limit          int    `json:"limit"`
		Concurrency    int    `json:"concurrency"`
		TopBandwidthN  int    `json:"top_bandwidth_n"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	}
	if body.Limit <= 0 {
		body.Limit = 30
	}
	if body.Limit > 100 {
		body.Limit = 100
	}
	if body.MaxPerSource <= 0 {
		body.MaxPerSource = 3
	}
	if body.Concurrency <= 0 {
		body.Concurrency = defaultRankConcurrency
	}
	topBandwidthN := body.TopBandwidthN
	if topBandwidthN < 0 {
		topBandwidthN = 0
	}
	if topBandwidthN > maxTopBandwidthN {
		topBandwidthN = maxTopBandwidthN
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
	if !advancedEnabled(e) {
		body.ResidentialHop = 0
	}

	sourceFilter := sourceFilterForBenchmark(strings.TrimSpace(body.Scope), body.SourceID)
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()

	start := time.Now()
	rank := nodesRankPayload(ctx, st, sourceFilter, body.Limit*2, body.Concurrency)
	rawRows, _ := rank["results"].([]rankRow)
	rows := filterRankRows(rawRows, body.Scope, body.MaxPerSource, body.Limit)

	resProbe := map[string]any(nil)
	resReachable := false
	if body.ResidentialHop >= 1 {
		resProbe = probeResidentialHop(ctx, st, body.ResidentialHop)
		if ok, _ := resProbe["ok"].(bool); ok {
			resReachable = true
		}
	}

	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		entry := map[string]any{
			"rank":            row.Rank,
			"node_id":         row.NodeID,
			"name":            row.Name,
			"source_id":       row.SourceID,
			"source_name":     row.SourceName,
			"direct_delay_ms": row.DelayMS,
			"direct_ok":       row.OK,
			"method":          row.Method,
			"res_ok":          row.OK && resReachable,
			"speed_mb_s":      nil,
		}
		if row.Error != "" {
			entry["error"] = row.Error
		}
		out = append(out, entry)
	}

	bandwidthTodo := true
	bandwidthNote := ""
	var bandwidthReloads int
	var bandwidthSampled int
	if topBandwidthN > 0 {
		requireRes := body.ResidentialHop >= 1
		topStats := sampleTopRelayBandwidth(ctx, e, &st, out, topBandwidthN, requireRes)
		bandwidthTodo = topStats.Todo
		bandwidthNote = topStats.Note
		bandwidthReloads = topStats.ReloadCount
		bandwidthSampled = topStats.Sampled
	} else {
		speed, sampled, note := sampleSelectedBandwidth(ctx, e, st)
		bandwidthTodo = !sampled
		bandwidthNote = note
		if sampled {
			applyBandwidthToRows(out, st.Selected, speed)
			bandwidthSampled = 1
		}
	}

	resp := map[string]any{
		"results":          out,
		"probed":           rank["probed"],
		"method":           rank["method"],
		"residential_hop":  body.ResidentialHop,
		"top_bandwidth_n":  topBandwidthN,
		"duration_ms":      time.Since(start).Milliseconds(),
		"bandwidth_todo":   bandwidthTodo,
		"bandwidth_note":   bandwidthNote,
		"bandwidth_sampled": bandwidthSampled,
	}
	if topBandwidthN > 0 {
		resp["bandwidth_reload_count"] = bandwidthReloads
	}
	if resProbe != nil {
		resp["residential"] = resProbe
	}
	writeJSON(w, http.StatusOK, resp)
}

func filterRankRows(rows []rankRow, scope string, maxPerSource, limit int) []rankRow {
	if scope != "per_source_3" && scope != "per_source" {
		if len(rows) > limit {
			return rows[:limit]
		}
		return rows
	}
	bySource := map[string][]rankRow{}
	for _, r := range rows {
		arr := bySource[r.SourceID]
		if len(arr) < maxPerSource {
			bySource[r.SourceID] = append(arr, r)
		}
	}
	var out []rankRow
	for _, arr := range bySource {
		out = append(out, arr...)
	}
	sortRankRows(out)
	for i := range out {
		out[i].Rank = i + 1
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}