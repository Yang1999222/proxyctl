package api

import (
	"net/http"

	"github.com/Yang1999222/proxyctl/internal/tun"
)

func (s *Server) handleTunCapabilities(w http.ResponseWriter, _ *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !requireAdvanced(w, e, featureTun) {
		return
	}
	writeJSON(w, http.StatusOK, tun.Probe())
}
