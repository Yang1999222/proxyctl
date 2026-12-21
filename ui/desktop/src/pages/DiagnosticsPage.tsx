import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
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
import { coreShaLabel, formatDiagnosticChain } from "../lib/diagnosticChain";
import { buildDiagnosticSummary, redactDiagnosticText } from "../lib/diagnosticSummary";
import { formatCoreVersion, formatDelayLabel } from "../lib/format";

const SYMPTOM_CHIPS = [
  { id: "checkout", title: "结账失败", static: true },
  { id: "site_unreachable", title: "站点不可达", preset: true },
  { id: "ip_drift", title: "IP 漂移", preset: true },
  { id: "stale_tunnel", title: "隧道陈旧/慢", preset: true },
] as const;

const DNS_OFF_API = "关闭 (P0)";
const DNS_OFF_UI = "关闭";
const DNS_OPTIONS = ["系统默认", "1.1.1.1 (Cloudflare)", "8.8.8.8 (Google)", DNS_OFF_UI];
const LS = "proxyctl-ui-diagnostics";
const STEP_IDS = ["core", "port", "egress", "dns"] as const;
const CHECK_URL = "https://api.ipify.org?format=json";
const REJECT_NOTE = "固定落地节点不可用，链路处于 REJECT 阻断状态";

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
  { id: "core", title: "本机核心状态", state: "idle", detail: "尚未检查", recoveries: [] },
  { id: "port", title: "本地代理端口与连通性", state: "idle", detail: "尚未检查", recoveries: [] },
  { id: "egress", title: "当前出口链路验证", state: "idle", detail: "尚未检查", recoveries: [] },
  { id: "dns", title: "DNS 解析与防泄漏", state: "idle", detail: "尚未检查", recoveries: [] },
];

const WAITING_DETAIL: Record<StepId, string> = {
  core: "尚未检查",
  port: "等待核心状态检查完成后执行",
  egress: "等待前置连通性检查完成后执行",
  dns: "等待前置连通性检查完成后执行",
};

const BUSY_DETAIL: Record<StepId, string> = {
  core: "正在读取核心状态…",
  port: "正在核对混合端口…",
  egress: "正在通过当前生效链路验证出口可达性",
  dns: "正在读取 DNS 偏好…",
};

function stepBadge(state: StepState): { label: string } {
  if (state === "ok") return { label: "通过" };
  if (state === "fail") return { label: "失败" };
  if (state === "busy") return { label: "检查中…" };
  if (state === "stopped") return { label: "已停止" };
  return { label: "未检查" };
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

function withReject(detail: string): string {
  if (detail.includes("REJECT")) return detail;
  return `${detail}（${REJECT_NOTE}）`;
}

function listenLabel(status: Status | null): string {
  const port = status?.port ?? 0;
  return port > 0 ? `127.0.0.1:${port}` : "127.0.0.1";
}

function toUiDns(label: string): string {
  return label === DNS_OFF_API ? DNS_OFF_UI : label;
}

function toApiDns(label: string): string {
  return label === DNS_OFF_UI ? DNS_OFF_API : label;
}

function coreStatusText(message: string | undefined, fallback: string): string {
  const raw = (message ?? "").trim();
  if (!raw) return fallback;
  if (/mihomo/i.test(raw)) {
    if (/未运行|not running|stopped/i.test(raw)) return "核心未运行。请先在概览启动核心。";
    if (/就绪|ready|alive/i.test(raw)) return "本机核心已就绪";
    return fallback;
  }
  return redactDiagnosticText(raw);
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
        dns: DNS_OFF_UI,
        flushAfterReload: false,
        directDomains: "",
        tunEnabled: false,
        tunStack: "system",
        tunNoAutoRoute: false,
        systemProxyHint: false,
      };
    }
    const parsed = JSON.parse(raw) as Partial<Saved>;
    return {
      staticIp: true,
      boundIp: "",
      flushAfterReload: false,
      directDomains: "",
      tunEnabled: false,
      tunStack: "system",
      tunNoAutoRoute: false,
      systemProxyHint: false,
      ...parsed,
      dns: toUiDns(parsed.dns || DNS_OFF_UI),
    };
  } catch {
    return {
      staticIp: true,
      boundIp: "",
      dns: DNS_OFF_UI,
      flushAfterReload: false,
      directDomains: "",
      tunEnabled: false,
      tunStack: "system",
      tunNoAutoRoute: false,
      systemProxyHint: false,
    };
  }
}

