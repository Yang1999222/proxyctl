package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/Yang1999222/proxyctl/internal/store"
)

func (s *Server) handleResidentialSlotsGet(w http.ResponseWriter, r *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !requireAdvanced(w, e, featureResidential) {
		return
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res := st.Residential
	if len(res.Slots) == 0 {
		res = store.DefaultResidentialSlots()
		_ = res // defaults only in response until first PUT
	}
	if err := store.NormalizeResidential(&res); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := store.PublicResidential(res)
	out["revision"] = st.Revision
	writeJSON(w, http.StatusOK, out)
}

type residentialPutBody struct {
	ActiveSlot int                  `json:"active_slot"`
	Slots      []store.ResidentialSlot `json:"slots"`
}

func (s *Server) handleResidentialSlotsPut(w http.ResponseWriter, r *http.Request) {
	var body residentialPutBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !requireAdvanced(w, e, featureResidential) {
		return
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	expected := st.Revision
	prev := st.Residential
	if len(prev.Slots) == 0 {
		prev = store.DefaultResidentialSlots()
	}
	next := store.ResidentialSlots{ActiveSlot: body.ActiveSlot, Slots: body.Slots}
	store.MergeResidentialURIs(&next, prev)
	if err := store.NormalizeResidential(&next); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st.Residential = next
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	out := store.PublicResidential(st.Residential)
	out["revision"] = st.Revision
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleResidentialSlotRotate(w http.ResponseWriter, r *http.Request) {
	idxStr := r.PathValue("n")
	n, err := strconv.Atoi(idxStr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !requireAdvanced(w, e, featureResidential) {
		return
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	expected := st.Revision
	res := st.Residential
	if len(res.Slots) == 0 {
		res = store.DefaultResidentialSlots()
	}
	if err := store.NormalizeResidential(&res); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := res.RotateResidentialSession(n); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	st.Residential = res
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	out := store.PublicResidential(st.Residential)
	out["revision"] = st.Revision
	writeJSON(w, http.StatusOK, out)
}