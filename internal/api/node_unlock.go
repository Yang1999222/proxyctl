package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func (s *Server) handleNodeUnlockGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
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
	n, ok := st.Find(id)
	if !ok {
		n, ok = st.FindByName(id)
	}
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("节点不存在"))
		return
	}
	var unlock map[string]store.UnlockEntry
	if n.Meta != nil {
		unlock = n.Meta.Unlock
	}
	writeJSON(w, http.StatusOK, map[string]any{"node_id": n.ID, "unlock": unlock})
}

func (s *Server) handleNodeUnlockPut(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Unlock map[string]store.UnlockEntry `json:"unlock"`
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
	n, ok := st.Find(id)
	if !ok {
		n, ok = st.FindByName(id)
	}
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("节点不存在"))
		return
	}
	expected := st.Revision
	if err := st.SetNodeUnlock(n.ID, body.Unlock); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	n, _ = st.Find(n.ID)
	var unlock map[string]store.UnlockEntry
	if n.Meta != nil {
		unlock = n.Meta.Unlock
	}
	writeJSON(w, http.StatusOK, map[string]any{"node_id": n.ID, "revision": st.Revision, "unlock": unlock})
}