function Toggle({
  checked,
  disabled,
  label,
  onClick,
}: {
  checked: boolean;
  disabled?: boolean;
  label: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      className={[
        "relative h-7 w-12 shrink-0 rounded-full transition-colors disabled:opacity-40",
        checked ? "bg-secondary" : "bg-surface-container-highest",
      ].join(" ")}
      onClick={onClick}
    >
      <span
        className={[
          "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
          checked ? "left-6" : "left-1",
        ].join(" ")}
      />
    </button>
  );
}

function StepGlyph({ state }: { state: StepState }) {
  if (state === "ok") {
    return (
      <span className="material-symbols-outlined mt-0.5 shrink-0 text-[20px] text-secondary" style={{ fontVariationSettings: '"FILL" 1' }}>
        check_circle
      </span>
    );
  }
  if (state === "fail") {
    return (
      <span className="material-symbols-outlined mt-0.5 shrink-0 text-[20px] text-danger" style={{ fontVariationSettings: '"FILL" 1' }}>
        cancel
      </span>
    );
  }
  if (state === "busy") {
    return (
      <span className="material-symbols-outlined mt-0.5 shrink-0 animate-spin text-[20px] text-on-surface-variant">
        progress_activity
      </span>
    );
  }
  return (
    <span className="material-symbols-outlined mt-0.5 shrink-0 text-[20px] text-outline">radio_button_unchecked</span>
  );
}

function StepBadge({ state }: { state: StepState }) {
  const badge = stepBadge(state);
  const cls =
    state === "ok"
      ? "bg-secondary-container/40 text-secondary"
      : state === "fail"
        ? "bg-danger/10 text-danger"
        : state === "busy"
          ? "bg-surface-container text-on-surface-variant"
          : "bg-surface-container-low text-outline";
  const icon =
    state === "ok" ? "check" : state === "fail" ? "close" : state === "busy" ? "progress_activity" : "radio_button_unchecked";
  return (
    <span className={["inline-flex shrink-0 items-center gap-1 rounded px-2 py-0.5 font-label-md text-label-md", cls].join(" ")}>
      <span className={["material-symbols-outlined text-[14px]", state === "busy" ? "animate-spin" : ""].join(" ")}>{icon}</span>
      <span>{badge.label}</span>
    </span>
  );
}

