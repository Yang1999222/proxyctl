package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	defaultDelayBatchConcurrency = 8
	maxDelayBatchConcurrency     = 32
	maxDelayBatchIDs             = 50
)

func (s *Server) handleNodesDelayBatch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NodeIDs     []string `json:"node_ids"`
		Concurrency int      `json:"concurrency"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效 JSON"))
		return
	}
	ids, err := normalizeDelayBatchIDs(body.NodeIDs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	concurrency := body.Concurrency
	if concurrency <= 0 {
		concurrency = defaultDelayBatchConcurrency
	}
	if concurrency > maxDelayBatchConcurrency {
		concurrency = maxDelayBatchConcurrency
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

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	results := make([]map[string]any, len(ids))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = e.delayForNode(ctx, st, id)
		}(i, id)
	}
	wg.Wait()

	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(results),
		"results": results,
	})
}

func normalizeDelayBatchIDs(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("node_ids 不能为空")
	}
	if len(ids) > maxDelayBatchIDs {
		return nil, fmt.Errorf("node_ids 最多 %d 个", maxDelayBatchIDs)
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

func trimID(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 {
		c := s[len(s)-1]
		if c == ' ' || c == '\t' {
			s = s[:len(s)-1]
			continue
		}
		break
	}
	return s
}