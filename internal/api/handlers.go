package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/importx"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

const maxBody = 12 << 20

type Server struct {
	addr      string
	mux       *http.ServeMux
	serveAuth *ServeAuth
	profiles  *profileService
}

func warnStderr(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...)
}

// VerifyAndMigrateStartup tightens and verifies credential-bearing directories and files
// under ConfigRoot and StateRoot, failing closed on any credential ACL or reparse-point error.
func VerifyAndMigrateStartup() error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	return paths.MigrateAndVerifyStartup(e.configRoot, e.stateRoot, warnStderr)
}

func NewServer(addr string) *Server {
	s := &Server{addr: addr, mux: http.NewServeMux(), profiles: newProfileService()}
	s.routes()
	registerDesktopServer(s)
	return s
}

func (s *Server) Handler() http.Handler {
	h := http.Handler(s.mux)
	if s.serveAuth != nil {
		h = s.serveAuth.Wrap(h)
	}
	return wrapAPIRedact(h)
}

func (s *Server) EnableServeAuth(token string) {
	s.serveAuth = NewServeAuth(token, s.addr)
}

// Shutdown stops the exit Supervisor (bounded wait), then all managed isolated browser
// profiles and their local auth bridges. Safe to call on a nil receiver or multiple times.
func (s *Server) Shutdown() {
	if s == nil {
		return
	}
	clearDesktopServer(s)
	if s.profiles == nil {
		return
	}
	s.profiles.stopSupervisor()
	s.profiles.stopAll()
}