export function DiagnosticsPage() {
  const { enabled: advanced, loaded: advancedLoaded, setEnabled: setAdvanced } = useAdvanced();
  const [advancedErr, setAdvancedErr] = useState("");
  const [staticIp, setStaticIp] = useState(true);
  const [boundIp, setBoundIp] = useState("");
  const [dns, setDns] = useState(DNS_OFF_UI);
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
  const [liveStatus, setLiveStatus] = useState<Status | null>(null);
  const [coreSetup, setCoreSetup] = useState<string>("");
  const ready = useRef(false);
  const abortRef = useRef<AbortController | null>(null);
  const runGen = useRef(0);
  const lastStatus = useRef<Status | null>(null);
  const lastCheck = useRef<DelayResult | null>(null);

  useEffect(() => {
    void api.diagnosticPresets().then((r) => setPresets(r.presets)).catch(() => {});
    void api.tunCapabilities().then((c) => setTunCap(c.notes ?? "")).catch(() => {});
    void api
      .status()
      .then((s) => {
        lastStatus.current = s;
        setLiveStatus(s);
      })
      .catch(() => {});
    void api
      .desktopSetup()
      .then((s) => setCoreSetup(s.core ?? ""))
      .catch(() => setCoreSetup(""));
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
        setDns(toUiDns(dnsLabel(d.dns_policy)));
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
        setSyncHint("已保存");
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
        setSyncHint("暂时无法读取已保存设置，先使用本地缓存");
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
          diagnosticsFromUI(staticIp, boundIp, toApiDns(dns), flushAfterReload, directDomains, {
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
          setSyncHint("保存失败，仅本地缓存");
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
          : s.state === "idle"
            ? { ...s, detail: "检查已停止。" }
            : s,
      ),
    );
  }

  function rememberStatus(status: Status | null) {
    lastStatus.current = status;
    if (status) setLiveStatus(status);
  }

  async function runCoreStep(signal: AbortSignal, gen: number): Promise<Status | null> {
    patchStep("core", { state: "busy", detail: BUSY_DETAIL.core, recoveries: [] });
    try {
      const status = await api.status(signal);
      if (!stillCurrent(gen)) return null;
      rememberStatus(status);
      const coreOk = !!status.core.controller_alive;
      const ver = formatCoreVersion(status.core.version);
      const listen = listenLabel(status);
      patchStep("core", {
        state: coreOk ? "ok" : "fail",
        detail: coreOk
          ? `核心运行中${ver ? ` · ${ver}` : ""} · 仅回环监听 · ${listen}`
          : withReject(coreStatusText(status.core.message, "核心未运行。请先在概览启动核心。")),
        recoveries: coreOk ? [] : [{ to: "/overview", label: "前往概览" }],
      });
      return status;
    } catch (e) {
      if (isAbortError(e) || !stillCurrent(gen)) return null;
      rememberStatus(null);
      patchStep("core", {
        state: "fail",
        detail: withReject(errText(e)),
        recoveries: [{ to: "/overview", label: "前往概览" }],
      });
      return null;
    }
  }

  async function runPortStep(signal: AbortSignal, gen: number, statusHint?: Status | null) {
    patchStep("port", { state: "busy", detail: BUSY_DETAIL.port, recoveries: [] });
    let status = statusHint ?? lastStatus.current;
    if (!status) {
      try {
        status = await api.status(signal);
        if (!stillCurrent(gen)) return;
        rememberStatus(status);
      } catch (e) {
        if (!stillCurrent(gen) || isAbortError(e)) return;
        patchStep("port", {
          state: "fail",
          detail: withReject(errText(e)),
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
        ? withReject("核心未运行，本机代理端口未监听。")
        : port > 0
          ? `本机代理端口已在回环监听 · ${listenLabel(status)}`
          : "尚未分配本机代理端口。",
      recoveries: portOk
        ? []
        : [
            { to: "/overview", label: "前往概览" },
            { to: "/routes", label: "前往「链路」排查" },
          ],
    });
  }

  async function runEgressStep(signal: AbortSignal, gen: number, statusHint?: Status | null) {
    patchStep("egress", { state: "busy", detail: BUSY_DETAIL.egress, recoveries: [] });
    const status = statusHint ?? lastStatus.current;
    const coreOk = !!status?.core.controller_alive;
    if (!coreOk) {
      lastCheck.current = null;
      patchStep("egress", {
        state: "fail",
        detail: withReject("核心未运行，无法检测出口。"),
        recoveries: [
          { to: "/overview", label: "前往概览" },
          { to: "/routes", label: "前往「链路」排查" },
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
            : withReject(check.fetch_error || check.error || "出口检测未通过。请检查当前链路。"),
        ),
        recoveries: egressOk ? [] : [{ to: "/routes", label: "前往「链路」排查" }],
      });
    } catch (e) {
      if (!stillCurrent(gen) || isAbortError(e)) return;
      lastCheck.current = null;
      patchStep("egress", {
        state: "fail",
        detail: withReject(errText(e)),
        recoveries: [
          { to: "/routes", label: "前往「链路」排查" },
          { to: "/overview", label: "前往概览" },
        ],
      });
    }
  }

  async function runDnsStep(signal: AbortSignal, gen: number, statusHint?: Status | null) {
    patchStep("dns", { state: "busy", detail: BUSY_DETAIL.dns, recoveries: [] });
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
          ? withReject(`已读取偏好「${policy}」，但核心未运行，未能完成解析检查。`)
          : dnsOk
            ? `当前档位「${policy}」；经链路主机名探测已完成。`
            : withReject(`当前档位「${policy}」。出口探测未完成，DNS 解析未能确认。`),
        recoveries: dnsOk
          ? []
          : [
              { to: "/rules-dns", label: "前往规则与 DNS" },
              ...(!coreOk
                ? [{ to: "/overview" as const, label: "前往概览" }]
                : [{ to: "/routes" as const, label: "前往「链路」排查" }]),
            ],
      });
    } catch (e) {
      if (!stillCurrent(gen) || isAbortError(e)) return;
      patchStep("dns", {
        state: "fail",
        detail: withReject(errText(e)),
        recoveries: [{ to: "/rules-dns", label: "前往规则与 DNS" }],
      });
    }
  }

  async function runStepCheck() {
    const { signal, gen } = beginRun();
    setSteps(
      IDLE_STEPS.map((s, i) =>
        i === 0
          ? { ...s, state: "busy", detail: BUSY_DETAIL.core }
          : { ...s, state: "idle", detail: WAITING_DETAIL[s.id] },
      ),
    );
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
        title: "结账失败",
        steps: [
          {
            title: advanced ? "规则与住宅出口" : "规则与固定落地",
            ok: true,
            detail: advanced
              ? "请核对接账相关规则与当前住宅出口是否可用。"
              : "请核对接账相关规则与当前出口节点是否可用。",
          },
        ],
        summary: "此项为静态说明。完整排障请使用上方的站点不可达、IP 漂移或隧道检查。",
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
  const stepPassed = steps.filter((s) => s.state === "ok").length;
  const stepFailed = steps.filter((s) => s.state === "fail").length;
  const progressPct = Math.round((stepDone / 4) * 100);
  const listen = listenLabel(liveStatus);
  const coreAlive = !!liveStatus?.core.controller_alive;
  const chainLabel = formatDiagnosticChain(liveStatus?.applied_hops, advanced, coreAlive);
  const dnsStep = steps.find((s) => s.id === "dns");
  const dnsPathValue =
    dnsStep && (dnsStep.state === "ok" || dnsStep.state === "fail")
      ? dnsStep.detail
      : dns === DNS_OFF_UI
        ? "未检查"
        : dns;
  const progressLead = stepBusy
    ? "检查进行中"
    : stepDone === 0
      ? "尚未检查"
      : stepDone < 4
        ? "检查未完成"
        : "检查完成";

  return (
    <div>
      <StitchLayout
        icon="stethoscope"
        title="诊断"
        subtitle="本机核心、认证监听与当前链路。失败不回退直连。"
        actions={
          <>
            <button
              type="button"
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-low"
              onClick={() => void copySummary()}
            >
              <span className="material-symbols-outlined text-[16px] text-on-surface-variant">content_copy</span>
              复制诊断摘要
            </button>
            <button
              type="button"
              disabled={stepBusy}
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-40"
              onClick={() => void runStepCheck()}
            >
              <span className="material-symbols-outlined text-[16px]">play_arrow</span>
              {steps.some((s) => s.state !== "idle") ? "重新检查" : "开始检查"}
            </button>
          </>
        }
      />
      {(copyHint || (syncHint && syncHint !== "已保存")) && (
        <p className="-mt-4 mb-4 min-h-[18px] font-body-sm text-body-sm text-outline">
          {copyHint || syncHint}
        </p>
      )}

      <section aria-label="本机与环境" className="mb-6">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
          <h2 className="font-title-lg text-title-lg text-on-surface">本机与环境</h2>
        </div>
        <dl className="divide-y divide-outline-variant/60 border-y border-outline-variant/60">
          <DiagRow label="本机核心" value={coreAlive ? "运行中" : "未运行"} />
          <DiagRow label="认证监听" value={coreAlive ? listen : "未监听"} />
          <DiagRow label="随包核心 SHA-256" value={coreShaLabel(coreSetup)} />
          <DiagRow label="未匹配流量" value="MATCH,REJECT" />
          <DiagRow label="链路" value={chainLabel} />
          <DiagRow label="DNS 路径" value={dnsPathValue} />
          <DiagRow label="高级功能" value={advanced ? "已开启" : "已关闭"} />
        </dl>
        <aside className="mt-4 flex items-start gap-2 rounded-lg border border-outline-variant/60 bg-surface-container-low px-3 py-2.5">
          <span className="material-symbols-outlined mt-0.5 text-[18px] text-on-surface-variant" aria-hidden>
            info
          </span>
          <p className="font-body-sm text-body-sm text-on-surface-variant">
            出口与已确认值不一致时会阻止本次启动，不会回退直连。
          </p>
        </aside>
        <div className="mt-3 flex flex-wrap gap-2">
          <Link
            to="/profiles"
            className="inline-flex rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
          >
            查看环境
          </Link>
          <Link
            to="/rules-dns"
            className="inline-flex rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
          >
            规则与 DNS
          </Link>
        </div>
      </section>

      <section
        aria-label="诊断进度概览"
        className="mb-6 flex flex-col gap-3 rounded-xl border border-outline-variant bg-surface-container-lowest p-4"
      >
        <div className="flex items-center justify-between gap-4">
          <div className="flex min-w-0 items-center gap-2">
            {stepBusy ? (
              <span className="material-symbols-outlined animate-spin text-[18px] text-on-surface-variant">
                progress_activity
              </span>
            ) : (
              <span className="material-symbols-outlined text-[18px] text-on-surface-variant">checklist</span>
            )}
            <p className="font-body-md text-body-md text-on-surface">
              {progressLead}：已完成{" "}
              <span className="font-mono-md text-mono-md font-medium">
                {stepDone} / 4
              </span>{" "}
              项（
              <span className="text-secondary">通过 {stepPassed} 项</span>
              {" · "}
              <span className={stepFailed ? "text-danger" : "text-on-surface-variant"}>失败 {stepFailed} 项</span>
              ）
            </p>
          </div>
          {stepBusy && (
            <button
              type="button"
              className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container-low hover:text-on-surface"
              onClick={() => stopChecks()}
            >
              <span className="material-symbols-outlined text-[15px]">stop_circle</span>
              停止检查
            </button>
          )}
        </div>
        <div className="h-1.5 overflow-hidden rounded-full bg-surface-container-high">
          <div
            className="h-full rounded-full bg-primary-container transition-[width] duration-200"
            style={{ width: `${progressPct}%` }}
          />
        </div>
      </section>

      <section
        aria-label="诊断检查项列表"
        className="mb-6 divide-y divide-outline-variant rounded-xl border border-outline-variant bg-surface-container-lowest"
      >
        {steps.map((step) => {
          const canRetry = !stepBusy && (step.state === "fail" || step.state === "stopped");
          return (
            <div
              key={step.id}
              className={[
                "flex items-start justify-between gap-4 p-4",
                step.state === "fail" ? "bg-danger/5" : "",
                step.state === "idle" ? "opacity-90" : "",
              ].join(" ")}
            >
              <div className="flex min-w-0 items-start gap-3">
                <StepGlyph state={step.state} />
                <div className="flex min-w-0 flex-col gap-2">
                  <div className="flex flex-col gap-1">
                    <p className="font-title-lg text-title-lg text-on-surface">{step.title}</p>
                    <p
                      className={[
                        "font-body-sm text-body-sm",
                        step.state === "fail" ? "text-danger" : "text-on-surface-variant",
                      ].join(" ")}
                    >
                      {step.detail}
                    </p>
                  </div>
                  {(step.state === "fail" || canRetry) && (
                    <div className="flex flex-wrap gap-2">
                      {step.state === "fail" &&
                        step.recoveries.map((r) => (
                          <Link
                            key={`${step.id}-${r.to}`}
                            to={r.to}
                            className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container-low"
                          >
                            {r.to === "/routes" && (
                              <span className="material-symbols-outlined text-[15px] text-on-surface-variant">route</span>
                            )}
                            {r.label}
                          </Link>
                        ))}
                      {canRetry && (
                        <button
                          type="button"
                          className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container-low"
                          onClick={() => void retryStep(step.id)}
                        >
                          <span className="material-symbols-outlined text-[15px] text-on-surface-variant">refresh</span>
                          重试此项
                        </button>
                      )}
                    </div>
                  )}
                </div>
              </div>
              <StepBadge state={step.state} />
            </div>
          );
        })}
      </section>

      <section
        aria-label="辅助排查与设置"
        className="mb-6 divide-y divide-outline-variant rounded-xl border border-outline-variant bg-surface-container-lowest"
      >
        <div className="flex flex-col gap-2.5 p-4">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-on-surface">
              <span className="material-symbols-outlined text-[18px] text-on-surface-variant">manage_search</span>
              <h2 className="font-title-lg text-title-lg">症状排查</h2>
            </div>
            <span className="font-label-md text-label-md text-on-surface-variant">
              异常时链路默认 REJECT 阻断
            </span>
          </div>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={presetBusy}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant/60 bg-surface-container-low px-2.5 py-1 font-body-sm text-body-sm text-on-surface disabled:opacity-40"
              onClick={() => runSymptom(SYMPTOM_CHIPS[1])}
            >
              <span className="material-symbols-outlined text-[15px] text-danger">link_off</span>
              <span>无法连接</span>
              <span className="text-on-surface-variant">· 检查出口节点或核心状态</span>
            </button>
            <Link
              to="/speedtest"
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant/60 bg-surface-container-low px-2.5 py-1 font-body-sm text-body-sm text-on-surface"
            >
              <span className="material-symbols-outlined text-[15px] text-on-surface-variant">speed</span>
              <span>延迟过高</span>
              <span className="text-on-surface-variant">· 前往「测速」筛选可用节点</span>
            </Link>
            <Link
              to="/routes"
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant/60 bg-surface-container-low px-2.5 py-1 font-body-sm text-body-sm text-on-surface"
            >
              <span className="material-symbols-outlined text-[15px] text-on-surface-variant">alt_route</span>
              <span>出口异常</span>
              <span className="text-on-surface-variant">· 前往「链路」核验当前出口</span>
            </Link>
          </div>
          <div className="flex flex-wrap gap-2">
            {SYMPTOM_CHIPS.map((chip) => (
              <button
                key={chip.id}
                type="button"
                disabled={presetBusy}
                title={chip.id === "checkout" ? "静态说明" : undefined}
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
            <div className="mt-1 rounded-lg border border-dashed border-outline-variant bg-surface-container p-4">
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
        </div>

        <div className="flex items-start gap-2.5 bg-surface-container-low p-4">
          <span className="material-symbols-outlined mt-0.5 shrink-0 text-[18px] text-on-surface-variant">info</span>
          <div className="flex min-w-0 flex-1 flex-col gap-3">
            <div className="flex flex-col gap-0.5">
              <h2 className="font-title-lg text-title-lg text-on-surface">系统代理提示</h2>
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                proxyctl 仅在本机回环{" "}
                <span className="rounded border border-outline-variant/60 bg-surface-container-lowest px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface">
                  {listen}
                </span>{" "}
                监听，不自动修改系统全局代理，需在客户端或浏览器环境中手动配置。
              </p>
            </div>
            <label className="flex cursor-pointer items-center justify-between gap-4">
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                在工作台复制代理地址，手动写入系统或浏览器代理
              </p>
              <Toggle
                checked={systemProxyHint}
                label="系统代理提示"
                onClick={() => setSystemProxyHint((v) => !v)}
              />
            </label>
          </div>
        </div>

        <div className="flex items-center justify-between gap-4 p-4">
          <div className="flex flex-col gap-0.5">
            <h2 className="font-title-lg text-title-lg text-on-surface">高级功能</h2>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              关闭时隐藏「住宅槽」、「直连白名单」与「TUN」等高级功能入口。已保存的配置保留且照常生效。
            </p>
            {advancedErr && <p className="mt-1 font-body-sm text-body-sm text-danger">{advancedErr}</p>}
          </div>
          <Toggle
            checked={advanced}
            disabled={!advancedLoaded}
            label="切换高级功能"
            onClick={() => {
              setAdvancedErr("");
              void setAdvanced(!advanced).catch((e) =>
                setAdvancedErr(e instanceof Error ? e.message : String(e)),
              );
            }}
          />
        </div>
      </section>

      <section className="mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
        <div>
          <p className="font-body-md font-medium">极速刷新</p>
          <p className="font-body-sm text-body-sm text-on-surface-variant">
            {lastReloadMs != null
              ? `上次刷新约 ${(lastReloadMs / 1000).toFixed(1)} 秒`
              : "修改诊断项后，点击「应用并刷新」才会生效"}
          </p>
        </div>
        <button
          type="button"
          disabled={applyBusy}
          className="rounded-lg bg-primary-container px-4 py-2 font-label-md text-label-md text-on-primary disabled:opacity-40"
          onClick={() => void fastApply()}
        >
          {applyBusy ? "刷新中…" : "应用并刷新"}
        </button>
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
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
          <Toggle checked={staticIp} label="静态 IP" onClick={() => setStaticIp((v) => !v)} />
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
        <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
          <h2 className="mb-1 font-headline-sm text-headline-sm">直连域名白名单</h2>
          <p className="mb-3 font-body-sm text-body-sm text-on-surface-variant">
            每行或逗号分隔。仅列出的域名允许直连，其余流量仍走当前链路。禁止写 * 全网放行。
          </p>
          <textarea
            className="min-h-[88px] w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-mono-sm text-mono-sm outline-none focus:border-secondary"
            value={directDomains}
            onChange={(e) => setDirectDomains(e.target.value)}
            placeholder={"cn.example\n*.local"}
          />
        </section>
      )}

      {advanced && (
        <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
          <h2 className="mb-1 font-headline-sm text-headline-sm">TUN</h2>
          <p className="mb-3 font-body-sm text-body-sm text-on-surface-variant">
            启用后由本机核心接管系统流量，需要已配置链路并以管理员权限启动。
            {tunCap && ` ${tunCap}`}
          </p>
          <label className="flex cursor-pointer items-center justify-between gap-4">
            <div>
              <p className="font-body-md text-body-md font-medium">启用 TUN</p>
              <p className="font-body-sm text-body-sm text-on-surface-variant">应用配置后生效；本机代理端口仍可用</p>
            </div>
            <Toggle checked={tunEnabled} label="启用 TUN" onClick={() => setTunEnabled((v) => !v)} />
          </label>
          {tunEnabled && (
            <div className="mt-4 flex flex-wrap gap-4">
              <label className="font-label-md text-label-md">
                协议栈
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
                禁用自动路由（高级）
              </label>
            </div>
          )}
        </section>
      )}

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <label className="flex cursor-pointer items-center justify-between gap-4">
          <div>
            <p className="font-body-md text-body-md font-medium">热重载后关闭活动连接</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              应用配置成功后关闭当前活动连接，避免继续使用旧线路
            </p>
          </div>
          <Toggle
            checked={flushAfterReload}
            label="热重载后关闭活动连接"
            onClick={() => setFlushAfterReload((v) => !v)}
          />
        </label>
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <label className="flex cursor-pointer items-center justify-between gap-4">
          <div>
            <p className="font-body-md text-body-md font-medium">流媒体解锁探测</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              默认关闭。开启后可在节点页对当前选中出口显式探测；请求只经本机认证代理，失败不会回退直连，也不会改路由。
            </p>
          </div>
          <Toggle
            checked={unlockProbeEnabled}
            label="流媒体解锁探测"
            onClick={() => setUnlockProbeEnabled((v) => !v)}
          />
        </label>
      </section>

      <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className="material-symbols-outlined text-outline">tune</span>
            <div>
              <p className="font-body-md text-body-md font-medium">加密 DNS</p>
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                选项会保存；应用配置后生效。「关闭」表示不改用加密 DNS。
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

function DiagRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 py-3">
      <dt className="font-body-sm text-body-sm text-on-surface-variant">{label}</dt>
      <dd className="max-w-[70%] truncate text-right font-body-sm text-body-sm font-medium text-on-surface">{value}</dd>
    </div>
  );
}
