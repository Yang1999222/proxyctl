package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

func parseMihomoDelay(body string) (int, bool) {
	body = strings.TrimSpace(body)
	if body == "" {
		return 0, false
	}
	var m struct {
		Delay int `json:"delay"`
	}
	if err := json.Unmarshal([]byte(body), &m); err == nil && m.Delay > 0 {
		return m.Delay, true
	}
	return 0, false
}

func (s *Server) handleNodeDelay(w http.ResponseWriter, r *http.Request) {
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
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	out := e.delayForNode(ctx, st, id)
	if notFound, ok := out["_http_status"].(int); ok && notFound == http.StatusNotFound {
		writeErr(w, http.StatusNotFound, fmt.Errorf("%v", out["error"]))
		return
	}
	if bad, ok := out["_http_status"].(int); ok && bad == http.StatusBadRequest {
		delete(out, "_http_status")
		writeErr(w, http.StatusBadRequest, fmt.Errorf("%v", out["error"]))
		return
	}
	delete(out, "_http_status")
	writeJSON(w, http.StatusOK, out)
}

// delayForNode mirrors POST /api/nodes/{id}/delay (tcp, or mihomo when node is current exit).
func (e env) delayForNode(ctx context.Context, st store.Store, id string) map[string]any {
	if _, ok := st.Find(id); !ok {
		if n, ok := st.FindByName(id); ok {
			id = n.ID
		}
	}
	n, ok := st.Find(id)
	if !ok {
		return map[string]any{"node_id": id, "ok": false, "error": "节点不存在", "_http_status": http.StatusNotFound}
	}
	if reason := store.BlockedReason(n); reason != "" {
		return map[string]any{"node_id": id, "name": n.Name, "ok": false, "error": reason, "_http_status": http.StatusBadRequest}
	}

	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	useMihomo := cst.ControllerAlive && st.Selected == id && len(st.RouteHops) > 0

	out := map[string]any{"node_id": id, "name": n.Name}
	if useMihomo {
		res, err := core.API(ctx, ctrl, http.MethodGet, exitDelayPath(st), nil)
		if err != nil {
			out["method"] = "mihomo"
			out["ok"] = false
			out["error"] = err.Error()
			return out
		}
		defer res.Body.Close()
		delayBody, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		raw := strings.TrimSpace(string(delayBody))
		out["method"] = "mihomo"
		out["delay_status"] = res.StatusCode
		out["delay_body"] = raw
		if ms, ok := parseMihomoDelay(raw); ok {
			out["delay_ms"] = ms
		}
		out["ok"] = res.StatusCode >= 200 && res.StatusCode < 400
		return out
	}

	host, port, err := store.EndpointHostPort(n)
	if err != nil {
		out["ok"] = false
		out["error"] = err.Error()
		return out
	}
	d, err := probe.TCP(ctx, host, port)
	if err != nil {
		out["method"] = "tcp"
		out["ok"] = false
		out["error"] = err.Error()
		return out
	}
	ms := int(d / time.Millisecond)
	if ms < 1 {
		ms = 1
	}
	out["method"] = "tcp"
	out["delay_ms"] = ms
	out["ok"] = true
	out["endpoint"] = fmt.Sprintf("%s:%d", host, port)
	return out
}