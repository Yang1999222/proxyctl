import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { ProgressBar, StatusBadge } from "../components/StatusBadge";
import {
  api,
  diagnosticsFromUI,
  directDomainsToText,
  dnsLabel,
  type DelayResult,
  type DiagnosticsPrefs,
  type Status,
} from "../api";
import { useAdvanced } from "../lib/advanced";
import { buildDiagnosticSummary, redactDiagnosticText } from "../lib/diagnosticSummary";
import { formatDelayLabel } from "../lib/format";

const SYMPTOM_CHIPS = [
  { id: "checkout", title: "结账失败", static: true },
  { id: "site_unreachable", title: "站点不可达", preset: true },
  { id: "ip_drift", title: "IP 漂移", preset: true },
  { id: "stale_tunnel", title: "隧道陈旧/慢", preset: true },
] as const;

const DNS_OPTIONS = ["系统默认", "1.1.1.1 (Cloudflare)", "8.8.8.8 (Google)", "关闭 (P0)"];
const LS = "proxyctl-ui-diagnostics";
const STEP_IDS = ["core", "port", "egress", "dns"] as const;
const CHECK_URL = "https://api.ipify.org?format=json";

type StepId = (typeof STEP_IDS)[number];
type StepState = "idle" | "busy" | "ok" | "fail" | "stopped";
type RecoveryTo = "/overview" | "/routes" | "/rules-dns";

type CheckStep = {
  id: StepId;
  title: string;
  state: StepState;
  detail: string;
  recoveries: { to: RecoveryTo; label: string }[];
};

const IDLE_STEPS: CheckStep[] = [
  { id: "core", title: "本机 Mihomo 核心状态", state: "idle", detail: "尚未检查", recoveries: [] },
  { id: "port", title: "本地代理端口与连通性", state: "idle", detail: "尚未检查", recoveries: [] },
  { id: "egress", title: "当前出口链路验证", state: "idle", detail: "尚未检查", recoveries: [] },
  { id: "dns", title: "DNS 解析与防泄漏检查", state: "idle", detail: "尚未检查", recoveries: [] },
];

function stepBadge(state: StepState): { tone: "ok" | "fail" | "busy" | "idle"; label: string } {
  if (state === "ok") return { tone: "ok", label: "通过" };
  if (state === "fail") return { tone: "fail", label: "失败" };
  if (state === "busy") return { tone: "busy", label: "检查中" };
  if (state === "stopped") return { tone: "idle", label: "已停止" };
  return { tone: "idle", label: "未检查" };
}

function errText(e: unknown): string {
  return redactDiagnosticText(e instanceof Error ? e.message : String(e));
}

function isAbortError(e: unknown): boolean {
  return (e instanceof DOMException || e instanceof Error) && e.name === "AbortError";
}

function dnsStepLabel(policy?: string): string {
  switch (policy ?? "off") {
    case "system":
      return "系统默认";
    case "cloudflare":
      return "Cloudflare";
    case "google":
      return "Google";
    default:
      return "关闭";
  }
}

type Saved = {
  staticIp: boolean;
  boundIp: string;
  dns: string;
  flushAfterReload: boolean;
  directDomains: string;
  tunEnabled: boolean;
  tunStack: string;
  tunNoAutoRoute: boolean;
  systemProxyHint: boolean;
};

function loadSaved(): Saved {
  try {
    const raw = localStorage.getItem(LS);
    if (!raw) {
      return {
        staticIp: true,
        boundIp: "",
        dns: "关闭 (P0)",
        flushAfterReload: false,
        directDomains: "",
        tunEnabled: false,
        tunStack: "system",
        tunNoAutoRoute: false,
        systemProxyHint: false,
      };
    }
    return {
      staticIp: true,
      boundIp: "",
      dns: "关闭 (P0)",
      flushAfterReload: false,
      directDomains: "",
      ...JSON.parse(raw),
    };
  } catch {
    return {
      staticIp: true,
      boundIp: "",
      dns: "关闭 (P0)",
      flushAfterReload: false,
      directDomains: "",
      tunEnabled: false,
      tunStack: "system",
      tunNoAutoRoute: false,
      systemProxyHint: false,
    };
  }
}

