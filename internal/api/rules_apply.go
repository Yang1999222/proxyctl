package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/paths"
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
		if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		yamlBytes, err := e.compile(st)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ctrl := core.NewController(e.sock)
		cst := core.Inspect(e.pid, ctrl)
		if cst.ControllerAlive {
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			defer cancel()
			if err := core.PersistAndReload(ctx, ctrl, e.configYAML, paths.ConfigBackup(e.stateRoot), yamlBytes); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			reloaded = true
			connectionsClosed, _ = core.FlushConnectionsAfterReload(ctx, ctrl, st.Diagnostics.FlushConnectionsAfterReload)
		} else if err := store.WriteBytes(e.configYAML, yamlBytes); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		e.recordApplied(st)
		reloadMS = time.Since(t0).Milliseconds()
	}

	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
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