func (s *Server) ListenAndServe() error {
	if err := VerifyAndMigrateStartup(); err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              s.addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		s.Shutdown()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	if s.serveAuth != nil {
		s.serveAuth.applyBoundListener(ln)
	}
	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/desktop/setup", s.handleDesktopSetup)
	s.mux.HandleFunc("GET /api/desktop/shortcut", s.handleDesktopShortcutGet)
	s.mux.HandleFunc("POST /api/desktop/shortcut", s.handleDesktopShortcutPost)
	s.mux.HandleFunc("DELETE /api/desktop/shortcut", s.handleDesktopShortcutDelete)
	s.mux.HandleFunc("GET /api/platform", s.handlePlatform)
	s.mux.HandleFunc("POST /api/init", s.handleInit)
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/sources", s.handleSources)
	s.mux.HandleFunc("DELETE /api/sources/{id}", s.handleSourceDelete)
	s.mux.HandleFunc("POST /api/sources", s.handleSourceAdd)
	s.mux.HandleFunc("POST /api/sources/{id}/update", s.handleSourceUpdate)
	s.mux.HandleFunc("PUT /api/sources/{id}", s.handleSourceEdit)
	s.mux.HandleFunc("POST /api/sources/{id}/interval", s.handleSourceInterval)
	s.mux.HandleFunc("POST /api/sources/refresh-due", s.handleSourcesRefreshDue)
	s.mux.HandleFunc("POST /api/sources/refresh-all", s.handleSourcesRefreshAll)
	s.mux.HandleFunc("GET /api/nodes", s.handleNodes)
	s.mux.HandleFunc("POST /api/select", s.handleSelect)
	s.mux.HandleFunc("POST /api/route", s.handleRoute)
	s.mux.HandleFunc("GET /api/chains", s.handleChainsList)
	s.mux.HandleFunc("POST /api/chains", s.handleChainsUpsert)
	s.mux.HandleFunc("POST /api/chains/resolve", s.handleChainsResolve)
	s.mux.HandleFunc("DELETE /api/chains/{id}", s.handleChainDelete)
	s.mux.HandleFunc("POST /api/chains/{id}/activate", s.handleChainActivate)
	s.mux.HandleFunc("POST /api/chains/{id}/delay", s.handleChainDelay)
	s.mux.HandleFunc("GET /api/import/candidates", s.handleImportCandidates)
	s.mux.HandleFunc("POST /api/import/local", s.handleImportLocal)
	s.mux.HandleFunc("POST /api/import/yaml", s.handleImportYAML)
	s.mux.HandleFunc("POST /api/import/uri", s.handleImportURI)
	s.mux.HandleFunc("POST /api/apply", s.handleApply)
	s.mux.HandleFunc("POST /api/start", s.handleStart)
	s.mux.HandleFunc("POST /api/stop", s.handleStop)
	s.mux.HandleFunc("GET /api/desktop/session", s.handleDesktopSessionGet)
	s.mux.HandleFunc("PATCH /api/desktop/session", s.handleDesktopSessionPatch)
	s.mux.HandleFunc("GET /api/desktop/app", s.handleDesktopAppGet)
	s.mux.HandleFunc("POST /api/desktop/update-check", s.handleDesktopUpdateCheck)
	s.mux.HandleFunc("POST /api/proxy-url", s.handleProxyURL)
	s.mux.HandleFunc("GET /api/proxy-url", s.handleProxyURLMethodNotAllowed)
	s.mux.HandleFunc("POST /api/check", s.handleCheck)
	s.mux.HandleFunc("POST /api/nodes/{id}/delay", s.handleNodeDelay)
	s.mux.HandleFunc("POST /api/nodes/{id}/bandwidth", s.handleNodeBandwidth)
	s.mux.HandleFunc("GET /api/nodes/{id}/unlock", s.handleNodeUnlockGet)
	s.mux.HandleFunc("PUT /api/nodes/{id}/unlock", s.handleNodeUnlockPut)
	s.mux.HandleFunc("POST /api/nodes/delay-batch", s.handleNodesDelayBatch)
	s.mux.HandleFunc("POST /api/nodes/unlock-probe", s.handleNodesUnlockProbe)
	s.mux.HandleFunc("GET /api/nodes/rank", s.handleNodesRankGET)
	s.mux.HandleFunc("POST /api/nodes/rank", s.handleNodesRank)
	s.mux.HandleFunc("GET /api/tun/capabilities", s.handleTunCapabilities)
	s.mux.HandleFunc("GET /api/diagnostics", s.handleDiagnosticsGet)
	s.mux.HandleFunc("POST /api/diagnostics", s.handleDiagnosticsPost)
	s.mux.HandleFunc("GET /api/diagnostics/presets", s.handleDiagnosticsPresetsList)
	s.mux.HandleFunc("POST /api/diagnostics/presets/{id}/run", s.handleDiagnosticsPresetRun)
	s.mux.HandleFunc("GET /api/residential/slots", s.handleResidentialSlotsGet)
	s.mux.HandleFunc("PUT /api/residential/slots", s.handleResidentialSlotsPut)
	s.mux.HandleFunc("POST /api/residential/slots/{n}/rotate", s.handleResidentialSlotRotate)
	s.mux.HandleFunc("POST /api/benchmark/relays", s.handleBenchmarkRelays)
	s.mux.HandleFunc("POST /api/benchmark/switch-relay", s.handleBenchmarkSwitchRelay)
	s.mux.HandleFunc("POST /api/diagnostics/rules/apply", s.handleDiagnosticsRulesApply)
	s.mux.HandleFunc("GET /api/chain-map", s.handleChainMap)
	s.mux.HandleFunc("GET /api/connections", s.handleConnectionsList)
	s.mux.HandleFunc("DELETE /api/connections", s.handleConnectionsCloseAll)
	s.mux.HandleFunc("DELETE /api/connections/{id}", s.handleConnectionClose)
	s.mux.HandleFunc("GET /api/profiles", s.handleProfilesList)
	s.mux.HandleFunc("POST /api/profiles", s.handleProfileCreate)
	s.mux.HandleFunc("PUT /api/profiles/{id}", s.handleProfileUpdate)
	s.mux.HandleFunc("DELETE /api/profiles/{id}", s.handleProfileDelete)
	s.mux.HandleFunc("POST /api/profiles/{id}/proxy-url", s.handleProfileProxyURL)
	s.mux.HandleFunc("GET /api/profiles/{id}/proxy-url", s.handleProfileProxyURLMethodNotAllowed)
	s.mux.HandleFunc("POST /api/profiles/{id}/preflight", s.handleProfilePreflight)
	s.mux.HandleFunc("POST /api/profiles/{id}/launch", s.handleProfileLaunch)
	s.mux.HandleFunc("POST /api/profiles/{id}/stop", s.handleProfileStop)
	s.mux.HandleFunc("POST /api/profiles/{id}/reset", s.handleProfileReset)
	s.mux.HandleFunc("POST /api/profiles/{id}/confirm-anchor", s.handleProfileConfirmAnchor)
	s.mux.HandleFunc("POST /api/profiles/{id}/negative-probes", s.handleProfileNegativeProbes)
	s.mux.HandleFunc("GET /api/profiles/{id}/negative-probes", s.handleProfileAuditMethodNotAllowed)
	s.mux.HandleFunc("POST /api/profiles/{id}/audit-report", s.handleProfileAuditReport)
	s.mux.HandleFunc("GET /api/profiles/{id}/audit-report", s.handleProfileAuditMethodNotAllowed)
	s.mux.HandleFunc("GET /api/ai-accounts", s.handleAIAccountsList)
	s.mux.HandleFunc("GET /api/ai-accounts/clients", s.handleAIClientsScan)
	s.mux.HandleFunc("POST /api/ai-accounts/clients/scan", s.handleAIClientsScan)
	s.mux.HandleFunc("GET /api/ai-accounts/workbench", s.handleAIAccountWorkbench)
	s.mux.HandleFunc("POST /api/ai-accounts", s.handleAIAccountCreate)
	s.mux.HandleFunc("PUT /api/ai-accounts/{id}", s.handleAIAccountUpdate)
	s.mux.HandleFunc("DELETE /api/ai-accounts/{id}", s.handleAIAccountDelete)
	s.mux.HandleFunc("POST /api/ai-accounts/{id}/preflight", s.handleAIAccountPreflight)
	s.mux.HandleFunc("POST /api/ai-accounts/{id}/launch", s.handleAIAccountLaunch)
	s.mux.HandleFunc("POST /api/ai-accounts/{id}/stop", s.handleAIAccountStop)
	s.mux.HandleFunc("GET /api/ai-accounts/{id}/proxy-url", s.handleAIAccountProxyURLDenied)
	s.mux.HandleFunc("POST /api/ai-accounts/{id}/proxy-url", s.handleAIAccountProxyURLDenied)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	writeJSONValue(w, status, redactAPIValue(v))
}

