package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// switchBenchmarkRelay sets relay node as transit; current selected node stays exit (Workbench 跳板).
func switchBenchmarkRelay(st *store.Store, relayID, sourceID string, residentialHop int) error {
	relayID = strings.TrimSpace(relayID)
	if relayID == "" {
		return errors.New("需要 node_id")
	}
	relay, srcID, ok := findNodeSource(*st, relayID)
	if !ok {
		return fmt.Errorf("节点不存在：%s", relayID)
	}
	relayID = relay.ID
	if want := strings.TrimSpace(sourceID); want != "" {
		src, _, found := st.FindSource(want)
		if !found {
			return fmt.Errorf("来源不存在：%s", want)
		}
		if src.ID != srcID {
			return fmt.Errorf("节点不属于来源 %s", want)
		}
	}
	exitID := strings.TrimSpace(st.Selected)
	if exitID == "" {
		return errors.New("请先选择出口（POST /api/select），再设跳板")
	}
	if relayID == exitID {
		return errors.New("跳板不能与当前出口相同")
	}
	if err := st.SetRoute(relayID, exitID); err != nil {
		return err
	}
	if residentialHop >= 1 && residentialHop <= store.ResidentialSlotCount {
		res := st.Residential
		if len(res.Slots) == 0 {
			res = store.DefaultResidentialSlots()
		}
		res.ActiveSlot = residentialHop
		if err := store.NormalizeResidential(&res); err != nil {
			return err
		}
		st.Residential = res
	}
	return nil
}

func findNodeSource(st store.Store, idOrName string) (store.Node, string, bool) {
	if n, ok := st.Find(idOrName); ok {
		for _, src := range st.Sources {
			for _, node := range src.Nodes {
				if node.ID == n.ID {
					return n, src.ID, true
				}
			}
		}
		return n, "", true
	}
	if n, ok := st.FindByName(idOrName); ok {
		for _, src := range st.Sources {
			for _, node := range src.Nodes {
				if node.ID == n.ID {
					return n, src.ID, true
				}
			}
		}
		return n, "", true
	}
	return store.Node{}, "", false
}

func (s *Server) handleBenchmarkSwitchRelay(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NodeID         string `json:"node_id"`
		SourceID       string `json:"source_id"`
		ResidentialHop int    `json:"residential_hop"`
		Apply          bool   `json:"apply"`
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
	if !advancedEnabled(e) {
		body.ResidentialHop = 0
	}
	expected := st.Revision
	if err := switchBenchmarkRelay(&st, body.NodeID, body.SourceID, body.ResidentialHop); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	reloaded := false
	if body.Apply {
		reloaded, err = e.applyStoreConfig(st)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := st.Save(e.storePath, e.lockPath, st.Revision); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"selected":        st.Selected,
		"route_hops":      st.RouteHops,
		"active_chain_id": st.ActiveChainID,
		"residential":     store.PublicResidential(st.Residential),
		"reloaded":        reloaded,
	})
}