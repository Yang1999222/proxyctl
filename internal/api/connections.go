package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
)

func (s *Server) handleConnectionsList(w http.ResponseWriter, r *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	if !cst.ControllerAlive {
		writeErr(w, http.StatusBadRequest, errCoreNotRunning)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	snap, err := core.FetchConnections(ctx, ctrl)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleConnectionClose(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	if !cst.ControllerAlive {
		writeErr(w, http.StatusBadRequest, errCoreNotRunning)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := core.CloseConnection(ctx, ctrl, id); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleConnectionsCloseAll(w http.ResponseWriter, r *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	if !cst.ControllerAlive {
		writeErr(w, http.StatusBadRequest, errCoreNotRunning)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	closed, err := core.CloseAllConnections(ctx, ctrl)
	if err != nil && closed == 0 {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections_closed": closed})
}