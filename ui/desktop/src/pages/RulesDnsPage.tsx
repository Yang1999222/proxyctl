import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import {
  api,
  directDomainsFromText,
  directDomainsToText,
  dnsKey,
  dnsLabel,
  type RulePresetsPrefs,
} from "../api";
import { useAdvanced } from "../lib/advanced";

const DNS_CARDS = [
  { key: "system", label: "系统默认", desc: "跟随 OS resolver" },
  { key: "cloudflare", label: "Cloudflare DoH", desc: "1.1.1.1" },
  { key: "google", label: "Google DoH", desc: "8.8.8.8" },
  { key: "off", label: "关闭", desc: "P0 dns.enable=false" },
] as const;

function catchAllDomainIssue(text: string): string {
  const bad = directDomainsFromText(text).find((d) => {
    const t = d.trim().toLowerCase();
    return t === "*" || t === "*.*" || t === "*." || t === "?*" || t === "." || t === "match" || t === "match,*";
  });
  return bad ? `禁止写 ${bad} 这类全网放行规则` : "";
}

export function RulesDnsPage() {
  const { enabled: advanced } = useAdvanced();
  const [presets, setPresets] = useState<RulePresetsPrefs>({});
  const [routeDomains, setRouteDomains] = useState("");
  const [directDomains, setDirectDomains] = useState("");
  const [dns, setDns] = useState("关闭 (P0)");
  const [flush, setFlush] = useState(false);
  const [busy, setBusy] = useState(false);
  const [lastReloadMs, setLastReloadMs] = useState<number | null>(null);
  const [hint, setHint] = useState("");

  useEffect(() => {
    void api.diagnostics().then((d) => {
      setDirectDomains(directDomainsToText(d.direct_domains));
      setRouteDomains(directDomainsToText(d.route_domains));
      setPresets(d.rule_presets ?? {});
      setDns(dnsLabel(d.dns_policy));
      setFlush(!!d.flush_connections_after_reload);
    });
  }, []);

  function togglePreset(key: "google" | "stripe" | "claude") {
    setPresets((p) => ({ ...p, [key]: !p[key] }));
  }

  async function applyRulesDns() {
    const routeIssue = catchAllDomainIssue(routeDomains);
    const directIssue = advanced ? catchAllDomainIssue(directDomains) : "";
    if (routeIssue || directIssue) {
      setHint(routeIssue || directIssue);
      return;
    }
    setBusy(true);
    setHint("");
    try {
      const r = await api.applyRulesFast({
        dns_policy: dnsKey(dns),
        flush_connections_after_reload: flush,
        direct_domains: advanced ? directDomainsFromText(directDomains) : undefined,
        route_domains: directDomainsFromText(routeDomains),
        rule_presets: presets,
        apply: true,
      });
      setLastReloadMs(r.reload_ms);
      setHint(
        r.reloaded
          ? `已热重载 · ${r.reload_ms} ms${r.connections_closed ? ` · 断开 ${r.connections_closed} 连接` : ""}`
          : "已写入 store（核心未运行，未 reload）",
      );
    } catch (e) {
      setHint(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  const lastReload =
    lastReloadMs != null ? `上次 reload ${(lastReloadMs / 1000).toFixed(2)}s` : "上次 reload —";

  return (
    <div>
      <StitchLayout
        icon="tune"
        title="规则与 DNS"
        subtitle="住宅预设、走住宅域名与 DNS 档位；应用后写入配置。无链路时未匹配流量保持 REJECT。"
        actions={
          <Link
            to="/routes"
            className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
          >
            ← 返回链路
          </Link>
        }
      />

      <MetadataBar lastReload={lastReload} busy={busy} onApply={() => void applyRulesDns()} hint={hint} />

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-3 font-headline-sm text-headline-sm">走住宅预设</h2>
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
                presets[key]
                  ? "border-secondary bg-secondary-container text-secondary"
                  : "border-outline-variant text-on-surface-variant",
              ].join(" ")}
              onClick={() => togglePreset(key)}
            >
              {label}
            </button>
          ))}
        </div>
      </section>

      <div className={["mb-6 grid gap-4", advanced ? "md:grid-cols-2" : ""].join(" ")}>
        <section className="rounded-xl border border-outline-variant bg-surface-container-low p-4">
          <h2 className="mb-2 font-headline-sm text-headline-sm">route_domains</h2>
          <p className="mb-2 font-body-sm text-body-sm text-on-surface-variant">
            每行一个域名，编译进住宅出口。禁止写 * 全网匹配。
          </p>
          <textarea
            className="min-h-[120px] w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-mono-sm text-mono-sm"
            value={routeDomains}
            onChange={(e) => setRouteDomains(e.target.value)}
          />
          {catchAllDomainIssue(routeDomains) && (
            <p className="mt-2 font-body-sm text-body-sm text-danger">{catchAllDomainIssue(routeDomains)}</p>
          )}
        </section>
        {advanced && (
          <section className="rounded-xl border border-outline-variant bg-surface-container-low p-4">
            <h2 className="mb-2 font-headline-sm text-headline-sm">direct_domains</h2>
            <p className="mb-2 font-body-sm text-body-sm text-on-surface-variant">→ DIRECT</p>
            <textarea
              className="min-h-[120px] w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-mono-sm text-mono-sm"
              value={directDomains}
              onChange={(e) => setDirectDomains(e.target.value)}
            />
            {catchAllDomainIssue(directDomains) && (
              <p className="mt-2 font-body-sm text-body-sm text-danger">{catchAllDomainIssue(directDomains)}</p>
            )}
          </section>
        )}
      </div>

      <section className="rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-3 font-headline-sm text-headline-sm">DNS 档位</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          {DNS_CARDS.map((c) => {
            const selected = dnsKey(dns) === c.key;
            return (
              <button
                key={c.key}
                type="button"
                className={[
                  "rounded-xl border p-4 text-left",
                  selected ? "border-secondary bg-surface" : "border-outline-variant hover:bg-surface-container-high",
                ].join(" ")}
                onClick={() => setDns(dnsLabel(c.key))}
              >
                <p className="font-body-md font-medium">{c.label}</p>
                <p className="font-body-sm text-body-sm text-on-surface-variant">{c.desc}</p>
              </button>
            );
          })}
        </div>
        <label className="mt-4 flex items-center gap-2 font-body-sm">
          <input type="checkbox" checked={flush} onChange={(e) => setFlush(e.target.checked)} />
          apply 后 flush 活动连接
        </label>
      </section>
    </div>
  );
}

function MetadataBar({
  lastReload,
  busy,
  onApply,
  hint,
}: {
  lastReload: string;
  busy: boolean;
  onApply: () => void;
  hint: string;
}) {
  return (
    <section className="sticky top-0 z-10 mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface/95 px-4 py-3 backdrop-blur">
      <div>
        <p className="font-body-md font-medium">应用规则 + DNS</p>
        <p className="font-body-sm text-body-sm text-on-surface-variant">{lastReload}</p>
      </div>
      <button
        type="button"
        disabled={busy}
        className="rounded-lg bg-secondary px-4 py-2 font-label-md text-label-md text-on-secondary disabled:opacity-40"
        onClick={onApply}
      >
        {busy ? "应用中…" : "一键生效"}
      </button>
      {hint && <p className="w-full font-body-sm text-body-sm text-on-surface-variant">{hint}</p>}
    </section>
  );
}