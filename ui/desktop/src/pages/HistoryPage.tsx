import { useEffect, useState, type ReactNode } from "react";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge } from "../components/StatusBadge";
import { api, type DesktopAppInfo, type Status } from "../api";
import { changelogInlineParts, parseChangelog, type ChangelogCard } from "../lib/changelog";
import { formatCoreVersion } from "../lib/format";

const FALLBACK_CORE_COMPAT = "v1.19.x";

function dash(v?: string | null): string {
  const t = v?.trim();
  return t ? t : "—";
}

function coreCompatLabel(app: DesktopAppInfo | null, status: Status | null): string {
  const locked = app?.core_compat?.trim();
  if (locked) return locked;
  const live = formatCoreVersion(status?.core.version);
  if (live) return live;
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
    <div className="mt-4">
      <p className="mb-1.5 inline-flex rounded-md bg-surface-container px-1.5 py-0.5 font-label-sm text-label-sm text-on-surface-variant">
        {label}
      </p>
      <ul className="list-disc space-y-1 pl-5 font-body-sm text-body-sm text-on-surface-variant">
        {items.map((item, i) => (
          <li key={`${label}-${i}`}>
            <InlineText text={item} />
          </li>
        ))}
      </ul>
    </div>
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

  const version = dash(app?.app_version);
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
    <div>
      <StitchLayout
        icon="history"
        title="更新记录"
        subtitle="proxyctl 软件版本迭代与功能变更说明（仅展示本地版本记录，非网络访问历史）。"
      />

      <section className="mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface-container-low px-4 py-3">
        <p className="flex items-center gap-2 font-body-sm text-body-sm text-on-surface">
          <span className="h-1.5 w-1.5 rounded-full bg-secondary" />
          当前安装版本：<span className="font-mono-sm text-mono-sm">{version}</span>
          <span className="text-on-surface-variant">· Mihomo 核心兼容 {compat}</span>
        </p>
        <span className="rounded-md border border-outline-variant px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant">
          本地记录
        </span>
      </section>

      {body}

      <div className="space-y-4">
        {cards.map((card, i) => (
          <article
            key={`${card.title}-${i}`}
            className="rounded-xl border border-outline-variant bg-surface-container-low p-5"
          >
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="font-headline-sm text-headline-sm text-on-surface">
                  {card.headline || card.title}
                </h2>
                {i === 0 ? <StatusBadge tone="current" label="当前版本" /> : null}
              </div>
              {card.date ? (
                <p className="font-body-sm text-body-sm text-on-surface-variant">{card.date}</p>
              ) : null}
            </div>
            {card.groups.length === 0 ? (
              <p className="mt-3 font-body-sm text-on-surface-variant">本条没有更多说明。</p>
            ) : (
              card.groups.map((g) => <GroupBlock key={g.kind} label={g.label} items={g.items} />)
            )}
          </article>
        ))}
      </div>

      {!loading && !err && cards.length > 0 ? (
        <p className="mt-8 border-t border-outline-variant pt-4 text-center font-body-sm text-body-sm text-on-surface-variant">
          版本记录仅用于本地软件更新参考，不包含任何网络流量或访问历史数据
        </p>
      ) : null}
    </div>
  );
}
