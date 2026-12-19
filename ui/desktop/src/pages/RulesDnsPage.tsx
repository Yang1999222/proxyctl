import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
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
import { domainLineIssues, formatDomainLineIssues } from "../lib/domainLines";

const DNS_OPTIONS = [
  { key: "system", label: "系统默认" },
  { key: "cloudflare", label: "加密 DoH（https://1.1.1.1/dns-query）" },
  { key: "google", label: "加密 DoH（https://dns.google/dns-query）" },
  { key: "off", label: "关闭（P0）" },
] as const;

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
  const dnsOn = dnsKey(draft.dns) !== "off";
  const changeCount = dirty ? 1 : 0;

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
      setHint(formatDomainLineIssues(syntaxIssues));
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
    <div>
      <StitchLayout
        icon="tune"
        title="规则与 DNS"
        subtitle="本地分流规则与 DNS 解析配置。只提供规则模式与全局代理；无链路时未匹配流量保持 MATCH,REJECT。"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link
              to="/routes"
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
            >
              ← 返回链路
            </Link>
            <button
              type="button"
              data-testid="reset-changes"
              disabled={!dirty || busy}
              onClick={resetChanges}
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md disabled:opacity-40"
            >
              重置更改
            </button>
            <button
              type="button"
              data-testid="apply-config"
              disabled={busy || syntaxIssues.length > 0}
              onClick={() => void applyConfig()}
              className="rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary disabled:opacity-40"
            >
              {busy ? "应用中…" : "应用配置"}
            </button>
          </div>
        }
      />

      {dirty && (
        <section
          data-testid="pending-banner"
          className="mb-6 rounded-xl border border-amber-400/40 bg-amber-500/10 px-4 py-3"
        >
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="font-body-sm text-body-sm text-on-surface">
              当前有 {changeCount} 项待应用变更。已修改本机规则与 DNS 草稿，点击「应用配置」后才会写入运行核心生效。
            </p>
            <StatusBadge tone="warn" label="待应用" />
          </div>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
            规则模式按域名列表分流；全局代理把流量送进当前链路。不提供直连模式。
          </p>
        </section>
      )}

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <div className="mb-4 flex items-center justify-between gap-3">
          <div>
            <h2 className="font-headline-sm text-headline-sm">1. 分流规则配置</h2>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              决定本机流量匹配代理链路或直接放行的策略。直接放行仅能通过高级白名单显式列出。
            </p>
          </div>
          <StatusBadge tone={dirty ? "warn" : "ok"} label={dirty ? "待应用" : "已应用"} />
        </div>

        <p className="mb-2 font-label-md text-label-md text-on-surface-variant">规则模式</p>
        <div className="mb-5 grid gap-3 md:grid-cols-2">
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
            desc="全部流量走代理；无链路时仍 MATCH,REJECT"
            onClick={() => patch({ ruleMode: "global" })}
          />
        </div>

        <div className={["grid gap-4", advanced ? "md:grid-cols-2" : ""].join(" ")}>
          <DomainEditor
            testId="route-domains"
            title="代理域名列表（route_domains）"
            hint="每行一条规则，支持完整域名、IP 请勿填写。"
            value={draft.routeDomains}
            issues={routeIssues}
            onChange={(routeDomains) => patch({ routeDomains })}
          />
          {advanced && (
            <DomainEditor
              testId="direct-domains"
              title="直连域名列表（direct_domains）"
              hint="仅高级功能。每行一条显式白名单，禁止全网匹配。"
              value={draft.directDomains}
              issues={directIssues}
              onChange={(directDomains) => patch({ directDomains })}
            />
          )}
        </div>
        {syntaxIssues.length > 0 && (
          <p data-testid="syntax-issues" className="mt-3 rounded-lg bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">
            {formatDomainLineIssues(syntaxIssues)}
          </p>
        )}

        <div className="mt-5">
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

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <div className="mb-4 flex items-center justify-between gap-3">
          <div>
            <h2 className="font-headline-sm text-headline-sm">2. 本地 DNS 配置</h2>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              配置本机监听端口与上游域名解析策略。
            </p>
          </div>
          <StatusBadge tone="idle" label="不对外开放" />
        </div>
        <div className="grid gap-4 md:grid-cols-2">
          <label className="block">
            <span className="mb-1 block font-label-md text-label-md text-on-surface-variant">本地 DNS 监听</span>
            <input
              data-testid="dns-listen"
              readOnly
              value="不新开 DNS 监听端口"
              className="w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-mono-sm text-mono-sm"
            />
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              仅本机回环；禁止 0.0.0.0 或其它非回环地址。
            </p>
          </label>
          <label className="block">
            <span className="mb-1 block font-label-md text-label-md text-on-surface-variant">上游解析策略</span>
            <select
              data-testid="dns-policy"
              className="w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-sm text-body-sm"
              value={dnsKey(draft.dns)}
              onChange={(e) => patch({ dns: dnsLabel(e.target.value) })}
            >
              {DNS_OPTIONS.map((opt) => (
                <option key={opt.key} value={opt.key}>
                  {opt.label}
                </option>
              ))}
            </select>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              按既有 dns_policy 编译；不新增非回环 DNS 监听。
            </p>
          </label>
        </div>
        <label className="mt-4 flex items-center justify-between gap-4 border-t border-outline-variant pt-4">
          <div>
            <p className="font-body-md text-body-md font-medium">防 DNS 泄漏</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              开启后使用上游 DNS 策略解析；关闭则保持 P0 系统解析。
            </p>
          </div>
          <button
            type="button"
            role="switch"
            data-testid="dns-leak"
            aria-checked={dnsOn}
            className={["relative h-7 w-12 shrink-0 rounded-full transition-colors", dnsOn ? "bg-secondary" : "bg-surface-container-highest"].join(" ")}
            onClick={() => patch({ dns: dnsOn ? dnsLabel("off") : dnsLabel("cloudflare") })}
          >
            <span
              className={[
                "absolute top-1 h-5 w-5 rounded-full bg-primary-container transition-transform",
                dnsOn ? "left-6" : "left-1",
              ].join(" ")}
            />
          </button>
        </label>
        <label className="mt-4 flex items-center gap-2 font-body-sm">
          <input type="checkbox" checked={draft.flush} onChange={(e) => patch({ flush: e.target.checked })} />
          apply 后 flush 活动连接
        </label>
      </section>

      <section className="rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-2 font-headline-sm text-headline-sm">状态与校验恢复指引</h2>
        <ul className="list-disc space-y-1 pl-5 font-body-sm text-body-sm text-on-surface-variant">
          <li>所有规则与 DNS 修改仅保存在本地草稿，点击「应用配置」后才会写入运行核心。</li>
          <li>若存在语法错误，「应用配置」会被阻断；请逐行修正或点击「重置更改」恢复上次已应用状态。</li>
          <li>无链路时路由保持 MATCH,REJECT；失败不回退 DIRECT。页面不提供直连模式。</li>
        </ul>
        {hint && <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">{hint}</p>}
      </section>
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
      data-testid={testId}
      onClick={onClick}
      className={[
        "rounded-xl border p-4 text-left",
        selected ? "border-secondary bg-surface" : "border-outline-variant hover:bg-surface-container-high",
      ].join(" ")}
    >
      <p className="font-body-md font-medium">{title}</p>
      <p className="font-body-sm text-body-sm text-on-surface-variant">{desc}</p>
    </button>
  );
}

function DomainEditor({
  testId,
  title,
  hint,
  value,
  issues,
  onChange,
}: {
  testId: string;
  title: string;
  hint: string;
  value: string;
  issues: { line: number; value: string; message: string }[];
  onChange: (next: string) => void;
}) {
  const invalid = issues.length > 0;
  return (
    <section>
      <div className="mb-2 flex items-center justify-between gap-2">
        <h3 className="font-body-md text-body-md font-medium">{title}</h3>
        <span className={invalid ? "font-label-sm text-label-sm text-danger" : "font-label-sm text-label-sm text-secondary"}>
          {invalid ? `${issues.length} 处语法错误` : "语法有效"}
        </span>
      </div>
      <textarea
        data-testid={testId}
        className={[
          "min-h-[140px] w-full rounded-lg border bg-surface px-3 py-2 font-mono-sm text-mono-sm",
          invalid ? "border-danger" : "border-outline-variant",
        ].join(" ")}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{hint}</p>
    </section>
  );
}
