package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/diag"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/probe"
	"github.com/Yang1999222/proxyctl/internal/store"
)

type profileService struct {
	mgr        *browserlaunch.Manager
	supervisor *exitgate.Supervisor
	runner     *exitSupervisorRunner

	mu        sync.RWMutex
	lastGates map[string]exitgate.GateResult
	// lastNegative holds redacted results of the most recent user-requested negative probe run.
	lastNegative map[string][]probe.NegativeResult

	// Test seams (zero value in production).
	probeOpts      exitgate.ProbeOptions
	negativeOpts   probe.NegativeOptions
	coreAliveCheck func(e env) bool
	selfCheckFn    func(profileID string) *browserlaunch.SelfCheckReport
}

// lastSelfCheck returns the current browser run's page self-check, or nil.
func (ps *profileService) lastSelfCheck(profileID string) *browserlaunch.SelfCheckReport {
	if ps.selfCheckFn != nil {
		return ps.selfCheckFn(profileID)
	}
	return ps.mgr.LastSelfCheck(profileID)
}

func newProfileService() *profileService {
	return &profileService{
		mgr:          browserlaunch.NewManager(),
		lastGates:    make(map[string]exitgate.GateResult),
		lastNegative: make(map[string][]probe.NegativeResult),
	}
}

func (ps *profileService) stopAll() {
	if ps == nil || ps.mgr == nil {
		return
	}
	ps.mgr.StopAll()
}

func (ps *profileService) isCoreAlive(e env) bool {
	if ps != nil && ps.coreAliveCheck != nil {
		return ps.coreAliveCheck(e)
	}
	ctrl := core.NewController(e.sock)
	return core.Inspect(e.pid, ctrl).ControllerAlive
}

func (ps *profileService) setLastGate(profileID string, gate exitgate.GateResult) {
	ps.mu.Lock()
	ps.lastGates[profileID] = gate
	ps.mu.Unlock()
}

func (ps *profileService) clearLastGate(profileID string) {
	ps.mu.Lock()
	delete(ps.lastGates, profileID)
	delete(ps.lastNegative, profileID)
	ps.mu.Unlock()
}

func (ps *profileService) setLastNegative(profileID string, results []probe.NegativeResult) {
	cp := append([]probe.NegativeResult(nil), results...)
	ps.mu.Lock()
	ps.lastNegative[profileID] = cp
	ps.mu.Unlock()
}

func (ps *profileService) getLastNegative(profileID string) []probe.NegativeResult {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	return append([]probe.NegativeResult(nil), ps.lastNegative[profileID]...)
}

func (ps *profileService) getLastGate(profileID string) *exitgate.GateResult {
	ps.mu.RLock()
	g, ok := ps.lastGates[profileID]
	ps.mu.RUnlock()
	if !ok {
		return nil
	}
	copyGate := g
	return &copyGate
}

type profileView struct {
	store.BrowserProfilePublic
	Runtime  browserlaunch.RuntimeStatus `json:"runtime"`
	LastGate *exitgate.GateResult        `json:"last_gate,omitempty"`
}

func (ps *profileService) viewOf(p store.BrowserProfile, st store.Store, statuses map[string]browserlaunch.RuntimeStatus) profileView {
	pub := store.RedactProfile(p, st)
	rt, ok := statuses[p.ID]
	if !ok {
		rt = browserlaunch.RuntimeStatus{
			ProfileID: p.ID,
			Running:   false,
		}
	}
	return profileView{
		BrowserProfilePublic: pub,
		Runtime:              rt,
		LastGate:             redactProfileGate(ps.getLastGate(p.ID)),
	}
}

// redactProfileGate masks full IPs and credential-like text in gate reason/error
// before the result is returned to the UI or audit drawer. Probe.EgressIP stays
// available for the profiles page's dedicated egress field.
func redactProfileGate(g *exitgate.GateResult) *exitgate.GateResult {
	if g == nil {
		return nil
	}
	copyGate := *g
	copyGate.Reason = diag.ScrubText(copyGate.Reason)
	copyGate.Probe.Error = diag.ScrubText(copyGate.Probe.Error)
	return &copyGate
}