func writeJSONNoStore(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	// POST /api/proxy-url and POST /api/profiles/{id}/proxy-url keep local creds.
	// mux.ServeHTTP reaches those handlers without the Handler() wrapper.
	if allowPlaintextAPIResponse(w) {
		writeJSONValue(w, status, v)
		return
	}
	if _, wrapped := w.(*redactResponseWriter); !wrapped {
		writeJSONValue(w, status, v)
		return
	}
	writeJSONValue(w, status, redactAPIValue(v))
}

func writeMethodNotAllowed(w http.ResponseWriter) {
	writeJSONNoStore(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func writeErr(w http.ResponseWriter, status int, err error) {
	msg := ""
	if err != nil {
		msg = store.RedactSecretURLs(redactAPIText(err.Error()))
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) handlePlatform(w http.ResponseWriter, _ *http.Request) {
	e, err := openEnv()
	kind := "unix"
	if err == nil && compiler.IsPipeController(e.sock) {
		kind = "pipe"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"os":                  runtime.GOOS,
		"controller_kind":     kind,
		"serve_graceful_stop": true,
	})
}

func (s *Server) handleInit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AutoPort bool `json:"auto_port"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st, created, err := initStoreIfMissing(e, body.AutoPort)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !created {
		writeErr(w, http.StatusConflict, fmt.Errorf("store 已存在"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":      e.storePath,
		"port":      st.Port,
		"auto_port": st.AutoPort,
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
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
	ctrl := core.NewController(e.sock)
	coreSt := core.Inspect(e.pid, ctrl)
	out := map[string]any{
		"core":             coreSt,
		"selected":         st.Selected,
		"port":             st.Port,
		"revision":         st.Revision,
		"sources":          len(st.Sources),
		"route_hops":       st.RouteHops,
		"active_chain_id":  st.ActiveChainID,
		"chains":           redactChains(st),
		"diagnostics":      st.Diagnostics,
		"masked_socks_url": store.MaskedSOCKSURL(st.Port),
		"masked_http_url":  store.MaskedHTTPURL(st.Port),
	}
	if st.Selected != "" {
		if n, ok := st.Find(st.Selected); ok {
			out["selected_node"] = store.RedactNode(n)
		}
	}
	if len(st.RouteHops) == 2 {
		if n, ok := st.Find(st.RouteHops[0].NodeID); ok {
			out["transit_node"] = store.RedactNode(n)
		}
	}
	pending, applied := e.runtimeApplyView(st)
	out["pending_apply"] = pending
	out["applied_selected"] = applied.Selected
	out["applied_hops"] = applied.Hops
	// Last successful apply is the compiled config mtime. Never return the path.
	if info, err := os.Stat(e.configYAML); err == nil && !info.IsDir() {
		out["applied_at"] = info.ModTime().UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, out)
}

// importResponse reports an import without node credentials.
func importResponse(res importx.Result) map[string]any {
	return map[string]any{
		"source":   redactSource(res.Source),
		"warnings": res.Warns,
		"skip":     importx.SummarizeSkips(res.Source.Skipped),
	}
}

func redactSourceErr(err error) error {
	if err == nil {
		return nil
	}
	msg := store.RedactSecretURLs(err.Error())
	if msg == err.Error() {
		return err
	}
	return errors.New(msg)
}

func redactSource(src store.Source) store.Source {
	out := src
	// Subscription URLs carry tokens; never return them on list/import APIs.
	out.URL = ""
	out.Error = store.RedactSecretURLs(src.Error)
	out.Nodes = make([]store.Node, len(src.Nodes))
	for i, n := range src.Nodes {
		out.Nodes[i] = store.RedactNode(n)
	}
	return out
}

func (s *Server) handleSources(w http.ResponseWriter, _ *http.Request) {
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
	list := make([]store.Source, 0, len(st.Sources))
	for _, src := range st.Sources {
		list = append(list, redactSource(src))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": list})
}

func (s *Server) handleSourceDelete(w http.ResponseWriter, r *http.Request) {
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
	expected := st.Revision
	if err := st.RemoveSource(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

type sourceBody struct {
	Name         string `json:"name"`
	URL          string `json:"url"`
	Direct       bool   `json:"direct"`
	InsecureHTTP bool   `json:"insecure_http"`
	Interval     int    `json:"interval"`
}

func (s *Server) handleSourceAdd(w http.ResponseWriter, r *http.Request) {
	var body sourceBody
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Name == "" || body.URL == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("需要 name 与 url"))
		return
	}
	res, err := s.fetchAndUpsert(body.Name, "", body.URL, body.Direct, body.InsecureHTTP)
	if err != nil {
		writeErr(w, http.StatusBadRequest, redactSourceErr(err))
		return
	}
	if body.Interval > 0 {
		if err := s.applySourceInterval(res.Source.ID, body.Interval); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		res.Source.Interval = body.Interval
	}
	writeJSON(w, http.StatusOK, importResponse(res))
}

func (s *Server) handleSourceUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Direct       bool `json:"direct"`
		InsecureHTTP bool `json:"insecure_http"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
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
	src, _, ok := st.FindSource(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("来源不存在"))
		return
	}
	if src.URL == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("该来源没有订阅 URL"))
		return
	}
	useDirect := body.Direct || src.FetchVia == store.FetchViaDirect
	insecureHTTP := body.InsecureHTTP || sourceURLNeedsInsecureHTTP(src.URL)
	res, err := s.fetchAndUpsert(src.Name, src.ID, src.URL, useDirect, insecureHTTP)
	if err != nil {
		s.recordSourceFetchFailure(src.ID, err)
		writeErr(w, http.StatusBadRequest, redactSourceErr(err))
		return
	}
	writeJSON(w, http.StatusOK, importResponse(res))
}

