import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { StatusBadge } from "../components/StatusBadge";
import {
  api,
  directDomainsFromText,
  directDomainsToText,
  dnsKey,
  dnsLabel,
  type RulePresetsPrefs,
} from "../api";
import { useAdvanced } from "../lib/advanced";
import { domainLineIssues, type DomainLineIssue } from "../lib/domainLines";

const DNS_OPTIONS = [
  { key: "system", label: "系统默认 DNS" },
  { key: "cloudflare", label: "加密 DoH（https://1.1.1.1/dns-query）" },
  { key: "google", label: "加密 DoH（https://dns.google/dns-query）" },
  { key: "off", label: "关闭（P0）" },
] as const;

/** Product compile omits dns.listen; the page must not invent a bind address. */
const DNS_LISTEN_DISPLAY = "不新开 DNS 监听端口";

type RuleMode = "rule" | "global";

type Draft = {
  ruleMode: RuleMode;
  routeDomains: string;
  directDomains: string;
  dns: string;
  flush: boolean;
  presets: RulePresetsPrefs;
};

function normalizeMode(mode?: string): RuleMode {
  return mode === "global" ? "global" : "rule";
}

function draftsEqual(a: Draft, b: Draft, advanced: boolean): boolean {
  return (
    a.ruleMode === b.ruleMode &&
    a.routeDomains === b.routeDomains &&
    (!advanced || a.directDomains === b.directDomains) &&
    a.dns === b.dns &&
    a.flush === b.flush &&
    !!a.presets.google === !!b.presets.google &&
    !!a.presets.stripe === !!b.presets.stripe &&
    !!a.presets.claude === !!b.presets.claude
  );
}

function emptyDraft(): Draft {
  return {
    ruleMode: "rule",
    routeDomains: "",
    directDomains: "",
    dns: "关闭 (P0)",
    flush: false,
    presets: {},
  };
}

function pendingChanges(draft: Draft, saved: Draft, advanced: boolean): string[] {
  const items: string[] = [];
  if (draft.ruleMode !== saved.ruleMode) items.push("分流模式");
  if (draft.routeDomains !== saved.routeDomains) items.push("代理域名列表");
  if (advanced && draft.directDomains !== saved.directDomains) items.push("直连白名单");
  if (draft.dns !== saved.dns) items.push("本机 DNS 解析策略");
  if (draft.flush !== saved.flush) items.push("应用后断开活动连接");
  if (
    !!draft.presets.google !== !!saved.presets.google ||
    !!draft.presets.stripe !== !!saved.presets.stripe ||
    !!draft.presets.claude !== !!saved.presets.claude
  ) {
    items.push("住宅预设");
  }
  return items;
}

function dnsSectionDirty(draft: Draft, saved: Draft): boolean {
  return draft.dns !== saved.dns || draft.flush !== saved.flush;
}

function rulesSectionDirty(draft: Draft, saved: Draft, advanced: boolean): boolean {
  return (
    draft.ruleMode !== saved.ruleMode ||
    draft.routeDomains !== saved.routeDomains ||
    (advanced && draft.directDomains !== saved.directDomains) ||
    !!draft.presets.google !== !!saved.presets.google ||
    !!draft.presets.stripe !== !!saved.presets.stripe ||
    !!draft.presets.claude !== !!saved.presets.claude
  );
}