type profileInputBody struct {
	Name        string                 `json:"name"`
	Notes       string                 `json:"notes"`
	Preset      string                 `json:"preset"`
	ChainID     string                 `json:"chain_id"`
	Browser     string                 `json:"browser"`
	Port        int                    `json:"port"`
	ExitPolicy  *store.ExitPolicy      `json:"exit_policy"`
	Fingerprint *store.FingerprintSpec `json:"fingerprint"`
	Apply       *bool                  `json:"apply"`
}

func (s *Server) handleProfilesList(w http.ResponseWriter, _ *http.Request) {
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
	statuses := s.profiles.mgr.Statuses()
	views := make([]profileView, 0, len(st.Profiles))
	for _, p := range st.Profiles {
		views = append(views, s.profiles.viewOf(p, st, statuses))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"profiles":   views,
		"browsers":   browserlaunch.DetectBrowsers(),
		"core_alive": s.profiles.isCoreAlive(e),
	})
}

func (s *Server) handleProfileCreate(w http.ResponseWriter, r *http.Request) {
	var body profileInputBody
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

	ep := store.ExitPolicy{
		Enabled:    true,
		TimeoutSec: store.DefaultProbeTimeoutS,
	}
	if body.ExitPolicy != nil {
		ep = *body.ExitPolicy
	}
	var fp store.FingerprintSpec
	if body.Fingerprint != nil {
		fp = *body.Fingerprint
	}

	p, err := st.CreateProfile(store.BrowserProfile{
		Name:        body.Name,
		Notes:       body.Notes,
		Preset:      body.Preset,
		ChainID:     body.ChainID,
		Browser:     body.Browser,
		Port:        body.Port,
		ExitPolicy:  ep,
		Fingerprint: fp,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}

	reloaded := false
	var reloadErrMsg string
	if body.Apply == nil || *body.Apply {
		var applyErr error
		reloaded, applyErr = e.applyStoreConfig(st)
		if applyErr != nil {
			reloadErrMsg = applyErr.Error()
		}
	}

	out := map[string]any{
		"profile":  s.profiles.viewOf(p, st, s.profiles.mgr.Statuses()),
		"reloaded": reloaded,
	}
	if reloadErrMsg != "" {
		out["reload_error"] = reloadErrMsg
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProfileUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
		return
	}
	var body profileInputBody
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

	cur, _, ok := st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}
	if preset, err := store.NormalizeProfilePreset(body.Preset); err != nil || (preset != "" && preset != cur.Preset) {
		writeErr(w, http.StatusBadRequest, errors.New("preset 仅可在创建环境时指定"))
		return
	}
	if body.Port != 0 && body.Port != cur.Port && s.profiles.mgr.IsRunning(cur.ID) {
		writeErr(w, http.StatusConflict, errors.New("浏览器运行中无法修改本地监听端口，请先停止"))
		return
	}

	ep := cur.ExitPolicy
	if body.ExitPolicy != nil {
		ep = *body.ExitPolicy
	}
	fp := cur.Fingerprint
	if body.Fingerprint != nil {
		fp = *body.Fingerprint
	}

	updated, err := st.UpdateProfile(id, store.BrowserProfile{
		Name:        body.Name,
		Notes:       body.Notes,
		ChainID:     body.ChainID,
		Browser:     body.Browser,
		Port:        body.Port,
		ExitPolicy:  ep,
		Fingerprint: fp,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if updated.ChainID != cur.ChainID || updated.Port != cur.Port || body.ExitPolicy != nil {
		s.profiles.clearLastGate(updated.ID)
	}
	s.profiles.supervisorChanged(updated.ID)

	reloaded := false
	var reloadErrMsg string
	if body.Apply == nil || *body.Apply {
		var applyErr error
		reloaded, applyErr = e.applyStoreConfig(st)
		if applyErr != nil {
			reloadErrMsg = applyErr.Error()
		}
	}

	out := map[string]any{
		"profile":  s.profiles.viewOf(updated, st, s.profiles.mgr.Statuses()),
		"reloaded": reloaded,
	}
	if reloadErrMsg != "" {
		out["reload_error"] = reloadErrMsg
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProfileDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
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

	if _, _, ok := st.FindProfile(id); !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}

	_, _ = s.profiles.mgr.Stop(id)

	deleted, err := st.DeleteProfile(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	s.profiles.clearLastGate(deleted.ID)
	s.profiles.supervisorChanged(deleted.ID)

	if store.ValidProfileID(deleted.ID) {
		profDir := paths.ProfileDir(e.stateRoot, deleted.ID)
		if filepath.Base(filepath.Clean(profDir)) == deleted.ID {
			_ = os.RemoveAll(profDir)
		}
	}

	reloaded, _ := e.applyStoreConfig(st)
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":  deleted.ID,
		"reloaded": reloaded,
	})
}

func (s *Server) handleProfileProxyURLMethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	writeMethodNotAllowed(w)
}

