package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/diag"
	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// loadProfileForAudit resolves a profile by path id, writing 400/404/500 on failure.
func loadProfileForAudit(w http.ResponseWriter, r *http.Request) (store.BrowserProfile, store.Store, bool) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeJSONNoStore(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("无效的环境 ID：%q", id)})
		return store.BrowserProfile{}, store.Store{}, false
	}
	e, err := openEnv()
	if err != nil {
		writeJSONNoStore(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return store.BrowserProfile{}, store.Store{}, false
	}
	st, err := e.loadStore()
	if err != nil {
		writeJSONNoStore(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return store.BrowserProfile{}, store.Store{}, false
	}
	p, _, ok := st.FindProfile(id)
	if !ok {
		writeJSONNoStore(w, http.StatusNotFound, map[string]string{"error": fmt.Sprintf("隔离环境不存在：%s", id)})
		return store.BrowserProfile{}, store.Store{}, false
	}
	return p, st, true
}

func (s *Server) handleProfileAuditMethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	writeMethodNotAllowed(w)
}

// handleProfileNegativeProbes runs the five P8.3a fail-closed probes on explicit user request.
func (s *Server) handleProfileNegativeProbes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	p, _, ok := loadProfileForAudit(w, r)
	if !ok {
		return
	}
	opts := s.profiles.negativeOpts
	opts.ProfilePort = p.Port
	if g := s.profiles.getLastGate(p.ID); g != nil && g.Probe.OK {
		opts.ExpectedExitIP = strings.TrimSpace(g.Probe.EgressIP)
	}
	results := diag.RedactNegative(probe.RunNegativeProbes(r.Context(), opts))
	s.profiles.setLastNegative(p.ID, results)
	writeJSONNoStore(w, http.StatusOK, map[string]any{
		"profile_id": p.ID,
		"results":    results,
	})
}

// handleProfileAuditReport renders the redacted P8.3c Markdown report. It never runs probes;
// it only includes results from the last explicit negative-probe run.
func (s *Server) handleProfileAuditReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	p, st, ok := loadProfileForAudit(w, r)
	if !ok {
		return
	}
	in := diag.AuditInput{
		Profile:          p,
		Store:            st,
		Negative:         s.profiles.getLastNegative(p.ID),
		ExpectedTimezone: p.Fingerprint.Timezone,
		ExpectedLanguage: p.Fingerprint.Lang,
		GeneratedAt:      time.Now().UTC(),
	}
	if rep := s.profiles.lastSelfCheck(p.ID); rep != nil {
		in.SelfCheck = &diag.SelfCheckSnapshot{
			Timezone:   rep.Timezone,
			Language:   rep.Language,
			ReceivedAt: rep.ReceivedAt,
		}
	}
	view := diag.BuildAuditView(in)
	writeJSONNoStore(w, http.StatusOK, map[string]any{
		"profile_id":   p.ID,
		"generated_at": view.GeneratedAt,
		"score":        view.Score,
		"filename":     fmt.Sprintf("proxyctl-audit-%s-%s.md", p.ID, view.GeneratedAt.Format("20060102-150405")),
		"markdown":     diag.RenderAuditMarkdown(in),
	})
}
