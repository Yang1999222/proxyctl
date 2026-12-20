package api

import (
	"net/http"
	"sort"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

type aiWorkbenchFrequentAccount struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Platform   string `json:"platform,omitempty"`
	EventCount int    `json:"event_count"`
}

func (s *Server) noteAIRun(e env, st store.Store, a store.AIAccount, p store.BrowserProfile, kind, status, title, reason string) {
	rec := store.AIRunRecord{
		Kind:        kind,
		Status:      status,
		Title:       title,
		Reason:      reason,
		AccountID:   a.ID,
		AccountName: a.Name,
		ProfileName: p.Name,
	}
	if strings.TrimSpace(p.ChainID) != "" {
		if _, ch, err := st.ResolveProfileChainHops(p.ChainID); err == nil {
			rec.ChainName = ch.Name
		}
	}
	if err := store.AppendAIRunRecord(e.stateRoot, rec); err != nil {
		warnStderr("ai run record: %v", err)
	}
}

func (s *Server) handleAIAccountWorkbench(w http.ResponseWriter, _ *http.Request) {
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
	records, err := store.LoadAIRunRecords(e.stateRoot)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	statuses := s.profiles.mgr.Statuses()
	accountCount := len(st.AIAccounts)
	runningCount := 0
	attentionCount := 0
	boundCount := 0
	for _, a := range st.AIAccounts {
		view := s.accountViewOf(a, st, statuses)
		if view.ProfileBound {
			boundCount++
		}
		if view.Status == "running" {
			runningCount++
		}
		if view.Status == "blocked" || view.Status == "unbound" || view.Status == "pending_client" {
			attentionCount++
		}
	}

	newest := make([]store.AIRunRecord, len(records))
	copy(newest, records)
	sort.SliceStable(newest, func(i, j int) bool {
		return newest[i].CreatedAt.After(newest[j].CreatedAt)
	})

	counts := map[string]int{}
	for _, rec := range records {
		if rec.AccountID == "" {
			continue
		}
		counts[rec.AccountID]++
	}
	type counted struct {
		id    string
		count int
	}
	ranked := make([]counted, 0, len(counts))
	for id, n := range counts {
		ranked = append(ranked, counted{id: id, count: n})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].count == ranked[j].count {
			return ranked[i].id < ranked[j].id
		}
		return ranked[i].count > ranked[j].count
	})
	frequent := make([]aiWorkbenchFrequentAccount, 0, 5)
	for _, item := range ranked {
		if len(frequent) >= 5 {
			break
		}
		a, _, ok := st.FindAIAccount(item.id)
		if !ok {
			continue
		}
		frequent = append(frequent, aiWorkbenchFrequentAccount{
			ID:         a.ID,
			Name:       store.SanitizeAIRunText(a.Name),
			Platform:   a.Platform,
			EventCount: item.count,
		})
	}

	recent := newest
	if len(recent) > 8 {
		recent = recent[:8]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account_count":     accountCount,
		"running_count":     runningCount,
		"attention_count":   attentionCount,
		"bound_count":       boundCount,
		"profile_count":     len(st.Profiles),
		"core_alive":        s.profiles.isCoreAlive(e),
		"frequent_accounts": frequent,
		"recent_records":    recent,
		"records":           newest,
	})
}

func aiPreflightTitle(allowed bool) (status, title string) {
	if allowed {
		return store.AIRunStatusOK, "完成网络预检"
	}
	return store.AIRunStatusBlocked, "网络预检未通过"
}
