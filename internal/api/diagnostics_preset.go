package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Yang1999222/proxyctl/internal/core"
	"github.com/Yang1999222/proxyctl/internal/store"
)

type diagPresetMeta struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type diagPresetStep struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

var diagnosticPresets = []diagPresetMeta{
	{
		ID:          "site_unreachable",
		Title:       "站点打不开",
		Description: "检查核心、链路、延迟与经代理访问公网（对标 Workbench 症状排障）",
	},
	{
		ID:          "ip_drift",
		Title:       "出口 IP 异常",
		Description: "对比当前出口与诊断页绑定的 IPv4",
	},
	{
		ID:          "stale_tunnel",
		Title:       "换节点后仍像旧线路",
		Description: "查看活动连接数，提示热重载后清空连接开关",
	},
}

func (s *Server) handleDiagnosticsPresetsList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"presets": diagnosticPresets})
}

func (s *Server) handleDiagnosticsPresetRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var meta *diagPresetMeta
	for i := range diagnosticPresets {
		if diagnosticPresets[i].ID == id {
			meta = &diagnosticPresets[i]
			break
		}
	}
	if meta == nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("未知预设：%s", id))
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
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	steps, summary := runDiagnosticPreset(ctx, e, st, id)
	writeJSON(w, http.StatusOK, map[string]any{
		"preset":  meta,
		"steps":   steps,
		"summary": summary,
	})
}

func runDiagnosticPreset(ctx context.Context, e env, st store.Store, id string) ([]diagPresetStep, string) {
	ctrl := core.NewController(e.sock)
	cst := core.Inspect(e.pid, ctrl)
	switch id {
	case "site_unreachable":
		return presetSiteUnreachable(ctx, ctrl, cst, st)
	case "ip_drift":
		return presetIPDrift(ctx, st, cst)
	case "stale_tunnel":
		return presetStaleTunnel(ctx, ctrl, cst, st)
	default:
		return nil, "未实现"
	}
}

func presetSiteUnreachable(ctx context.Context, ctrl core.Controller, cst core.Status, st store.Store) ([]diagPresetStep, string) {
	var steps []diagPresetStep
	step := func(sid, title string, ok bool, detail string) {
		steps = append(steps, diagPresetStep{ID: sid, Title: title, OK: ok, Detail: detail})
	}
	step("core", "Mihomo 控制面", cst.ControllerAlive, cst.Message)
	if len(st.RouteHops) == 0 {
		step("route", "出口链路", false, "route_hops 为空（将 MATCH,REJECT）")
		return steps, "请先选择节点或激活命名链路并 apply"
	}
	step("route", "出口链路", true, fmt.Sprintf("%d 跳，selected=%s", len(st.RouteHops), st.Selected))
	if !cst.ControllerAlive {
		return steps, "核心未运行，无法测延迟与抓取"
	}
	res, err := core.API(ctx, ctrl, http.MethodGet, exitDelayPath(st), nil)
	if err != nil {
		step("delay", "出口延迟", false, err.Error())
	} else {
		defer res.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		raw := strings.TrimSpace(string(body))
		ok := res.StatusCode >= 200 && res.StatusCode < 400
		if ms, ok2 := parseMihomoDelay(raw); ok2 {
			step("delay", "出口延迟", ok, fmt.Sprintf("%d ms", ms))
		} else {
			step("delay", "出口延迟", ok, raw)
		}
	}
	code, fetchBody, err := fetchViaSOCKS(ctx, st.ProxyURLH(), "https://www.gstatic.com/generate_204")
	if err != nil {
		step("fetch_204", "经代理访问 generate_204", false, err.Error())
	} else {
		step("fetch_204", "经代理访问 generate_204", code == 204 || (code >= 200 && code < 400), fmt.Sprintf("HTTP %d", code))
		_ = fetchBody
	}
	allOK := true
	for _, s := range steps {
		if !s.OK {
			allOK = false
			break
		}
	}
	if allOK {
		return steps, "链路与会话检测通过；若仍有个别站点失败，可能是规则/DNS 或目标站封锁（P2 规则未实现）"
	}
	return steps, "存在失败项，请根据步骤修复后重试"
}

func presetIPDrift(ctx context.Context, st store.Store, cst core.Status) ([]diagPresetStep, string) {
	var steps []diagPresetStep
	step := func(sid, title string, ok bool, detail string) {
		steps = append(steps, diagPresetStep{ID: sid, Title: title, OK: ok, Detail: detail})
	}
	if !st.Diagnostics.StaticIP || st.Diagnostics.BoundIPv4 == "" {
		step("binding", "静态 IP 绑定", false, "未开启静态 IP 或未填写 bound_ipv4")
		return steps, "在诊断页开启静态 IP 并填写期望出口"
	}
	step("binding", "静态 IP 绑定", true, st.Diagnostics.BoundIPv4)
	if !cst.ControllerAlive || len(st.RouteHops) == 0 {
		step("egress", "当前出口", false, "核心未运行或无链路")
		return steps, "先 start 并配置链路"
	}
	code, body, err := fetchViaSOCKS(ctx, st.ProxyURLH(), "https://api.ipify.org?format=json")
	if err != nil {
		step("egress", "当前出口", false, err.Error())
		return steps, "无法经代理获取出口 IP"
	}
	ip := parseEgressIP(strings.TrimSpace(string(body)))
	if ip == "" {
		step("egress", "当前出口", false, fmt.Sprintf("HTTP %d，无法解析 IP", code))
		return steps, "出口检测失败"
	}
	warn := store.IPRuleWarning(st.Diagnostics, ip)
	ok := warn == ""
	step("egress", "当前出口", ok, ip)
	if warn != "" {
		step("compare", "与绑定对比", false, warn)
		return steps, "出口与绑定不一致，检查是否切错节点或住宅 IP 轮转"
	}
	step("compare", "与绑定对比", true, "一致")
	return steps, "出口 IP 与绑定一致"
}

func presetStaleTunnel(ctx context.Context, ctrl core.Controller, cst core.Status, st store.Store) ([]diagPresetStep, string) {
	var steps []diagPresetStep
	step := func(sid, title string, ok bool, detail string) {
		steps = append(steps, diagPresetStep{ID: sid, Title: title, OK: ok, Detail: detail})
	}
	flush := st.Diagnostics.FlushConnectionsAfterReload
	step("pref", "热重载后清空连接", flush, fmt.Sprintf("flush_connections_after_reload=%v", flush))
	if !cst.ControllerAlive {
		step("connections", "活动连接", false, "核心未运行")
		return steps, "启动核心后，若刚换链路易残留旧隧道，请开启清空连接并 apply"
	}
	snap, err := core.FetchConnections(ctx, ctrl)
	if err != nil {
		step("connections", "活动连接", false, err.Error())
		return steps, err.Error()
	}
	n := len(snap.Connections)
	step("connections", "活动连接", n == 0, fmt.Sprintf("%d 条", n))
	if n > 0 && !flush {
		return steps, fmt.Sprintf("仍有 %d 条旧连接；建议在诊断页开启「热重载后关闭活动连接」后重新 apply", n)
	}
	if n > 0 {
		return steps, "已开启清空连接，请 apply 触发热重载以断开旧隧道"
	}
	return steps, "无残留活动连接"
}