export function DiagnosticsPage() {
  const { enabled: advanced, loaded: advancedLoaded, setEnabled: setAdvanced } = useAdvanced();
  const [advancedErr, setAdvancedErr] = useState("");
  const [staticIp, setStaticIp] = useState(true);
  const [boundIp, setBoundIp] = useState("");
  const [dns, setDns] = useState("关闭 (P0)");
  const [flushAfterReload, setFlushAfterReload] = useState(false);
  const [directDomains, setDirectDomains] = useState("");
  const [tunEnabled, setTunEnabled] = useState(false);
  const [tunStack, setTunStack] = useState("system");
  const [tunNoAutoRoute, setTunNoAutoRoute] = useState(false);
  const [systemProxyHint, setSystemProxyHint] = useState(false);
  const [unlockProbeEnabled, setUnlockProbeEnabled] = useState(false);
  const [diagExtras, setDiagExtras] = useState<{
    routeDomains?: string[];
    rulePresets?: DiagnosticsPrefs["rule_presets"];
    ruleMode?: string;
    unlockProbeTargets?: DiagnosticsPrefs["unlock_probe_targets"];
  }>({});
  const [tunCap, setTunCap] = useState("");
  const [busy, setBusy] = useState(false);
  const [hint, setHint] = useState("");
  const [syncHint, setSyncHint] = useState("");
  const [presets, setPresets] = useState<
    { id: string; title: string; description: string }[]
  >([]);
  const [presetRun, setPresetRun] = useState<{
    title: string;
    steps: { title: string; ok: boolean; detail: string }[];
    summary: string;
  } | null>(null);
  const [presetBusy, setPresetBusy] = useState(false);
  const [activeSymptom, setActiveSymptom] = useState<string>("");
  const [applyBusy, setApplyBusy] = useState(false);
  const [lastReloadMs, setLastReloadMs] = useState<number | null>(null);
  const [steps, setSteps] = useState<CheckStep[]>(IDLE_STEPS);
  const [stepBusy, setStepBusy] = useState(false);
  const [copyHint, setCopyHint] = useState("");
  const ready = useRef(false);
  const abortRef = useRef<AbortController | null>(null);
  const runGen = useRef(0);
  const lastStatus = useRef<Status | null>(null);
  const lastCheck = useRef<DelayResult | null>(null);

  useEffect(() => {
    void api.diagnosticPresets().then((r) => setPresets(r.presets)).catch(() => {});
    void api.tunCapabilities().then((c) => setTunCap(c.notes ?? "")).catch(() => {});
  }, []);

  useEffect(() => {
    return () => {
      runGen.current += 1;
      abortRef.current?.abort();
    };
  }, []);

  useEffect(() => {
    void (async () => {
      try {
        const d = await api.diagnostics();
        setStaticIp(d.static_ip);
        setBoundIp(d.bound_ipv4 ?? "");
        setDns(dnsLabel(d.dns_policy));
        setFlushAfterReload(!!d.flush_connections_after_reload);
        setDirectDomains(directDomainsToText(d.direct_domains));
        setTunEnabled(!!d.tun_enabled);
        setTunStack(d.tun_stack ?? "system");
        setTunNoAutoRoute(!!d.tun_disable_auto_route);
        setSystemProxyHint(!!d.system_proxy_hint);
        setUnlockProbeEnabled(!!d.unlock_probe_enabled);
        setDiagExtras({
          routeDomains: d.route_domains,
          rulePresets: d.rule_presets,
          ruleMode: d.rule_mode,
          unlockProbeTargets: d.unlock_probe_targets,
        });
        setSyncHint("已与 store 同步");
      } catch {
        const s = loadSaved();
        setStaticIp(s.staticIp);
        setBoundIp(s.boundIp);
        setDns(s.dns);
        setFlushAfterReload(s.flushAfterReload);
        setDirectDomains(s.directDomains);
        setTunEnabled(s.tunEnabled);
        setTunStack(s.tunStack);
        setTunNoAutoRoute(s.tunNoAutoRoute);
        setSystemProxyHint(s.systemProxyHint);
        setUnlockProbeEnabled(false);
        setSyncHint("使用本地缓存（store 未就绪）");
      } finally {
        ready.current = true;
      }
    })();
  }, []);

  useEffect(() => {
    if (!ready.current) return;
    const payload: Saved = {
      staticIp,
      boundIp,
      dns,
      flushAfterReload,
      directDomains,
      tunEnabled,
      tunStack,
      tunNoAutoRoute,
      systemProxyHint,
    };
    localStorage.setItem(LS, JSON.stringify(payload));
    const t = setTimeout(() => {
      void api
        .saveDiagnostics(
          diagnosticsFromUI(staticIp, boundIp, dns, flushAfterReload, directDomains, {
            enabled: tunEnabled,
            stack: tunStack,
            disableAutoRoute: tunNoAutoRoute,
            systemProxyHint,
            unlockProbeEnabled,
            unlockProbeTargets: diagExtras.unlockProbeTargets,
            routeDomains: diagExtras.routeDomains,
            rulePresets: diagExtras.rulePresets,
            ruleMode: diagExtras.ruleMode,
          }),
        )
        .catch(() => {
          setSyncHint("保存到 store 失败，仅本地缓存");
        });
    }, 400);
    return () => clearTimeout(t);
  }, [
    staticIp,
    boundIp,
    dns,
    flushAfterReload,
    directDomains,
    tunEnabled,
    tunStack,
    tunNoAutoRoute,
    systemProxyHint,
    unlockProbeEnabled,
    diagExtras,
  ]);

  async function fillFromEgress() {
    setBusy(true);
    setHint("");
    try {
      const r = await api.check(CHECK_URL);
      if (r.egress_ip) {
        setBoundIp(r.egress_ip);
        setHint(
          r.ip_rule_warning
            ? `已填写；${r.ip_rule_warning}`
            : "已从当前链路出口填写",
        );
      } else if (r.fetch_error) {
        setHint(redactDiagnosticText(String(r.fetch_error)));
      } else {
        setHint("未获取到 IP（核心未运行或未配置链路）");
      }
    } catch (e) {
      setHint(errText(e));
    } finally {
      setBusy(false);
    }
  }

  async function fastApply() {
    setApplyBusy(true);
    const t0 = performance.now();
    try {
      await api.apply();
      setLastReloadMs(Math.round(performance.now() - t0));
    } finally {
      setApplyBusy(false);
    }
  }

  function patchStep(id: StepId, next: Partial<CheckStep>) {
    setSteps((prev) => prev.map((s) => (s.id === id ? { ...s, ...next } : s)));
  }

  function beginRun(): { signal: AbortSignal; gen: number } {
    const gen = ++runGen.current;
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    setStepBusy(true);
    setCopyHint("");
    return { signal: ac.signal, gen };
  }

  function stillCurrent(gen: number): boolean {
    return gen === runGen.current;
  }

  function finishRun(gen: number) {
    if (!stillCurrent(gen)) return;
    setStepBusy(false);
    if (abortRef.current?.signal.aborted) abortRef.current = null;
  }

  function stopChecks() {
    abortRef.current?.abort();
    abortRef.current = null;
    runGen.current += 1;
    setStepBusy(false);
    setSteps((prev) =>
      prev.map((s) =>
        s.state === "busy"
          ? { ...s, state: "stopped", detail: "检查已停止。", recoveries: [] }
          : s,
      ),
    );
  }

  async function runCoreStep(signal: AbortSignal, gen: number): Promise<Status | null> {
    patchStep("core", { state: "busy", detail: "正在读取核心状态…", recoveries: [] });
    try {
      const status = await api.status(signal);
      if (!stillCurrent(gen)) return null;
      lastStatus.current = status;
      const coreOk = !!status.core.controller_alive;
      patchStep("core", {
        state: coreOk ? "ok" : "fail",
        detail: redactDiagnosticText(
          coreOk
            ? status.core.message || "核心运行中"
            : status.core.message || "核心未运行。请先在概览启动核心。",
        ),
        recoveries: coreOk ? [] : [{ to: "/overview", label: "前往概览" }],
      });
      return status;
    } catch (e) {
      if (isAbortError(e) || !stillCurrent(gen)) return null;
      lastStatus.current = null;
      patchStep("core", {
        state: "fail",
        detail: errText(e),
        recoveries: [{ to: "/overview", label: "前往概览" }],
      });
      return null;
    }
  }

  async function runPortStep(signal: AbortSignal, gen: number, statusHint?: Status | null) {
    patchStep("port", { state: "busy", detail: "正在核对混合端口…", recoveries: [] });
    let status = statusHint ?? lastStatus.current;
    if (!status) {
      try {
        status = await api.status(signal);
        if (!stillCurrent(gen)) return;
        lastStatus.current = status;
      } catch (e) {
        if (!stillCurrent(gen) || isAbortError(e)) return;
        patchStep("port", {
          state: "fail",
          detail: errText(e),
          recoveries: [{ to: "/overview", label: "前往概览" }],
        });
        return;
      }
    }
    const coreOk = !!status.core.controller_alive;
    const port = status.port ?? 0;
    const portOk = coreOk && port > 0;
    patchStep("port", {
      state: portOk ? "ok" : "fail",
      detail: !coreOk
        ? "核心未运行，本机 mixed 端口未监听。"
        : port > 0
          ? "本机 mixed 端口已配置。"
          : "尚未分配 mixed 端口。",
      recoveries: portOk ? [] : [{ to: "/overview", label: "前往概览" }],
    });
  }

  async function runEgressStep(signal: AbortSignal, gen: number, statusHint?: Status | null) {
    patchStep("egress", { state: "busy", detail: "正在经当前链路检测出口…", recoveries: [] });
    const status = statusHint ?? lastStatus.current;
    const coreOk = !!status?.core.controller_alive;
    if (!coreOk) {
      lastCheck.current = null;
      patchStep("egress", {
        state: "fail",
        detail: "核心未运行，无法检测出口。",
        recoveries: [
          { to: "/overview", label: "前往概览" },
          { to: "/routes", label: "前往链路" },
        ],
      });
      return;
    }
    try {
      const check = await api.check(CHECK_URL, signal);
      if (!stillCurrent(gen)) return;
      lastCheck.current = check;
      const delay = formatDelayLabel(check);
      const egressOk = check.ok !== false && !check.fetch_error && !check.error;
      patchStep("egress", {
        state: egressOk ? "ok" : "fail",
        detail: redactDiagnosticText(
          egressOk
            ? `出口可达${delay !== "未测速" ? ` · ${delay}` : ""}`
            : check.fetch_error || check.error || "出口检测未通过。请检查当前链路。",
        ),
        recoveries: egressOk ? [] : [{ to: "/routes", label: "前往链路" }],
      });
    } catch (e) {
      if (!stillCurrent(gen) || isAbortError(e)) return;
      lastCheck.current = null;
      patchStep("egress", {
        state: "fail",
        detail: errText(e),
        recoveries: [
          { to: "/routes", label: "前往链路" },
          { to: "/overview", label: "前往概览" },
        ],
      });
    }
  }

  async function runDnsStep(signal: AbortSignal, gen: number, statusHint?: Status | null) {
    patchStep("dns", { state: "busy", detail: "正在读取 DNS 偏好…", recoveries: [] });
    const status = statusHint ?? lastStatus.current;
    const coreOk = !!status?.core.controller_alive;
    try {
      const diag = await api.diagnostics(signal);
      if (!stillCurrent(gen)) return;
      let check = lastCheck.current;
      if (coreOk && !check) {
        try {
          check = await api.check(CHECK_URL, signal);
          if (!stillCurrent(gen)) return;
          lastCheck.current = check;
        } catch (e) {
          if (!stillCurrent(gen) || isAbortError(e)) return;
          check = null;
        }
      }
      const policy = dnsStepLabel(diag.dns_policy);
      const resolved = !!check && check.ok !== false && !check.fetch_error;
      const dnsOk = !!diag && (!coreOk ? false : resolved || (check != null && check.ok !== false && !check.error));
      patchStep("dns", {
        state: dnsOk ? "ok" : "fail",
        detail: !coreOk
          ? `已读取偏好「${policy}」，但核心未运行，未能完成解析检查。`
          : dnsOk
            ? `当前档位「${policy}」；经链路主机名探测已完成。`
            : `当前档位「${policy}」。出口探测未完成，DNS 解析未能确认。`,
        recoveries: dnsOk
          ? []
          : [
              { to: "/rules-dns", label: "前往规则与 DNS" },
              ...(!coreOk
                ? [{ to: "/overview" as const, label: "前往概览" }]
                : [{ to: "/routes" as const, label: "前往链路" }]),
            ],
      });
    } catch (e) {
      if (!stillCurrent(gen) || isAbortError(e)) return;
      patchStep("dns", {
        state: "fail",
        detail: errText(e),
        recoveries: [{ to: "/rules-dns", label: "前往规则与 DNS" }],
      });
    }
  }

  async function runStepCheck() {
    const { signal, gen } = beginRun();
    setSteps(IDLE_STEPS.map((s) => ({ ...s, state: "busy", detail: "检查中…" })));
    lastStatus.current = null;
    lastCheck.current = null;

    const status = await runCoreStep(signal, gen);
    if (!stillCurrent(gen) || signal.aborted) return;

    await runPortStep(signal, gen, status);
    if (!stillCurrent(gen) || signal.aborted) return;

    await runEgressStep(signal, gen, status);
    if (!stillCurrent(gen) || signal.aborted) return;

    await runDnsStep(signal, gen, status);
    if (!stillCurrent(gen) || signal.aborted) return;
    finishRun(gen);
  }

  async function retryStep(id: StepId) {
    if (stepBusy) return;
    const { signal, gen } = beginRun();
    try {
      if (id === "core") await runCoreStep(signal, gen);
      else if (id === "port") await runPortStep(signal, gen);
      else if (id === "egress") await runEgressStep(signal, gen);
      else await runDnsStep(signal, gen);
    } finally {
      finishRun(gen);
    }
  }

  async function copySummary() {
    const text = buildDiagnosticSummary(steps);
    try {
      await navigator.clipboard.writeText(text);
      setCopyHint("已复制诊断摘要");
    } catch {
      setCopyHint("复制失败，请检查剪贴板权限");
    }
  }

  function runSymptom(chip: (typeof SYMPTOM_CHIPS)[number]) {
    setActiveSymptom(chip.id);
    if (chip.id === "checkout") {
      setPresetRun({
        title: "结账失败 / checkout",
        steps: [
          {
            title: "规则与住宅出口",
            ok: true,
            detail: "占位：检查 route_domains 预设与活跃住宅槽（P5.2 一键修复）",
          },
        ],
        summary: "静态症状芯片；完整排障待 benchmark + 规则片 API。",
      });
      return;
    }
    if (!("preset" in chip) || !chip.preset) return;
    const p = presets.find((x) => x.id === chip.id);
    if (!p) return;
    setPresetBusy(true);
    setPresetRun(null);
    void api
      .runDiagnosticPreset(chip.id)
      .then((r) =>
        setPresetRun({
          title: r.preset.title,
          steps: r.steps.map((s) => ({ ...s, detail: redactDiagnosticText(s.detail) })),
          summary: redactDiagnosticText(r.summary),
        }),
      )
      .catch((e) =>
        setPresetRun({
          title: p.title,
          steps: [],
          summary: errText(e),
        }),
      )
      .finally(() => setPresetBusy(false));
  }

  const stepDone = steps.filter((s) => s.state === "ok" || s.state === "fail").length;

  const startStopButton = (
    <button
      type="button"
      className={
        stepBusy
          ? "rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
          : "rounded-lg bg-secondary px-4 py-2 font-label-md text-label-md text-on-secondary"
      }
      onClick={() => (stepBusy ? stopChecks() : void runStepCheck())}
    >
      {stepBusy ? "停止检查" : "开始诊断"}
    </button>
  );

  return (
    <div>
      <StitchLayout
        icon="stethoscope"
        title="诊断"
        subtitle="检查核心、端口、出口与 DNS；下方可做症状排查并调整诊断偏好。"
        actions={
          <>
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() => void copySummary()}
            >
              复制诊断摘要
            </button>
            {startStopButton}
          </>
        }
      />
      {syncHint && <p className="-mt-4 mb-6 font-body-sm text-body-sm text-outline">{syncHint}</p>}
      {copyHint && <p className="-mt-4 mb-6 font-body-sm text-body-sm text-outline">{copyHint}</p>}

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="font-headline-sm text-headline-sm">分步检查</h2>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              依次核对核心、本机端口、当前出口与 DNS。失败项可单项重试；无链路时出站保持 REJECT。
            </p>
          </div>
        </div>
        <ProgressBar value={stepDone} max={4} label={stepBusy ? "检查进度" : "完成步骤"} />
        <ul className="space-y-3">
          {steps.map((step) => {
            const badge = stepBadge(step.state);
            const canRetry = !stepBusy && (step.state === "fail" || step.state === "stopped");
            return (
              <li
                key={step.id}
                className="rounded-lg border border-outline-variant bg-surface px-4 py-3"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="font-body-md text-body-md font-medium">{step.title}</p>
                  <StatusBadge tone={badge.tone} label={badge.label} />
                </div>
                <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
                  {redactDiagnosticText(step.detail)}
                </p>
                {(step.state === "fail" || canRetry) && (
                  <div className="mt-2 flex flex-wrap gap-2">
                    {step.state === "fail" &&
                      step.recoveries.map((r) => (
                        <Link
                          key={`${step.id}-${r.to}`}
                          to={r.to}
                          className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
                        >
                          {r.label}
                        </Link>
                      ))}
                    {canRetry && (
                      <button
                        type="button"
                        className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
                        onClick={() => void retryStep(step.id)}
                      >
                        重试此项
                      </button>
                    )}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      </section>

      <section className="mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface px-4 py-3">
        <div>
          <p className="font-body-md font-medium">极速刷新</p>
          <p className="font-body-sm text-body-sm text-on-surface-variant">
            {lastReloadMs != null
              ? `上次 reload ~${(lastReloadMs / 1000).toFixed(1)}s（全量 apply）`
              : "变更诊断项后 apply 生效；P5.3 目标 ~0.3s 规则片"}
          </p>
        </div>
        <button
          type="button"
          disabled={applyBusy}
          className="rounded-lg bg-secondary px-4 py-2 font-label-md text-label-md text-on-secondary disabled:opacity-40"
          onClick={() => void fastApply()}
        >
          {applyBusy ? "刷新中…" : "应用并刷新"}
        </button>
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-2 font-headline-sm text-headline-sm">症状排查</h2>
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          预设步骤串联 /api/check 与同 store 诊断项（Workbench 症状驱动思路）。
        </p>
        <div className="flex flex-wrap gap-2">
          {SYMPTOM_CHIPS.map((chip) => (
            <button
              key={chip.id}
              type="button"
              disabled={presetBusy}
              title={chip.id === "checkout" ? "静态占位" : undefined}
              className={[
                "rounded-lg border px-3 py-1.5 font-label-md text-label-md disabled:opacity-40",
                activeSymptom === chip.id
                  ? "border-secondary bg-secondary-container text-secondary"
                  : "border-outline-variant hover:bg-surface-container-high",
              ].join(" ")}
              onClick={() => runSymptom(chip)}
            >
              {chip.title}
            </button>
          ))}
        </div>
        {presetRun && (
          <div className="mt-4 rounded-lg border border-dashed border-outline-variant bg-surface-container p-4">
            <p className="mb-2 font-body-md text-body-md font-medium">{presetRun.title}</p>
            <ul className="mb-2 space-y-1 font-body-sm text-body-sm">
              {presetRun.steps.map((s, i) => (
                <li key={i} className={s.ok ? "text-accent" : "text-danger"}>
                  {s.ok ? "✓" : "✗"} {s.title}：{s.detail}
                </li>
              ))}
            </ul>
            <p className="font-body-sm text-body-sm text-on-surface-variant">{presetRun.summary}</p>
          </div>
        )}
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-1 font-headline-sm text-headline-sm">IP 变化规则</h2>
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          中国大陆出口禁止放行；静态 IP 和不限地区也必须确认出口国家。
        </p>
        <label className="flex cursor-pointer items-center justify-between gap-4 border-b border-outline-variant py-4">
          <div>
            <p className="font-body-md text-body-md font-medium">静态 IP</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              绑定当前最终出口节点；同一节点的 IPv4 变化时暂停外网
            </p>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={staticIp}
            className={[
              "relative h-7 w-12 shrink-0 rounded-full transition-colors",
              staticIp ? "bg-secondary" : "bg-surface-container-highest",
            ].join(" ")}
            onClick={() => setStaticIp((v) => !v)}
          >
            <span
              className={[
                "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                staticIp ? "left-6" : "left-1",
              ].join(" ")}
            />
          </button>
        </label>
        <label className="mt-4 block font-label-md text-label-md text-on-surface-variant">
          绑定的 IPv4 地址
          <input
            value={boundIp}
            onChange={(e) => setBoundIp(e.target.value)}
            placeholder="例如 203.0.113.10"
            className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-mono-md text-mono-md outline-none focus:border-secondary"
          />
        </label>
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <button
            type="button"
            disabled={busy}
            className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-40"
            onClick={() => void fillFromEgress()}
          >
            {busy ? "检测中…" : "用检测结果填写"}
          </button>
          {hint && <span className="font-body-sm text-body-sm text-on-surface-variant">{hint}</span>}
        </div>
        <p className="mt-4 border-t border-outline-variant pt-4 font-body-sm text-body-sm text-on-surface-variant">
          出口规则按最终出口节点保存，切换节点时自动恢复。范围依据 IP 数据库的近似定位，后台约每 30 秒采样，不能代替代理自身的分流约束。
        </p>
      </section>

      {advanced && (
        <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
          <h2 className="mb-1 font-headline-sm text-headline-sm">直连域名白名单（P2.2）</h2>
          <p className="mb-3 font-body-sm text-body-sm text-on-surface-variant">
            每行或逗号分隔；编译为 DOMAIN-SUFFIX → DIRECT，其余仍 MATCH,ROUTE。禁止写 * 全网放行。
          </p>
          <textarea
            className="min-h-[88px] w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-mono-sm text-mono-sm outline-none focus:border-secondary"
            value={directDomains}
            onChange={(e) => setDirectDomains(e.target.value)}
            placeholder={"cn.example\n*.local"}
          />
        </section>
      )}

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-1 font-headline-sm text-headline-sm">{advanced ? "TUN / 系统代理（P3.2）" : "系统代理"}</h2>
        {advanced && (
          <>
            <p className="mb-3 font-body-sm text-body-sm text-on-surface-variant">
              编译 Mihomo <code className="font-mono-sm">tun</code> 段（需 route + 高权限启动）。
              {tunCap && ` ${tunCap}`}
            </p>
            <label className="flex cursor-pointer items-center justify-between gap-4">
              <div>
                <p className="font-body-md text-body-md font-medium">启用 TUN</p>
                <p className="font-body-sm text-body-sm text-on-surface-variant">apply 后写入 config.yaml；mixed 端口仍可用</p>
              </div>
              <button
                type="button"
                role="switch"
                aria-checked={tunEnabled}
                className={[
                  "relative h-7 w-12 shrink-0 rounded-full transition-colors",
                  tunEnabled ? "bg-secondary" : "bg-surface-container-highest",
                ].join(" ")}
                onClick={() => setTunEnabled((v) => !v)}
              >
                <span
                  className={[
                    "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                    tunEnabled ? "left-6" : "left-1",
                  ].join(" ")}
                />
              </button>
            </label>
            {tunEnabled && (
              <div className="mt-4 flex flex-wrap gap-4">
                <label className="font-label-md text-label-md">
                  Stack
                  <select
                    className="mt-1 block rounded-lg border border-outline-variant bg-surface px-2 py-1 font-mono-md"
                    value={tunStack}
                    onChange={(e) => setTunStack(e.target.value)}
                  >
                    <option value="system">system</option>
                    <option value="gvisor">gvisor</option>
                  </select>
                </label>
                <label className="flex items-center gap-2 font-body-sm">
                  <input
                    type="checkbox"
                    checked={tunNoAutoRoute}
                    onChange={(e) => setTunNoAutoRoute(e.target.checked)}
                  />
                  禁用 auto-route（高级）
                </label>
              </div>
            )}
          </>
        )}
        <label
          className={[
            "flex cursor-pointer items-center justify-between gap-4",
            advanced ? "mt-4 border-t border-outline-variant pt-4" : "",
          ].join(" ")}
        >
          <div>
            <p className="font-body-md text-body-md font-medium">系统代理提示</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              在概览复制 mixed 代理 URL，手动写入系统/浏览器代理（Linux 无自动下发）
            </p>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={systemProxyHint}
            className={[
              "relative h-7 w-12 shrink-0 rounded-full transition-colors",
              systemProxyHint ? "bg-secondary" : "bg-surface-container-highest",
            ].join(" ")}
            onClick={() => setSystemProxyHint((v) => !v)}
          >
            <span
              className={[
                "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                systemProxyHint ? "left-6" : "left-1",
              ].join(" ")}
            />
          </button>
        </label>
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <label className="flex cursor-pointer items-center justify-between gap-4">
          <div>
            <p className="font-body-md text-body-md font-medium">热重载后关闭活动连接</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              apply 热重载成功后清空 mihomo 隧道（对标 Workbench 换规则后断旧连接）
            </p>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={flushAfterReload}
            className={[
              "relative h-7 w-12 shrink-0 rounded-full transition-colors",
              flushAfterReload ? "bg-secondary" : "bg-surface-container-highest",
            ].join(" ")}
            onClick={() => setFlushAfterReload((v) => !v)}
          >
            <span
              className={[
                "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                flushAfterReload ? "left-6" : "left-1",
              ].join(" ")}
            />
          </button>
        </label>
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <label className="flex cursor-pointer items-center justify-between gap-4">
          <div>
            <p className="font-body-md text-body-md font-medium">流媒体解锁探测</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              默认关闭。开启后可在节点页对当前选中出口显式探测；请求只经本机认证代理，失败不会回退直连，也不会改路由。
            </p>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={unlockProbeEnabled}
            className={[
              "relative h-7 w-12 shrink-0 rounded-full transition-colors",
              unlockProbeEnabled ? "bg-secondary" : "bg-surface-container-highest",
            ].join(" ")}
            onClick={() => setUnlockProbeEnabled((v) => !v)}
          >
            <span
              className={[
                "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                unlockProbeEnabled ? "left-6" : "left-1",
              ].join(" ")}
            />
          </button>
        </label>
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <label className="flex cursor-pointer items-center justify-between gap-4">
          <div>
            <p className="font-body-md text-body-md font-medium">高级功能</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              默认关闭。开启后显示住宅槽、直连白名单与 TUN 设置并允许修改；关闭只隐藏入口，已保存的配置保留且照常生效。
            </p>
            {advancedErr && <p className="mt-1 font-body-sm text-body-sm text-danger">{advancedErr}</p>}
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={advanced}
            disabled={!advancedLoaded}
            className={[
              "relative h-7 w-12 shrink-0 rounded-full transition-colors disabled:opacity-40",
              advanced ? "bg-secondary" : "bg-surface-container-highest",
            ].join(" ")}
            onClick={() => {
              setAdvancedErr("");
              void setAdvanced(!advanced).catch((e) =>
                setAdvancedErr(e instanceof Error ? e.message : String(e)),
              );
            }}
          >
            <span
              className={[
                "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                advanced ? "left-6" : "left-1",
              ].join(" ")}
            />
          </button>
        </label>
      </section>

      <section className="rounded-xl border border-outline-variant bg-surface p-5">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className="material-symbols-outlined text-outline">tune</span>
            <div>
              <p className="font-body-md text-body-md font-medium">加密 DNS</p>
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                偏好写入 store；apply 后编译进 mihomo（「关闭」= P0 dns.enable=false）
              </p>
            </div>
          </div>
          <select
            className="rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2 font-mono-md text-mono-md"
            value={dns}
            onChange={(e) => setDns(e.target.value)}
          >
            {DNS_OPTIONS.map((o) => (
              <option key={o} value={o}>
                {o}
              </option>
            ))}
          </select>
        </div>
      </section>
    </div>
  );
}
