package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Yang1999222/proxyctl/internal/browserlaunch"
	"github.com/Yang1999222/proxyctl/internal/diag"
	"github.com/Yang1999222/proxyctl/internal/exitgate"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

var aiAccountForbiddenFields = []string{
	"password", "passwd", "token", "secret", "api_key", "apikey",
	"cookie", "cookies", "authorization", "auth", "credential",
	"credentials", "login", "email", "session", "access_token",
	"refresh_token", "proxy_url", "http_proxy_url",
	"browser_dir", "data_dir", "user_data_dir", "profile_path", "path",
}

const (
	aiStepOK      = "ok"
	aiStepBlocked = "blocked"
	aiStepSkipped = "skipped"
)

type aiAccountInputBody struct {
	Name         string `json:"name"`
	Platform     string `json:"platform"`
	Plan         string `json:"plan"`
	Notes        string `json:"notes"`
	ProfileID    string `json:"profile_id"`
	LaunchMethod string `json:"launch_method"`
}

type aiAccountStep struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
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
				return aiAccountInputBody{}, fmt.Errorf("拒绝保存登录凭据或本地路径字段 %q；proxyctl 不读取或托管官方登录令牌", existing)
			}
		}
	}
	var body aiAccountInputBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return aiAccountInputBody{}, err
	}
	return body, nil
}

func redactAIAccountRuntime(rt browserlaunch.RuntimeStatus) browserlaunch.RuntimeStatus {
	// last_error may contain local browser or profile paths; never return them.
	rt.LastError = ""
	return rt
}

func redactAIAccountText(s string) string {
	return diag.ScrubText(s)
}

func redactAIAccountGate(g *exitgate.GateResult) *exitgate.GateResult {
	if g == nil {
		return nil
	}
	copyGate := *g
	copyGate.Reason = redactAIAccountText(copyGate.Reason)
	copyGate.Probe.Error = redactAIAccountText(copyGate.Probe.Error)
	copyGate.Probe.EgressIP = ""
	copyGate.Probe.SecondaryIPs = nil
	return &copyGate
}

func redactAIAccountSteps(steps []aiAccountStep) []aiAccountStep {
	if len(steps) == 0 {
		return steps
	}
	out := make([]aiAccountStep, len(steps))
	copy(out, steps)
	for i := range out {
		out[i].Detail = redactAIAccountText(out[i].Detail)
	}
	return out
}

func newAIStep(id, label, status, detail string) aiAccountStep {
	return aiAccountStep{ID: id, Label: label, Status: status, Detail: detail}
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
	rt = redactAIAccountRuntime(rt)
	view.Runtime = &rt
	view.LastGate = redactAIAccountGate(s.profiles.getLastGate(p.ID))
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
			view.Reason = redactAIAccountText(view.LastGate.Reason)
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

func (s *Server) loadAIAccount(w http.ResponseWriter, r *http.Request) (env, store.Store, store.AIAccount, bool) {
	id := r.PathValue("id")
	if !store.ValidAIAccountID(id) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("无效的账号 ID：%q", id))
		return env{}, store.Store{}, store.AIAccount{}, false
	}
	e, err := openEnv()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return env{}, store.Store{}, store.AIAccount{}, false
	}
	st, err := e.loadStore()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return env{}, store.Store{}, store.AIAccount{}, false
	}
	a, _, ok := st.FindAIAccount(id)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("AI 账号不存在：%s", id))
		return env{}, store.Store{}, store.AIAccount{}, false
	}
	return e, st, a, true
}

