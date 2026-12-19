package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

var aiAccountForbiddenFields = []string{
	"password", "passwd", "token", "secret", "api_key", "apikey",
	"cookie", "cookies", "authorization", "auth", "credential",
	"credentials", "login", "email", "session", "access_token",
	"refresh_token", "proxy_url", "http_proxy_url",
}

type aiAccountInputBody struct {
	Name         string `json:"name"`
	Platform     string `json:"platform"`
	Plan         string `json:"plan"`
	Notes        string `json:"notes"`
	ProfileID    string `json:"profile_id"`
	LaunchMethod string `json:"launch_method"`
}

type aiAccountView struct {
	store.AIAccountPublic
	Runtime  *browserlaunch.RuntimeStatus `json:"runtime,omitempty"`
	LastGate *exitgate.GateResult         `json:"last_gate,omitempty"`
	Status   string                       `json:"status"`
	Reason   string                       `json:"reason,omitempty"`
}

func decodeAIAccountBody(r *http.Request) (aiAccountInputBody, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return aiAccountInputBody{}, err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return aiAccountInputBody{}, err
	}
	for existing := range keys {
		for _, k := range aiAccountForbiddenFields {
			if strings.EqualFold(existing, k) {
				return aiAccountInputBody{}, fmt.Errorf("拒绝保存登录凭据字段 %q；proxyctl 不读取或托管官方登录令牌", existing)
			}
		}
	}
	var body aiAccountInputBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return aiAccountInputBody{}, err
	}
	return body, nil
}

func (s *Server) accountViewOf(a store.AIAccount, st store.Store, statuses map[string]browserlaunch.RuntimeStatus) aiAccountView {
	pub := st.RedactAIAccount(a)
	view := aiAccountView{AIAccountPublic: pub, Status: "idle"}
	if a.ProfileID == "" || !pub.ProfileBound {
		view.Status = "unbound"
		view.Reason = "未绑定运行环境"
		return view
	}
	p, _, ok := st.FindProfile(a.ProfileID)
	if !ok {
		view.Status = "unbound"
		view.Reason = "绑定的环境不存在"
		return view
	}
	rt, hasRT := statuses[p.ID]
	if !hasRT {
		rt = browserlaunch.RuntimeStatus{ProfileID: p.ID}
	}
	view.Runtime = &rt
	view.LastGate = s.profiles.getLastGate(p.ID)
	if p.IsCircuitBroken() {
		view.Status = "blocked"
		view.Reason = "出口熔断已激活"
		return view
	}
	if rt.Running {
		view.Status = "running"
		return view
	}
	if a.LaunchMethod != store.AIAccountLaunchBrowser {
		view.Status = "pending_client"
		if a.LaunchMethod == store.AIAccountLaunchClaudeCode {
			view.Reason = "Claude Code 的环境变量与会话隔离待适配"
		} else {
			view.Reason = "客户端隔离待验证"
		}
		return view
	}
	if view.LastGate != nil {
		if view.LastGate.Allowed {
			view.Status = "precheck_ok"
		} else {
			view.Status = "blocked"
			view.Reason = view.LastGate.Reason
		}
		return view
	}
	view.Status = "idle"
	return view
}

func (s *Server) handleAIAccountsList(w http.ResponseWriter, _ *http.Request) {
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
	views := make([]aiAccountView, 0, len(st.AIAccounts))
	for _, a := range st.AIAccounts {
		views = append(views, s.accountViewOf(a, st, statuses))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts":   views,
		"core_alive": s.profiles.isCoreAlive(e),
	})
}

func (s *Server) handleAIAccountCreate(w http.ResponseWriter, r *http.Request) {
	body, err := decodeAIAccountBody(r)
	if err != nil {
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
	created, err := st.CreateAIAccount(store.AIAccount{
		Name: body.Name, Platform: body.Platform, Plan: body.Plan, Notes: body.Notes,
		ProfileID: body.ProfileID, LaunchMethod: body.LaunchMethod,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account": s.accountViewOf(created, st, s.profiles.mgr.Statuses()),
	})
}

func (s *Server) handleAIAccountUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidAIAccountID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的账号 ID：%q", id))
		return
	}
	body, err := decodeAIAccountBody(r)
	if err != nil {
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
	updated, err := st.UpdateAIAccount(id, store.AIAccount{
		Name: body.Name, Platform: body.Platform, Plan: body.Plan, Notes: body.Notes,
		ProfileID: body.ProfileID, LaunchMethod: body.LaunchMethod,
	})
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "不存在") {
			status = http.StatusNotFound
		}
		writeErr(w, status, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account": s.accountViewOf(updated, st, s.profiles.mgr.Statuses()),
	})
}