func (s *Server) handleSourceEdit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Name         *string `json:"name"`
		URL          *string `json:"url"`
		Direct       *bool   `json:"direct"`
		InsecureHTTP bool    `json:"insecure_http"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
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
	src, _, ok := st.FindSource(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("来源不存在"))
		return
	}

	name := src.Name
	if body.Name != nil {
		name, err = store.NormalizeSourceName(*body.Name)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	if st.SourceNameTaken(name, src.ID) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("来源名称已存在：%s", name))
		return
	}

	rawURL := src.URL
	if body.URL != nil {
		rawURL = strings.TrimSpace(*body.URL)
	}
	if src.URL == "" {
		if body.URL != nil && rawURL != "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("仅订阅来源可修改链接"))
			return
		}
		if body.Direct != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("仅订阅来源可修改抓取方式"))
			return
		}
		expected := st.Revision
		if err := st.RenameSource(src.ID, name); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		updated, _, _ := st.FindSource(src.ID)
		writeJSON(w, http.StatusOK, map[string]any{"source": redactSource(updated)})
		return
	}
	if rawURL == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("需要 url"))
		return
	}

	useDirect := src.FetchVia == store.FetchViaDirect
	if body.Direct != nil {
		useDirect = *body.Direct
	}
	urlChanged := rawURL != src.URL
	viaChanged := useDirect != (src.FetchVia == store.FetchViaDirect)
	if !urlChanged && !viaChanged {
		expected := st.Revision
		if err := st.RenameSource(src.ID, name); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		updated, _, _ := st.FindSource(src.ID)
		writeJSON(w, http.StatusOK, map[string]any{"source": redactSource(updated)})
		return
	}

	prevNodes := append([]store.Node(nil), src.Nodes...)
	res, err := s.fetchAndUpsert(name, src.ID, rawURL, useDirect, body.InsecureHTTP)
	if err != nil {
		writeErr(w, http.StatusBadRequest, redactSourceErr(err))
		return
	}
	if err := s.pruneAfterSourceReplace(prevNodes); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	st, err = e.loadStore()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updated, _, _ := st.FindSource(src.ID)
	res.Source = updated
	writeJSON(w, http.StatusOK, importResponse(res))
}

func (s *Server) pruneAfterSourceReplace(prevNodes []store.Node) error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	st, err := e.loadStore()
	if err != nil {
		return err
	}
	beforeSelected := st.Selected
	beforeChains := len(st.Chains)
	beforeActive := st.ActiveChainID
	st.PruneMissingSourceNodes(prevNodes)
	if st.Selected == beforeSelected && len(st.Chains) == beforeChains && st.ActiveChainID == beforeActive {
		return nil
	}
	expected := st.Revision
	return st.Save(e.storePath, e.lockPath, expected)
}

func (s *Server) fetchAndUpsert(name, id, rawURL string, direct, insecureHTTP bool) (importx.Result, error) {
	e, err := openEnv()
	if err != nil {
		return importx.Result{}, err
	}
	st, err := e.loadStore()
	if err != nil {
		return importx.Result{}, err
	}
	expected := st.Revision
	if id == "" {
		if old, _, ok := st.FindSource(name); ok {
			id = old.ID
		}
	}
	proxyURL := ""
	if !direct {
		ctrl := core.NewController(e.sock)
		cst := core.Inspect(e.pid, ctrl)
		if !cst.ControllerAlive || len(st.RouteHops) == 0 {
			return importx.Result{}, fmt.Errorf("订阅默认经链路抓取，但核心未运行或尚无链路；请勾选直连或先 start")
		}
		proxyURL = st.ProxyURLH()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	data, usage, err := importx.FetchSubscription(ctx, importx.FetchOptions{
		URL: rawURL, Direct: direct, InsecureHTTP: insecureHTTP, ProxyURL: proxyURL,
	})
	if err != nil {
		return importx.Result{}, err
	}
	fetchVia := store.FetchViaRoute
	if direct {
		fetchVia = store.FetchViaDirect
	}
	res, err := importx.ParseYAML(data, name, store.SourceKindURL, rawURL, fetchVia, id)
	if err != nil {
		return importx.Result{}, err
	}
	res.Source.Usage = usage
	st.UpsertSource(res.Source)
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		return importx.Result{}, err
	}
	return res, nil
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("source")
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
	transitID := ""
	if len(st.RouteHops) == 2 {
		transitID = st.RouteHops[0].NodeID
	}
	type nodeRow struct {
		SourceID   string     `json:"source_id"`
		SourceName string     `json:"source_name"`
		Node       store.Node `json:"node"`
		Selected   bool       `json:"selected"`
		Transit    bool       `json:"transit"`
	}
	rows := make([]nodeRow, 0)
	for _, src := range st.Sources {
		if filter != "" && src.ID != filter && src.Name != filter {
			continue
		}
		for _, n := range src.Nodes {
			rows = append(rows, nodeRow{
				SourceID: src.ID, SourceName: src.Name,
				Node:     store.RedactNode(n),
				Selected: n.ID == st.Selected,
				Transit:  n.ID == transitID,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": rows})
}

func (s *Server) handleSelect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		NodeID string `json:"node_id"`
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
	id := body.NodeID
	if _, ok := st.Find(id); !ok {
		if n, ok := st.FindByName(id); ok {
			id = n.ID
		}
	}
	if err := st.SelectNode(id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	n, _ := st.Find(id)
	writeJSON(w, http.StatusOK, map[string]any{"node": store.RedactNode(n)})
}

func (s *Server) handleRoute(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ExitID    string           `json:"exit_id"`
		TransitID string           `json:"transit_id"`
		HopIDs    []string         `json:"hop_ids"`
		Hops      []store.RouteHop `json:"hops"`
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
	switch {
	case len(body.Hops) > 0:
		if err := st.SetRouteFromHops(body.Hops); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	case len(body.HopIDs) > 0:
		if err := st.SetRouteHops(body.HopIDs); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	case body.ExitID != "":
		if err := st.SetRoute(body.TransitID, body.ExitID); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("需要 exit_id 或 hop_ids"))
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"route_hops":      st.RouteHops,
		"selected":        st.Selected,
		"active_chain_id": st.ActiveChainID,
	})
}

func (s *Server) handleImportCandidates(w http.ResponseWriter, r *http.Request) {
	cands := importx.DetectLocalCandidates()
	if cands == nil {
		cands = []importx.Candidate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": cands})
}

func (s *Server) handleImportLocal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Path == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("需要 path"))
		return
	}
	clean := filepath.Clean(body.Path)
	home, err := os.UserHomeDir()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !strings.HasPrefix(clean, home+string(os.PathSeparator)) {
		writeErr(w, http.StatusForbidden, fmt.Errorf("只允许导入主目录下的配置"))
		return
	}
	b, err := os.ReadFile(clean)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(b) > store.MaxImportBytes {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("内容过大"))
		return
	}
	name, ok := importx.CandidateName(clean)
	if !ok {
		name = strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))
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
	res, err := importx.ParseYAML(b, name, store.SourceKindFile, "", "", "")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	expected := st.Revision
	st.UpsertSource(res.Source)
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, importResponse(res))
}

func (s *Server) handleImportURI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		URI  string `json:"uri"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.URI == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("需要 uri"))
		return
	}
	name := body.Name
	if name == "" {
		name = "socks5"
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
	res, err := importx.ParseProxyURI(name, body.URI)
	if err != nil {
		writeErr(w, http.StatusBadRequest, redactSourceErr(err))
		return
	}
	expected := st.Revision
	st.UpsertSource(res.Source)
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, importResponse(res))
}