// handleProfileProxyURL is the ONLY endpoint that returns plaintext proxy credentials.
func (s *Server) handleProfileProxyURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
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
	p, _, ok := st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}
	writeJSONNoStore(w, http.StatusOK, map[string]string{
		"proxy_url":      p.ProxyURLH(),
		"http_proxy_url": p.HTTPProxyURL(),
	})
}

func (s *Server) handleProfilePreflight(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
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
	p, _, ok := st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}
	if !s.profiles.isCoreAlive(e) {
		writeErr(w, http.StatusBadRequest, errors.New("核心未运行，请先启动核心"))
		return
	}
	if _, _, err := st.ResolveProfileChainHops(p.ChainID); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("环境绑定的链路无效：%w", err))
		return
	}
	if err := ensureProfilePortReady(e, st, p.Port); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if p.IsCircuitBroken() {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":      "出口熔断已激活，拒绝预检",
			"profile_id": p.ID,
		})
		return
	}

	gate := exitgate.CheckProfile(r.Context(), p, s.profiles.probeOpts)
	s.profiles.setLastGate(p.ID, gate)
	writeJSON(w, http.StatusOK, map[string]any{
		"profile_id": p.ID,
		"gate":       redactProfileGate(&gate),
	})
}

func (s *Server) handleProfileLaunch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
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
	p, _, ok := st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}
	if s.profiles.mgr.IsRunning(p.ID) {
		writeErr(w, http.StatusConflict, browserlaunch.ErrAlreadyRunning)
		return
	}

	// Fail-closed gate: core must be alive, bound chain must be valid, and listener port must be ready.
	if !s.profiles.isCoreAlive(e) {
		writeErr(w, http.StatusBadRequest, errors.New("核心未运行，拒绝启动隔离浏览器"))
		return
	}
	if _, _, err := st.ResolveProfileChainHops(p.ChainID); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("环境绑定的链路无效，拒绝启动：%w", err))
		return
	}
	if err := ensureProfilePortReady(e, st, p.Port); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if p.IsCircuitBroken() {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":      "出口熔断已激活，拒绝启动隔离浏览器",
			"profile_id": p.ID,
		})
		return
	}

	var gatePtr *exitgate.GateResult
	if p.ExitPolicy.Enabled {
		gate := exitgate.CheckProfile(r.Context(), p, s.profiles.probeOpts)
		s.profiles.setLastGate(p.ID, gate)
		gatePtr = &gate
		if !gate.Allowed {
			reason := strings.TrimSpace(gate.Reason)
			if reason == "" {
				reason = "出口校验未通过，拒绝启动隔离浏览器"
			}
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": diag.ScrubText(reason),
				"gate":  redactProfileGate(&gate),
			})
			return
		}
	}

	browserDir := paths.ProfileBrowserDir(e.stateRoot, p.ID)
	rt, err := s.profiles.mgr.Launch(p, browserDir)
	if err != nil {
		if errors.Is(err, browserlaunch.ErrAlreadyRunning) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.profiles.supervisorChanged("")

	out := map[string]any{
		"profile_id": p.ID,
		"runtime":    rt,
	}
	if gatePtr != nil {
		out["gate"] = redactProfileGate(gatePtr)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProfileStop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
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
	if _, _, ok := st.FindProfile(id); !ok && !s.profiles.mgr.IsRunning(id) {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}
	rt, err := s.profiles.mgr.Stop(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.profiles.supervisorChanged("")
	writeJSON(w, http.StatusOK, map[string]any{
		"profile_id": id,
		"runtime":    rt,
	})
}

type confirmAnchorBody struct {
	Anchor *store.ExitAnchor `json:"anchor,omitempty"`
}

// handleProfileConfirmAnchor clears drift circuit-break state and unlocks a running bridge.
// Optional JSON body may supply a new exit_policy.anchor snapshot (manual static bind).
func (s *Server) handleProfileConfirmAnchor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
		return
	}
	var body confirmAnchorBody
	if r.Body != nil {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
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

	cur, idx, ok := st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}

	if err := store.ClearCircuitBreak(e.stateRoot, id); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	st.Profiles[idx].CircuitBreak = nil
	_ = s.profiles.mgr.Unlock(id)

	if body.Anchor != nil {
		a := *body.Anchor
		if err := store.NormalizeExitAnchor(&a); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if a.BoundAt.IsZero() {
			a.BoundAt = time.Now().UTC()
		}
		ep := cur.ExitPolicy
		ep.Anchor = &a
		updated, err := st.UpdateProfile(id, store.BrowserProfile{
			Name:        cur.Name,
			Notes:       cur.Notes,
			ChainID:     cur.ChainID,
			Browser:     cur.Browser,
			Port:        cur.Port,
			ExitPolicy:  ep,
			Fingerprint: cur.Fingerprint,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
		cur = updated
	}

	st, err = e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cur, _, ok = st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}

	reloaded := false
	var reloadErrMsg string
	if reloaded, err = e.applyStoreConfig(st); err != nil {
		reloadErrMsg = err.Error()
	}
	s.profiles.supervisorChanged(id)

	out := map[string]any{
		"profile":  s.profiles.viewOf(cur, st, s.profiles.mgr.Statuses()),
		"reloaded": reloaded,
	}
	if reloadErrMsg != "" {
		out["reload_error"] = reloadErrMsg
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleProfileReset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidProfileID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的环境 ID：%q", id))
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
	p, _, ok := st.FindProfile(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("隔离环境不存在：%s", id))
		return
	}
	if s.profiles.mgr.IsRunning(p.ID) {
		writeErr(w, http.StatusConflict, browserlaunch.ErrProfileRunning)
		return
	}

	// Snapshot egress hashes before wiping browser data; exit-history.json is kept (P8.1d).
	if err := store.SnapshotPreResetExits(e.stateRoot, p.ID, time.Time{}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	profileDir := paths.ProfileDir(e.stateRoot, p.ID)
	if err := s.profiles.mgr.ResetProfileData(p.ID, profileDir); err != nil {
		if errors.Is(err, browserlaunch.ErrProfileRunning) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.profiles.clearLastGate(p.ID)

	writeJSON(w, http.StatusOK, map[string]any{
		"profile_id": p.ID,
		"reset":      true,
	})
}

func isLoopbackPortListening(port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func ensureProfilePortReady(e env, st store.Store, port int) error {
	if isLoopbackPortListening(port) {
		return nil
	}
	if _, err := e.applyStoreConfig(st); err != nil {
		return fmt.Errorf("同步环境监听端口配置失败：%w", err)
	}
	if err := ensurePortListening(port); err != nil {
		return fmt.Errorf("环境代理端口 127.0.0.1:%d 未就绪：%w", port, err)
	}
	return nil
}