func (s *Server) loadBoundAccount(w http.ResponseWriter, r *http.Request) (env, store.Store, store.AIAccount, store.BrowserProfile, bool) {
	e, st, a, ok := s.loadAIAccount(w, r)
	if !ok {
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

func (s *Server) evaluateAILaunchSteps(e env, st store.Store, a store.AIAccount, p store.BrowserProfile, forLaunch bool) (steps []aiAccountStep, blockedStatus int, blockedReason string) {
	byID := map[string]aiAccountStep{
		"environment":   newAIStep("environment", "运行环境", "", ""),
		"launch_method": newAIStep("launch_method", "启动方式", "", ""),
		"browser":       newAIStep("browser", "浏览器", "", ""),
		"core":          newAIStep("core", "代理核心", "", ""),
		"chain":         newAIStep("chain", "绑定链路", "", ""),
		"exit":          newAIStep("exit", "出口校验", "", ""),
		"process":       newAIStep("process", "浏览器进程", "", ""),
	}
	order := []string{"environment", "launch_method", "browser", "core", "chain", "exit", "process"}
	if !forLaunch {
		order = []string{"environment", "browser", "core", "chain", "exit", "process"}
	}
	finish := func(status int, reason string) ([]aiAccountStep, int, string) {
		out := make([]aiAccountStep, 0, len(order))
		for _, id := range order {
			step := byID[id]
			if step.Status == "" {
				step.Status = aiStepSkipped
				if step.Detail == "" {
					step.Detail = "尚未执行"
				}
			}
			out = append(out, step)
		}
		return out, status, reason
	}

	if strings.TrimSpace(a.ProfileID) == "" {
		byID["environment"] = newAIStep("environment", "运行环境", aiStepBlocked, "未绑定运行环境")
		return finish(http.StatusBadRequest, "账号未绑定运行环境")
	}
	if p.ID == "" {
		byID["environment"] = newAIStep("environment", "运行环境", aiStepBlocked, "绑定的环境不存在")
		return finish(http.StatusBadRequest, "账号绑定的环境不存在")
	}
	byID["environment"] = newAIStep("environment", "运行环境", aiStepOK, p.Name)

	if forLaunch {
		if a.LaunchMethod != store.AIAccountLaunchBrowser {
			detail := "该启动方式尚未完成独立代理与会话隔离验证，拒绝启动。可改用独立浏览器"
			byID["launch_method"] = newAIStep("launch_method", "启动方式", aiStepBlocked, detail)
			return finish(http.StatusConflict, detail)
		}
		byID["launch_method"] = newAIStep("launch_method", "启动方式", aiStepOK, "独立浏览器")
	}

	coreDownReason := "核心未运行，请先启动核心"
	if forLaunch {
		coreDownReason = "核心未运行，拒绝启动"
	}
	if !s.profiles.isCoreAlive(e) {
		byID["core"] = newAIStep("core", "代理核心", aiStepBlocked, "核心未运行")
		return finish(http.StatusBadRequest, coreDownReason)
	}
	byID["core"] = newAIStep("core", "代理核心", aiStepOK, "运行中")

	if _, _, err := st.ResolveProfileChainHops(p.ChainID); err != nil {
		byID["chain"] = newAIStep("chain", "绑定链路", aiStepBlocked, "环境绑定的链路无效")
		reason := "环境绑定的链路无效"
		if forLaunch {
			reason = "环境绑定的链路无效，拒绝启动"
		}
		return finish(http.StatusBadRequest, reason)
	}
	chainName := p.ChainID
	if _, ch, err := st.ResolveProfileChainHops(p.ChainID); err == nil && strings.TrimSpace(ch.Name) != "" {
		chainName = ch.Name
	}
	byID["chain"] = newAIStep("chain", "绑定链路", aiStepOK, chainName)

	if err := ensureProfilePortReady(e, st, p.Port); err != nil {
		byID["exit"] = newAIStep("exit", "出口校验", aiStepBlocked, "环境代理端口未就绪")
		return finish(http.StatusBadRequest, "环境代理端口未就绪")
	}
	if p.IsCircuitBroken() {
		byID["exit"] = newAIStep("exit", "出口校验", aiStepBlocked, "出口熔断已激活")
		reason := "出口熔断已激活，拒绝预检"
		if forLaunch {
			reason = "出口熔断已激活，拒绝启动"
		}
		return finish(http.StatusForbidden, reason)
	}

	byID["browser"] = newAIStep("browser", "浏览器", "", "")
	byID["exit"] = newAIStep("exit", "出口校验", "", "")
	byID["process"] = newAIStep("process", "浏览器进程", "", "")
	out := make([]aiAccountStep, 0, len(order))
	for _, id := range order {
		out = append(out, byID[id])
	}
	return out, 0, ""
}

func applyAIExitStep(steps []aiAccountStep, gate exitgate.GateResult) []aiAccountStep {
	for i := range steps {
		if steps[i].ID != "exit" {
			continue
		}
		if gate.Allowed {
			detail := "预检通过"
			if gate.Probe.Country != "" {
				detail = "预检通过 · " + gate.Probe.Country
			}
			steps[i] = newAIStep("exit", "出口校验", aiStepOK, detail)
		} else {
			reason := strings.TrimSpace(gate.Reason)
			if reason == "" {
				reason = "网络与出口预检未通过"
			}
			steps[i] = newAIStep("exit", "出口校验", aiStepBlocked, redactAIAccountText(reason))
		}
		return steps
	}
	return steps
}

func markAIProcessStep(steps []aiAccountStep, status, detail string) []aiAccountStep {
	for i := range steps {
		if steps[i].ID == "process" {
			steps[i] = newAIStep("process", "浏览器进程", status, detail)
			return steps
		}
	}
	return steps
}

func writeAIAccountLaunchResult(w http.ResponseWriter, status int, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	if errMsg, ok := payload["error"].(string); ok {
		payload["error"] = redactAIAccountText(errMsg)
	}
	if steps, ok := payload["steps"].([]aiAccountStep); ok {
		payload["steps"] = redactAIAccountSteps(steps)
	}
	writeJSON(w, status, payload)
}

func (s *Server) handleAIAccountPreflight(w http.ResponseWriter, r *http.Request) {
	e, st, a, ok := s.loadAIAccount(w, r)
	if !ok {
		return
	}
	var p store.BrowserProfile
	if strings.TrimSpace(a.ProfileID) != "" {
		p, _, _ = st.FindProfile(a.ProfileID)
	}
	steps, blockedStatus, blockedReason := s.evaluateAILaunchSteps(e, st, a, p, false)
	if blockedStatus != 0 {
		s.noteAIRun(e, st, a, p, store.AIRunKindPreflight, store.AIRunStatusBlocked, "网络预检未通过", blockedReason)
		writeAIAccountLaunchResult(w, blockedStatus, map[string]any{
			"error":      blockedReason,
			"account_id": a.ID,
			"profile_id": p.ID,
			"steps":      steps,
		})
		return
	}
	if _, err := browserlaunch.ResolveBrowser(p.Browser); err != nil {
		for i := range steps {
			if steps[i].ID == "browser" {
				steps[i] = newAIStep("browser", "浏览器", aiStepSkipped, "预检不启动浏览器")
			}
		}
	} else {
		for i := range steps {
			if steps[i].ID == "browser" {
				steps[i] = newAIStep("browser", "浏览器", aiStepOK, "已找到")
			}
		}
	}
	gate := exitgate.CheckAccountNetworkPath(r.Context(), p, s.profiles.probeOpts)
	s.profiles.setLastGate(p.ID, gate)
	steps = applyAIExitStep(steps, gate)
	steps = markAIProcessStep(steps, aiStepSkipped, "预检不启动浏览器")
	redacted := redactAIAccountGate(&gate)
	status, title := aiPreflightTitle(gate.Allowed)
	reason := "出口校验：通过"
	if !gate.Allowed {
		reason = strings.TrimSpace(gate.Reason)
		if reason == "" {
			reason = "网络与出口预检未通过"
		}
	} else if gate.Probe.Country != "" {
		reason = "出口校验：通过 · " + gate.Probe.Country
	}
	s.noteAIRun(e, st, a, p, store.AIRunKindPreflight, status, title, reason)
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id": a.ID,
		"profile_id": p.ID,
		"gate":       redacted,
		"steps":      redactAIAccountSteps(steps),
		"scope":      "network_path",
	})
}