func (s *Server) handleImportYAML(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Content == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("需要 content"))
		return
	}
	if len(body.Content) > store.MaxImportBytes {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("内容过大"))
		return
	}
	name := body.Name
	if name == "" {
		name = "local"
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
	res, err := importx.ParseYAML([]byte(body.Content), name, store.SourceKindFile, "", "", "")
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	expected := st.Revision
	st.UpsertSource(res.Source)
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, importResponse(res))
}

// The core executable is never taken from API requests; only PROXYCTL_CORE,
// the bundled core, data/bin or PATH can select it.
func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	expected := st.Revision
	yamlBytes, err := e.compile(st)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	tmpCfg := e.configYAML + ".check"
	if err := store.WriteBytes(tmpCfg, yamlBytes); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	defer os.Remove(tmpCfg)
	if r, err := core.ResolveCore("", paths.DefaultCore(e.dataRoot)); err == nil {
		if runtime.GOOS == "windows" {
			if err := checkSetupDigest(r); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		if err := core.TestConfig(r.Path, e.runtimeDir, tmpCfg); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	reloaded := false
	connectionsClosed := 0
	if cst.ControllerAlive {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := core.PersistAndReload(ctx, ctrl, e.configYAML, paths.ConfigBackup(e.stateRoot), yamlBytes); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		reloaded = true
		connectionsClosed, _ = core.FlushConnectionsAfterReload(ctx, ctrl, st.Diagnostics.FlushConnectionsAfterReload)
	} else {
		if err := store.WriteBytes(e.configYAML, yamlBytes); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	e.recordApplied(st)
	out := map[string]any{
		"config_path": e.configYAML,
		"reloaded":    reloaded,
	}
	if reloaded {
		out["connections_closed"] = connectionsClosed
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := startCoreEnv(e); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "started"})
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	bin, _ := core.ResolveBinary("", paths.DefaultCore(e.dataRoot))
	if err := core.Stop(e.pid, e.sock, e.runtimeDir, bin); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	_ = markCoreDesired(e.stateRoot, coreDesiredStopped)
	writeJSON(w, http.StatusOK, map[string]string{"ok": "stopped"})
}

func (s *Server) handleProxyURLMethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	writeMethodNotAllowed(w)
}