func (s *Server) handleAIAccountDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !store.ValidAIAccountID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的账号 ID：%q", id))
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
	deleted, err := st.DeleteAIAccount(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err := st.Save(e.storePath, e.lockPath, expected); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted.ID})
}

func (s *Server) loadBoundAccount(w http.ResponseWriter, r *http.Request) (env, store.Store, store.AIAccount, store.BrowserProfile, bool) {
	id := r.PathValue("id")
	if !store.ValidAIAccountID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的账号 ID：%q", id))
		return env{}, store.Store{}, store.AIAccount{}, store.BrowserProfile{}, false
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return env{}, store.Store{}, store.AIAccount{}, store.BrowserProfile{}, false
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return env{}, store.Store{}, store.AIAccount{}, store.BrowserProfile{}, false
	}
	a, _, ok := st.FindAIAccount(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("AI 账号不存在：%s", id))
		return env{}, store.Store{}, store.AIAccount{}, store.BrowserProfile{}, false
	}
	if strings.TrimSpace(a.ProfileID) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("账号未绑定运行环境"))
		return env{}, store.Store{}, store.AIAccount{}, store.BrowserProfile{}, false
	}
	p, _, ok := st.FindProfile(a.ProfileID)
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("账号绑定的环境不存在"))
		return env{}, store.Store{}, store.AIAccount{}, store.BrowserProfile{}, false
	}
	return e, st, a, p, true
}

func (s *Server) handleAIAccountPreflight(w http.ResponseWriter, r *http.Request) {
	e, st, a, p, ok := s.loadBoundAccount(w, r)
	if !ok {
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
			"account_id": a.ID,
			"profile_id": p.ID,
		})
		return
	}
	gate := exitgate.CheckAccountNetworkPath(r.Context(), p, s.profiles.probeOpts)
	s.profiles.setLastGate(p.ID, gate)
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id": a.ID,
		"profile_id": p.ID,
		"gate":       gate,
		"scope":      "network_path",
	})
}

func (s *Server) handleAIAccountLaunch(w http.ResponseWriter, r *http.Request) {
	e, st, a, p, ok := s.loadBoundAccount(w, r)
	if !ok {
		return
	}
	if a.LaunchMethod != store.AIAccountLaunchBrowser {
		writeErr(w, http.StatusConflict, errors.New("该启动方式尚未完成独立代理与会话隔离验证，拒绝启动。可改用独立浏览器"))
		return
	}
	if s.profiles.mgr.IsRunning(p.ID) {
		writeErr(w, http.StatusConflict, browserlaunch.ErrAlreadyRunning)
		return
	}
	if !s.profiles.isCoreAlive(e) {
		writeErr(w, http.StatusBadRequest, errors.New("核心未运行，拒绝启动"))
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
			"error":      "出口熔断已激活，拒绝启动",
			"account_id": a.ID,
			"profile_id": p.ID,
		})
		return
	}

	gate := exitgate.CheckAccountNetworkPath(r.Context(), p, s.profiles.probeOpts)
	s.profiles.setLastGate(p.ID, gate)
	if !gate.Allowed {
		reason := strings.TrimSpace(gate.Reason)
		if reason == "" {
			reason = "网络与出口预检未通过，拒绝启动"
		}
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":      reason,
			"gate":       gate,
			"account_id": a.ID,
			"profile_id": p.ID,
			"scope":      "network_path",
		})
		return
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
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id": a.ID,
		"profile_id": p.ID,
		"runtime":    rt,
		"gate":       gate,
		"scope":      "network_path",
	})
}

func (s *Server) handleAIAccountStop(w http.ResponseWriter, r *http.Request) {
	_, _, a, p, ok := s.loadBoundAccount(w, r)
	if !ok {
		return
	}
	rt, err := s.profiles.mgr.Stop(p.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.profiles.supervisorChanged("")
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id": a.ID,
		"profile_id": p.ID,
		"runtime":    rt,
	})
}

func (s *Server) handleAIAccountProxyURLDenied(w http.ResponseWriter, _ *http.Request) {
	writeJSONNoStore(w, http.StatusNotFound, map[string]string{
		"error": "AI 账号接口不返回代理凭据；请在环境页显式复制代理地址",
	})
}