func (s *Server) handleAIAccountLaunch(w http.ResponseWriter, r *http.Request) {
	e, st, a, ok := s.loadAIAccount(w, r)
	if !ok {
		return
	}
	var p store.BrowserProfile
	if strings.TrimSpace(a.ProfileID) != "" {
		p, _, _ = st.FindProfile(a.ProfileID)
	}
	steps, blockedStatus, blockedReason := s.evaluateAILaunchSteps(e, st, a, p, true)
	if blockedStatus != 0 {
		s.noteAIRun(e, st, a, p, store.AIRunKindBlockedLaunch, store.AIRunStatusBlocked, "已阻止启动", blockedReason)
		writeAIAccountLaunchResult(w, blockedStatus, map[string]any{
			"error":      blockedReason,
			"account_id": a.ID,
			"profile_id": p.ID,
			"steps":      steps,
		})
		return
	}
	if s.profiles.mgr.IsRunning(p.ID) {
		steps = applyAIExitStep(steps, exitgate.GateResult{Allowed: true})
		if last := s.profiles.getLastGate(p.ID); last != nil {
			steps = applyAIExitStep(steps, *last)
		} else {
			for i := range steps {
				if steps[i].ID == "exit" {
					steps[i] = newAIStep("exit", "出口校验", aiStepSkipped, "浏览器已在运行")
				}
			}
		}
		steps = markAIProcessStep(steps, aiStepBlocked, "该隔离浏览器已在运行中")
		s.noteAIRun(e, st, a, p, store.AIRunKindBlockedLaunch, store.AIRunStatusBlocked, "已阻止启动", browserlaunch.ErrAlreadyRunning.Error())
		writeAIAccountLaunchResult(w, http.StatusConflict, map[string]any{
			"error":      browserlaunch.ErrAlreadyRunning.Error(),
			"account_id": a.ID,
			"profile_id": p.ID,
			"steps":      steps,
		})
		return
	}

	if _, err := browserlaunch.ResolveBrowser(p.Browser); err != nil {
		for i := range steps {
			if steps[i].ID == "browser" {
				steps[i] = newAIStep("browser", "浏览器", aiStepBlocked, "未找到可用的独立浏览器")
			}
		}
	} else {
		for i := range steps {
			if steps[i].ID == "browser" {
				steps[i] = newAIStep("browser", "浏览器", aiStepOK, "已找到")
			}
		}
	}

	gate := exitgate.CheckAccountNetworkPath(r.Context(), p, s.profiles.probeOpts)
	s.profiles.setLastGate(p.ID, gate)
	steps = applyAIExitStep(steps, gate)
	if !gate.Allowed {
		reason := strings.TrimSpace(gate.Reason)
		if reason == "" {
			reason = "网络与出口预检未通过，拒绝启动"
		}
		steps = markAIProcessStep(steps, aiStepSkipped, "尚未启动")
		s.noteAIRun(e, st, a, p, store.AIRunKindBlockedLaunch, store.AIRunStatusBlocked, "已阻止启动", reason)
		writeAIAccountLaunchResult(w, http.StatusForbidden, map[string]any{
			"error":      redactAIAccountText(reason),
			"gate":       redactAIAccountGate(&gate),
			"account_id": a.ID,
			"profile_id": p.ID,
			"steps":      redactAIAccountSteps(steps),
			"scope":      "network_path",
		})
		return
	}

	if _, err := browserlaunch.ResolveBrowser(p.Browser); err != nil {
		for i := range steps {
			if steps[i].ID == "browser" {
				steps[i] = newAIStep("browser", "浏览器", aiStepBlocked, "未找到可用的独立浏览器")
			}
		}
		steps = markAIProcessStep(steps, aiStepSkipped, "尚未启动")
		s.noteAIRun(e, st, a, p, store.AIRunKindBlockedLaunch, store.AIRunStatusBlocked, "已阻止启动", "未找到可用的独立浏览器")
		writeAIAccountLaunchResult(w, http.StatusBadRequest, map[string]any{
			"error":      "未找到可用的独立浏览器",
			"account_id": a.ID,
			"profile_id": p.ID,
			"steps":      steps,
			"scope":      "network_path",
		})
		return
	}

	browserDir := paths.ProfileBrowserDir(e.stateRoot, p.ID)
	rt, err := s.profiles.mgr.Launch(p, browserDir)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, browserlaunch.ErrAlreadyRunning) {
			status = http.StatusConflict
		}
		steps = markAIProcessStep(steps, aiStepBlocked, "浏览器未能启动")
		s.noteAIRun(e, st, a, p, store.AIRunKindBlockedLaunch, store.AIRunStatusBlocked, "已阻止启动", "浏览器未能启动")
		writeAIAccountLaunchResult(w, status, map[string]any{
			"error":      "浏览器未能启动",
			"account_id": a.ID,
			"profile_id": p.ID,
			"steps":      steps,
			"scope":      "network_path",
		})
		return
	}
	s.profiles.supervisorChanged("")
	rt = redactAIAccountRuntime(rt)
	steps = markAIProcessStep(steps, aiStepOK, "已启动")
	s.noteAIRun(e, st, a, p, store.AIRunKindStart, store.AIRunStatusOK, "已打开独立浏览器", "独立浏览器已启动")
	writeJSON(w, http.StatusOK, map[string]any{
		"account_id": a.ID,
		"profile_id": p.ID,
		"runtime":    rt,
		"gate":       redactAIAccountGate(&gate),
		"steps":      redactAIAccountSteps(steps),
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
	rt = redactAIAccountRuntime(rt)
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
