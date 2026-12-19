package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/store"
)

const refreshTick = time.Minute

func (s *Server) StartSubscriptionRefresh(ctx context.Context) {
	go func() {
		t := time.NewTicker(refreshTick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.runDueSubscriptionRefresh()
			}
		}
	}()
}

func (s *Server) runDueSubscriptionRefresh() {
	now := time.Now().UTC()
	e, err := openEnv()
	if err != nil {
		return
	}
	st, err := e.loadStore()
	if err != nil {
		return
	}
	due := st.DueSubscriptionSources(now)
	for _, src := range due {
		_ = s.refreshSubscription(src, false)
	}
}

func (s *Server) refreshSubscription(src store.Source, manual bool) error {
	useDirect := src.FetchVia == store.FetchViaDirect
	_, err := s.fetchAndUpsert(src.Name, src.ID, src.URL, useDirect, false)
	if err == nil {
		return nil
	}
	e, e2 := openEnv()
	if e2 != nil {
		return err
	}
	st, e2 := e.loadStore()
	if e2 != nil {
		return err
	}
	expected := st.Revision
	if s2, i, ok := st.FindSource(src.ID); ok {
		s2.Attempted = time.Now().UTC()
		s2.Error = store.RedactSecretURLs(err.Error())
		st.Sources[i] = s2
		_ = st.Save(e.storePath, e.lockPath, expected)
	}
	_ = manual
	return err
}

var refreshManualMu sync.Mutex

func (s *Server) applySourceInterval(id string, interval int) error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	st, err := e.loadStore()
	if err != nil {
		return err
	}
	expected := st.Revision
	if err := st.SetSourceInterval(id, interval); err != nil {
		return err
	}
	return st.Save(e.storePath, e.lockPath, expected)
}

func (s *Server) handleSourceInterval(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Interval int `json:"interval"`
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
	expected := st.Revision
	if err := st.SetSourceInterval(id, body.Interval); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	src, _, _ := st.FindSource(id)
	writeJSON(w, http.StatusOK, map[string]any{"source": redactSource(src)})
}

func (s *Server) handleSourcesRefreshDue(w http.ResponseWriter, _ *http.Request) {
	refreshManualMu.Lock()
	defer refreshManualMu.Unlock()
	now := time.Now().UTC()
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
	type item struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		OK      bool   `json:"ok"`
		Error   string `json:"error,omitempty"`
		Skipped bool   `json:"skipped,omitempty"`
	}
	var out []item
	for _, src := range st.DueSubscriptionSources(now) {
		it := item{ID: src.ID, Name: src.Name}
		if err := s.refreshSubscription(src, true); err != nil {
			it.Error = store.RedactSecretURLs(err.Error())
		} else {
			it.OK = true
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"refreshed": out, "due_count": len(out)})
}