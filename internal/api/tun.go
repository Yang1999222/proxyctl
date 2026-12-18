package api

import (
	"net/http"

	"github.com/Yang1999222/proxyctl/internal/tun"
)

func (s *Server) handleTunCapabilities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, tun.Probe())
}