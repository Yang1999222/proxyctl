package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Yang1999222/proxyctl/internal/pipeline"
	"github.com/Yang1999222/proxyctl/internal/store"
)

type rulesApplyBody struct {
	DNSPolicy                   string             `json:"dns_policy,omitempty"`
	FlushConnectionsAfterReload *bool              `json:"flush_connections_after_reload,omitempty"`
	DirectDomains               []string           `json:"direct_domains,omitempty"`
	RouteDomains                []string           `json:"route_domains,omitempty"`
	RulePresets                 *store.RulePresets `json:"rule_presets,omitempty"`
	RuleMode                    string             `json:"rule_mode,omitempty"`
	Apply                       *bool              `json:"apply,omitempty"`
}

func (s *Server) handleDiagnosticsRulesApply(w http.ResponseWriter, r *http.Request) {
	var body rulesApplyBody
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
	cur := st.Diagnostics
	if err := cur.NormalizeDiagnostics(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.DNSPolicy != "" {
		st.Diagnostics.DNSPolicy = body.DNSPolicy
	}
	if body.FlushConnectionsAfterReload != nil {
		st.Diagnostics.FlushConnectionsAfterReload = *body.FlushConnectionsAfterReload
	}
	if body.DirectDomains != nil {
		st.Diagnostics.DirectDomains = body.DirectDomains
	}
	if body.RouteDomains != nil {
		st.Diagnostics.RouteDomains = body.RouteDomains
	}
	if body.RulePresets != nil {
		st.Diagnostics.RulePresets = *body.RulePresets
	}
	if body.RuleMode != "" {
		st.Diagnostics.RuleMode = body.RuleMode
	}
	if err := st.Diagnostics.NormalizeDiagnostics(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if feature := gatedDiagnosticsChange(cur, st.Diagnostics); feature != "" && !requireAdvanced(w, e, feature) {
		return
	}
	expected := st.Revision
	doApply := body.Apply == nil || *body.Apply

	t0 := time.Now()
	reloaded := false
	connectionsClosed := 0
	reloadMS := int64(0)

	if doApply {
		res, err := pipeline.Apply(r.Context(), pipeline.ApplyRequest{
			Paths:            e.pipelinePaths(),
			Store:            st,
			SaveStore:        true,
			ExpectedRevision: expected,
		})
		if err != nil {
			writeApplyErr(w, err)
			return
		}
		reloaded = res.Reloaded
		connectionsClosed = res.ConnectionsClosed
		reloadMS = time.Since(t0).Milliseconds()
	} else if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"diagnostics":            st.Diagnostics,
		"revision":               st.Revision,
		"reloaded":               reloaded,
		"reload_ms":              reloadMS,
		"connections_closed":     connectionsClosed,
		"route_domains_expanded": mustExpandRouteDomains(st.Diagnostics),
	})
}

func mustExpandRouteDomains(d store.Diagnostics) []string {
	out, err := store.ExpandRuleRouteDomains(d)
	if err != nil {
		return nil
	}
	return out
}
