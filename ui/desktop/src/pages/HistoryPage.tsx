import { useEffect, useState, type ReactNode } from "react";
import { api, type DesktopAppInfo, type Status } from "../api";
import { changelogInlineParts, parseChangelog, type ChangelogCard } from "../lib/changelog";
import { formatCoreVersion } from "../lib/format";

const FALLBACK_CORE_COMPAT = "v1.19.x";

function dash(v?: string | null): string {
  const t = v?.trim();
  return t ? t : "—";
}

/** Display a version with a leading v, matching the polish changelog bar. */
function versionLabel(raw?: string | null): string {
  const t = dash(raw);
  if (t === "—") return t;
  if (/^v/i.test(t)) return t[0] === "V" ? `v${t.slice(1)}` : t;
  if (/^(mihomo|Mihomo)\b/.test(t)) return t;
  return `v${t}`;
}

function coreCompatLabel(app: DesktopAppInfo | null, status: Status | null): string {
  const locked = app?.core_compat?.trim();
  if (locked) return versionLabel(locked);
  const live = formatCoreVersion(status?.core.version);
  if (live) return versionLabel(live);
  return FALLBACK_CORE_COMPAT;
}

function InlineText({ text }: { text: string }) {
  return (
    <>
      {changelogInlineParts(text).map((part, i) => {
        if (part.kind === "code") {
          return (
            <code key={i} className="font-mono-sm text-mono-sm">
              {part.value}
            </code>
          );
        }
        if (part.kind === "strong") {
          return (
            <strong key={i} className="font-medium text-on-surface">
              {part.value}
            </strong>
          );
        }
        return <span key={i}>{part.value}</span>;
      })}
    </>
  );
}

function GroupBlock({ label, items }: { label: string; items: string[] }) {
  return (
    <div className="flex flex-col gap-1.5">
      <span className="inline-flex w-fit items-center rounded-lg border border-outline-variant bg-surface-container-low px-2 py-0.5 font-label-sm text-label-sm text-on-surface">
        {label}
      </span>
      <ul className="list-inside list-disc space-y-1 pl-1 font-body-sm text-body-sm text-on-surface-variant">
        {items.map((item, i) => (
          <li key={`${label}-${i}`}>
            <InlineText text={item} />
          </li>
        ))}
      </ul>
    </div>
  );
}

function CurrentVersionBadge() {
  return (
    <span className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-low px-2 py-0.5 font-label-sm text-label-sm text-secondary">
      <span
        className="material-symbols-outlined text-secondary"
        style={{ fontSize: 14, fontVariationSettings: "'FILL' 1" }}
        aria-hidden="true"
      >
        check_circle
      </span>
      当前版本
    </span>
  );
}

export function HistoryPage() {
  const [cards, setCards] = useState<ChangelogCard[]>([]);
  const [app, setApp] = useState<DesktopAppInfo | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    void api.desktopApp().then(setApp).catch(() => setApp(null));
    void api.status().then(setStatus).catch(() => setStatus(null));
  }, []);

  useEffect(() => {
    void fetch("/changelog.md")
      .then((r) => {
        if (!r.ok) throw new Error(String(r.status));
        return r.text();
      })
      .then((t) => {
        setCards(parseChangelog(t));
        setLoading(false);
      })
      .catch((e) => {
        setErr(e instanceof Error ? e.message : String(e));
        setLoading(false);
      });
  }, []);

  const version = versionLabel(app?.app_version);
  const compat = coreCompatLabel(app, status);

  let body: ReactNode = null;
  if (err) {
    body = (
      <p className="rounded-xl border border-danger/40 px-3 py-2 font-body-sm text-danger">
        无法加载 changelog：{err}
      </p>
    );
  } else if (loading) {
    body = <p className="font-body-sm text-on-surface-variant">加载更新记录…</p>;
  } else if (cards.length === 0) {
    body = <p className="font-body-sm text-on-surface-variant">暂无更新记录。</p>;
  }

  return (
    <div className="mx-auto flex max-w-[768px] flex-col gap-6">
      <header className="flex flex-col gap-2">
        <h1 className="font-headline-lg text-headline-lg text-on-surface">更新记录</h1>
        <p className="font-body-md text-body-md text-on-surface-variant">
          proxyctl 软件版本迭代与功能变更说明（仅展示本地版本记录，非网络访问历史）
        </p>
      </header>

      <section
        aria-label="当前版本摘要"
        className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3"
      >
        <div className="flex min-w-0 items-center gap-2.5">
          <span aria-hidden="true" className="h-2 w-2 shrink-0 rounded-full bg-secondary" />
          <p className="font-body-sm text-body-sm text-on-surface">
            当前安装版本：
            <span className="whitespace-nowrap font-mono-sm text-mono-sm font-medium text-primary">{version}</span>
            <span className="text-on-surface-variant"> · Mihomo 核心兼容 </span>
            <span className="whitespace-nowrap font-mono-sm text-mono-sm text-on-surface-variant">{compat}</span>
          </p>
        </div>
        <span className="shrink-0 rounded-lg border border-outline-variant bg-surface-container-low px-2 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
          本地记录
        </span>
      </section>

      {body}

      <section aria-label="版本迭代列表" className="flex flex-col gap-4">
        {cards.map((card, i) => (
          <article
            key={`${card.title}-${i}`}
            className="flex flex-col gap-4 rounded-xl border border-outline-variant bg-surface-container-lowest p-6"
          >
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-outline-variant pb-3">
              <div className="flex min-w-0 flex-wrap items-center gap-3">
                <h2 className="font-headline-sm text-headline-sm text-on-surface">
                  {card.headline || card.title}
                </h2>
                {i === 0 ? <CurrentVersionBadge /> : null}
              </div>
              {card.date ? (
                <p className="font-mono-sm text-mono-sm text-on-surface-variant">{card.date}</p>
              ) : null}
            </div>
            {card.groups.length === 0 ? (
              <p className="font-body-sm text-on-surface-variant">本条没有更多说明。</p>
            ) : (
              <div className="flex flex-col gap-4">
                {card.groups.map((g) => (
                  <GroupBlock key={g.kind} label={g.label} items={g.items} />
                ))}
              </div>
            )}
          </article>
        ))}
      </section>

      {!loading && !err && cards.length > 0 ? (
        <footer className="border-t border-outline-variant pt-4">
          <p className="text-center font-body-sm text-body-sm text-on-surface-variant">
            记录不含网络流量或访问历史
          </p>
        </footer>
      ) : null}
    </div>
  );
}