export function RulesDnsPage() {
  const { enabled: advanced } = useAdvanced();
  const [saved, setSaved] = useState<Draft>(emptyDraft);
  const [draft, setDraft] = useState<Draft>(emptyDraft);
  const [busy, setBusy] = useState(false);
  const [hint, setHint] = useState("");
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    void api
      .diagnostics()
      .then((d) => {
        const next: Draft = {
          ruleMode: normalizeMode(d.rule_mode),
          routeDomains: directDomainsToText(d.route_domains),
          directDomains: directDomainsToText(d.direct_domains),
          dns: dnsLabel(d.dns_policy),
          flush: !!d.flush_connections_after_reload,
          presets: d.rule_presets ?? {},
        };
        setSaved(next);
        setDraft(next);
      })
      .catch((e) => setHint(e instanceof Error ? e.message : String(e)))
      .finally(() => setLoaded(true));
  }, []);

  const routeIssues = useMemo(() => domainLineIssues(draft.routeDomains), [draft.routeDomains]);
  const directIssues = useMemo(
    () => (advanced ? domainLineIssues(draft.directDomains) : []),
    [advanced, draft.directDomains],
  );
  const syntaxIssues = [...routeIssues, ...directIssues];
  const dirty = loaded && !draftsEqual(draft, saved, advanced);
  const changes = dirty ? pendingChanges(draft, saved, advanced) : [];
  const dnsOn = dnsKey(draft.dns) !== "off";
  const rulesDirty = loaded && rulesSectionDirty(draft, saved, advanced);
  const dnsDirty = loaded && dnsSectionDirty(draft, saved);
  const rulesPendingCount = pendingChanges(draft, saved, advanced).filter(
    (item) => item !== "本机 DNS 解析策略" && item !== "应用后断开活动连接",
  ).length;
  const rulesBadge =
    syntaxIssues.length > 0
      ? { tone: "fail" as const, label: "语法错误" }
      : rulesDirty
        ? { tone: "warn" as const, label: `${rulesPendingCount || 1} 项待应用` }
        : { tone: "ok" as const, label: "已应用" };

  function patch(p: Partial<Draft>) {
    setDraft((cur) => ({ ...cur, ...p }));
  }

  function togglePreset(key: "google" | "stripe" | "claude") {
    setDraft((cur) => ({ ...cur, presets: { ...cur.presets, [key]: !cur.presets[key] } }));
  }

  function resetChanges() {
    setDraft(saved);
    setHint("");
  }

  async function applyConfig() {
    if (syntaxIssues.length > 0) {
      setHint("存在语法错误，应用配置已被阻断。");
      return;
    }
    setBusy(true);
    setHint("");
    try {
      const r = await api.applyRulesFast({
        dns_policy: dnsKey(draft.dns),
        flush_connections_after_reload: draft.flush,
        direct_domains: advanced ? directDomainsFromText(draft.directDomains) : undefined,
        route_domains: directDomainsFromText(draft.routeDomains),
        rule_presets: draft.presets,
        rule_mode: draft.ruleMode,
        apply: true,
      });
      const next: Draft = {
        ruleMode: normalizeMode(r.diagnostics.rule_mode ?? draft.ruleMode),
        routeDomains: directDomainsToText(r.diagnostics.route_domains),
        directDomains: directDomainsToText(r.diagnostics.direct_domains),
        dns: dnsLabel(r.diagnostics.dns_policy),
        flush: !!r.diagnostics.flush_connections_after_reload,
        presets: r.diagnostics.rule_presets ?? {},
      };
      setSaved(next);
      setDraft(next);
      setHint(
        r.reloaded
          ? `已应用 · ${r.reload_ms} ms${r.connections_closed ? ` · 断开 ${r.connections_closed} 连接` : ""}`
          : "已写入 store（核心未运行，未 reload）",
      );
    } catch (e) {
      setHint(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <header className="space-y-3">
        <Link
          to="/routes"
          data-testid="back-to-routes"
          className="inline-flex items-center gap-1.5 font-label-md text-label-md text-on-surface-variant hover:text-on-surface"
        >
          <span className="material-symbols-outlined text-[16px]">arrow_back</span>
          <span>返回链路</span>
        </Link>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="space-y-1">
            <h1 className="font-headline-lg text-headline-lg text-on-surface">规则与 DNS</h1>
            <p className="font-body-md text-body-md text-on-surface-variant">本地分流规则与 DNS 解析配置</p>
          </div>
          <div className="flex shrink-0 items-center gap-2.5 pt-1">
            <button
              type="button"
              data-testid="reset-changes"
              disabled={!dirty || busy}
              onClick={resetChanges}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant bg-transparent px-3 py-1.5 font-label-md text-label-md text-primary hover:bg-surface-container disabled:opacity-40"
            >
              <span className="material-symbols-outlined text-[16px]">restart_alt</span>
              <span>重置更改</span>
            </button>
            <button
              type="button"
              data-testid="apply-config"
              disabled={busy || syntaxIssues.length > 0}
              onClick={() => void applyConfig()}
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-40"
            >
              <span className="material-symbols-outlined text-[16px]">check</span>
              <span>{busy ? "应用中…" : "应用配置"}</span>
            </button>
          </div>
        </div>
      </header>

      {dirty && (
        <section
          data-testid="pending-banner"
          className="flex items-start gap-3 rounded-xl border border-outline-variant bg-surface-container px-4 py-3"
        >
          <span className="material-symbols-outlined mt-0.5 shrink-0 text-on-surface-variant">pending_actions</span>
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex items-center justify-between gap-2">
              <p className="font-body-sm text-body-sm font-medium text-on-surface">
                当前有 {changes.length} 项待应用变更
                {changes.length > 0 ? `：已修改${changes.join("、")}` : ""}
                ，需点击「应用配置」后才会在运行核心生效
              </p>
              <StatusBadge tone="warn" label="待应用" />
            </div>
            <div className="flex flex-wrap items-center gap-4 pt-1 font-label-sm text-label-sm text-on-surface-variant">
              <span className="inline-flex items-center gap-1">
                <span className="material-symbols-outlined text-[14px]">edit_note</span>
                编辑中：本地草稿未校验
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="material-symbols-outlined text-[14px]">schedule</span>
                待应用：已修改待写入核心
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="material-symbols-outlined text-[14px] text-secondary">check_circle</span>
                已应用：运行核心已同步
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="material-symbols-outlined text-[14px] text-danger">error</span>
                错误：语法校验未通过
              </span>
            </div>
          </div>
        </section>
      )}

      <section className="space-y-5 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant pb-3.5">
          <div className="space-y-0.5">
            <h2 className="font-title-lg text-title-lg text-on-surface">1. 分流规则配置</h2>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              决定本地流量匹配代理链路的策略；无活动链路时默认 MATCH,REJECT（不回退直连）
            </p>
          </div>
          <StatusBadge tone={rulesBadge.tone} label={rulesBadge.label} />
        </div>

        <div className="space-y-2">
          <p className="font-label-md text-label-md text-on-surface">规则模式</p>
          <div aria-label="规则模式选择" className="grid gap-3 md:grid-cols-2" role="radiogroup">
            <ModeCard
              testId="mode-rule"
              selected={draft.ruleMode === "rule"}
              title="规则模式"
              desc="按域名列表分流"
              onClick={() => patch({ ruleMode: "rule" })}
            />
            <ModeCard
              testId="mode-global"
              selected={draft.ruleMode === "global"}
              title="全局代理"
              desc="全部流量走代理"
              onClick={() => patch({ ruleMode: "global" })}
            />
          </div>
        </div>

        <div className={["grid gap-4", advanced ? "md:grid-cols-2" : ""].join(" ")}>
          <DomainEditor
            testId="route-domains"
            title="代理域名列表"
            field="route_domains"
            value={draft.routeDomains}
            issues={routeIssues}
            onChange={(routeDomains) => patch({ routeDomains })}
          />
          {advanced && (
            <DomainEditor
              testId="direct-domains"
              title="直连域名列表"
              field="direct_domains"
              value={draft.directDomains}
              issues={directIssues}
              onChange={(directDomains) => patch({ directDomains })}
            />
          )}
        </div>

        <div>
          <h3 className="mb-3 font-body-md text-body-md font-medium">走住宅预设</h3>
          <div className="flex flex-wrap gap-3">
            {(
              [
                ["google", "Google"],
                ["stripe", "Stripe"],
                ["claude", "Claude"],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                className={[
                  "rounded-lg border px-3 py-2 font-label-md text-label-md",
                  draft.presets[key]
                    ? "border-secondary bg-secondary-container text-secondary"
                    : "border-outline-variant text-on-surface-variant",
                ].join(" ")}
                onClick={() => togglePreset(key)}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
      </section>

      <section className="space-y-5 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant pb-3.5">
          <div className="space-y-0.5">
            <h2 className="font-title-lg text-title-lg text-on-surface">2. 本地 DNS 配置</h2>
            <p className="font-body-sm text-body-sm text-on-surface-variant">配置本地监听端口与上游域名解析策略</p>
          </div>
          <StatusBadge tone={dnsDirty ? "warn" : "ok"} label={dnsDirty ? "编辑中（待应用）" : "已应用"} />
        </div>
        <div className="grid gap-4 md:grid-cols-2">
          <label className="block space-y-1.5">
            <span className="block font-label-md text-label-md text-on-surface">本地 DNS 监听地址</span>
            <input
              data-testid="dns-listen"
              readOnly
              value={DNS_LISTEN_DISPLAY}
              className="w-full rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-2 font-mono-md text-mono-md text-on-surface"
            />
            <p className="font-label-sm text-label-sm text-on-surface-variant">
              仅本机回环；产品默认不新开 DNS 监听端口，禁止 0.0.0.0。
            </p>
          </label>
          <label className="block space-y-1.5">
            <span className="block font-label-md text-label-md text-on-surface">上游解析策略</span>
            <select
              data-testid="dns-policy"
              className="w-full rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-2 font-body-md text-body-md text-on-surface"
              value={dnsKey(draft.dns)}
              onChange={(e) => patch({ dns: dnsLabel(e.target.value) })}
            >
              {DNS_OPTIONS.map((opt) => (
                <option key={opt.key} value={opt.key}>
                  {opt.label}
                </option>
              ))}
            </select>
            <p className="font-label-sm text-label-sm text-on-surface-variant">
              按既有 dns_policy 编译；不新增自定义转发，也不开放非回环 DNS 监听。
            </p>
          </label>
        </div>
        <div className="flex items-center justify-between gap-4 border-t border-outline-variant pt-3">
          <div className="space-y-0.5">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-body-md text-body-md font-semibold text-on-surface">防 DNS 泄露（仅通过代理链路解析）</span>
              <StatusBadge tone={dnsOn ? "ok" : "idle"} label={dnsOn ? "已启用" : "未启用"} />
            </div>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              开启后使用所选上游 DNS 策略解析；关闭则保持 P0。无活动链路时仍 MATCH,REJECT。
            </p>
          </div>
          <button
            type="button"
            role="switch"
            data-testid="dns-leak"
            aria-checked={dnsOn}
            className={[
              "relative h-5 w-10 shrink-0 rounded-full transition-colors",
              dnsOn ? "bg-primary-container" : "bg-surface-container-high",
            ].join(" ")}
            onClick={() => patch({ dns: dnsOn ? dnsLabel("off") : dnsLabel("cloudflare") })}
          >
            <span
              className={[
                "absolute top-0.5 h-4 w-4 rounded-full bg-on-primary transition-transform",
                dnsOn ? "left-5" : "left-0.5",
              ].join(" ")}
            />
          </button>
        </div>
        <label className="flex items-center gap-2 font-body-sm text-body-sm text-on-surface-variant">
          <input
            data-testid="flush-connections"
            type="checkbox"
            checked={draft.flush}
            onChange={(e) => patch({ flush: e.target.checked })}
          />
          应用后断开活动连接
        </label>
      </section>

      <footer className="space-y-1.5 rounded-xl border border-outline-variant bg-surface-container-low px-4 py-3.5">
        <div className="flex items-center gap-1.5 font-label-md text-label-md text-on-surface">
          <span className="material-symbols-outlined text-[16px] text-on-surface-variant">info</span>
          <span>状态边界与校验恢复指引</span>
        </div>
        <ul className="list-inside list-disc space-y-1 font-body-sm text-body-sm text-on-surface-variant">
          <li>所有规则与 DNS 修改仅保存在本地配置草稿中，不会自动重启或中断当前运行核心；点击「应用配置」后才会写入并重载。</li>
          <li>若存在语法错误，「应用配置」将被阻断；请根据红色错误行号手动修正或删除无效条目，亦可点击「重置更改」恢复至上次已应用状态。</li>
          <li>无活动链路时默认 MATCH,REJECT，失败不回退直连。本页只提供规则模式与全局代理。</li>
        </ul>
        {hint && <p className="font-body-sm text-body-sm text-on-surface-variant">{hint}</p>}
      </footer>
    </div>
  );
}

function ModeCard({
  testId,
  selected,
  title,
  desc,
  onClick,
}: {
  testId: string;
  selected: boolean;
  title: string;
  desc: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      data-testid={testId}
      onClick={onClick}
      className={[
        "flex items-start gap-2.5 rounded-lg border p-3 text-left transition-colors",
        selected
          ? "border-primary bg-surface-container-low"
          : "border-outline-variant bg-surface-container-lowest hover:bg-surface-container-low",
      ].join(" ")}
    >
      <span
        className={[
          "mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border",
          selected ? "border-primary" : "border-outline",
        ].join(" ")}
      >
        {selected ? <span className="h-2 w-2 rounded-full bg-primary" /> : null}
      </span>
      <span className="space-y-0.5">
        <span className="block font-body-md text-body-md font-semibold text-on-surface">{title}</span>
        <span className="block font-body-sm text-body-sm text-on-surface-variant">{desc}</span>
      </span>
    </button>
  );
}

function DomainEditor({
  testId,
  title,
  field,
  value,
  issues,
  onChange,
}: {
  testId: string;
  title: string;
  field: string;
  value: string;
  issues: DomainLineIssue[];
  onChange: (next: string) => void;
}) {
  const invalid = issues.length > 0;
  const first = issues[0];
  return (
    <section className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-label-md text-label-md text-on-surface">
          {title} <span className="font-mono-sm text-mono-sm text-on-surface-variant">({field})</span>
        </h3>
        <span
          className={[
            "inline-flex items-center gap-1 font-label-sm text-label-sm",
            invalid ? "text-danger" : "text-secondary",
          ].join(" ")}
        >
          <span className="material-symbols-outlined text-[14px]">{invalid ? "error" : "check_circle"}</span>
          {invalid ? `${issues.length} 处语法错误` : "语法有效"}
        </span>
      </div>
      <textarea
        data-testid={testId}
        spellCheck={false}
        rows={6}
        className={[
          "w-full rounded-lg border bg-surface-container-lowest p-3 font-mono-sm text-mono-sm text-on-surface focus:outline-none focus:ring-1",
          invalid ? "border-danger focus:ring-danger" : "border-outline-variant focus:ring-primary",
        ].join(" ")}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      {invalid && first && (
        <div
          data-testid={testId === "route-domains" ? "syntax-issues" : `${testId}-issues`}
          className="flex items-start gap-2 rounded-lg bg-danger/10 px-3 py-2"
        >
          <span className="material-symbols-outlined mt-0.5 shrink-0 text-[16px] text-danger">error</span>
          <div className="space-y-0.5">
            <p className="font-body-sm text-body-sm font-medium text-danger">
              第 {first.line} 行格式无效：<span className="font-mono-sm text-mono-sm">{first.value}</span>
              {issues.length > 1 ? ` 等 ${issues.length} 处` : ""}
            </p>
            <p className="font-label-sm text-label-sm text-danger">
              原因：{first.message}。请手动修正为合法域名或通配符（如 *.example.test）后重新校验。
            </p>
          </div>
        </div>
      )}
    </section>
  );
}