func (s *Server) handleProxyURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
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
	writeJSONNoStore(w, http.StatusOK, map[string]string{
		"proxy_url":      st.ProxyURLH(),
		"http_proxy_url": st.HTTPProxyURL(),
	})
}

func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	testURL := r.URL.Query().Get("url")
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
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	if !cst.ControllerAlive {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("核心未运行"))
		return
	}
	if len(st.RouteHops) == 0 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("空链路"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	res, err := core.API(ctx, ctrl, http.MethodGet, exitDelayPath(st), nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	defer res.Body.Close()
	delayBody, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	rawDelay := strings.TrimSpace(string(delayBody))
	out := map[string]any{
		"delay_status": res.StatusCode,
		"delay_body":   rawDelay,
	}
	if ms, ok := parseMihomoDelay(rawDelay); ok {
		out["delay_ms"] = ms
	}
	if testURL != "" {
		code, fetchBody, err := fetchViaSOCKS(ctx, st.ProxyURLH(), testURL)
		if err != nil {
			out["fetch_error"] = err.Error()
			out["ok"] = false
		} else {
			out["fetch_status"] = code
			out["fetch_url"] = testURL
			if len(fetchBody) > 0 {
				trim := strings.TrimSpace(string(fetchBody))
				out["fetch_body"] = trim
				if ip := parseEgressIP(trim); ip != "" {
					out["egress_ip"] = ip
					if w := store.IPRuleWarning(st.Diagnostics, ip); w != "" {
						out["ip_rule_warning"] = w
					}
				}
			}
			out["ok"] = code >= 200 && code < 400
		}
	} else {
		out["ok"] = res.StatusCode >= 200 && res.StatusCode < 400
	}
	writeJSON(w, http.StatusOK, out)
}

func parseEgressIP(body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	var m struct {
		IP string `json:"ip"`
	}
	if err := json.Unmarshal([]byte(body), &m); err == nil && m.IP != "" {
		return m.IP
	}
	if net.ParseIP(body) != nil {
		return body
	}
	return ""
}

func fetchViaSOCKS(ctx context.Context, proxyURL, raw string) (int, []byte, error) {
	u, err := url.Parse(proxyURL)
	if err != nil {
		return 0, nil, err
	}
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(u)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return 0, nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, body, nil
}

func ensurePortListening(port int) error {
	deadline := time.Now().Add(3 * time.Second)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("启动后未在 %s 监听到端口", addr)
}
