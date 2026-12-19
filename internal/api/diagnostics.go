package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func (s *Server) handleDiagnosticsGet(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, st.Diagnostics)
}

func (s *Server) handleDiagnosticsPost(w http.ResponseWriter, r *http.Request) {
	var body store.Diagnostics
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
	if body.RuleMode == "" {
		body.RuleMode = st.Diagnostics.RuleMode
	}
	if err := body.NormalizeDiagnostics(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cur := st.Diagnostics
	if err := cur.NormalizeDiagnostics(); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if feature := gatedDiagnosticsChange(cur, body); feature != "" && !requireAdvanced(w, e, feature) {
		return
	}
	expected := st.Revision
	st.Diagnostics = body
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, st.Diagnostics)
}
