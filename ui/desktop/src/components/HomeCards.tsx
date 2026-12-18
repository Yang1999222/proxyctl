import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { formatCoreVersion } from "../lib/format";
import type { Status } from "../api";

export function PowerCard({
  alive,
  busy,
  version,
  revision,
  onStart,
  onStop,
}: {
  alive: boolean;
  busy: boolean;
  version?: string;
  revision?: number;
  onStart: () => void;
  onStop: () => void;
}) {
  const ver = formatCoreVersion(version);
  return (
    <section className="mb-8 rounded-xl border border-outline-variant bg-surface-container-low p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="font-label-md text-label-md text-on-surface-variant">系统状态</p>
          <p className="mt-1 flex items-center gap-2 font-headline-md text-headline-md text-on-surface">
            <span
              className={`h-2.5 w-2.5 rounded-full ${alive ? "bg-secondary" : "bg-outline"}`}
            />
            {alive ? "核心运行中" : "核心已停止"}
          </p>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
            {ver ? `版本 ${ver}` : "—"}
            {revision != null && ` · revision ${revision}`}
          </p>
        </div>
        <button
          type="button"
          disabled={busy}
          onClick={() => (alive ? onStop() : onStart())}
          className={[
            "min-w-[120px] rounded-lg px-4 py-2.5 font-label-md text-label-md transition-colors disabled:opacity-40",
            alive
              ? "border border-outline-variant bg-surface text-on-surface hover:bg-surface-container"
              : "bg-primary-container text-on-primary hover:bg-primary",
          ].join(" ")}
        >
          {alive ? "停止核心" : "启动核心"}
        </button>
      </div>
    </section>
  );
}

export function HomeCardGrid({
  status,
  sourceCount,
  checkMs,
  busy,
  alive,
  onTest,
  onApply,
  onCopyProxyURL,
}: {
  status: Status | null;
  sourceCount: number;
  checkMs: string;
  busy: boolean;
  alive: boolean;
  onTest: () => void;
  onApply: () => void;
  onCopyProxyURL: () => void;
}) {
  const selectedName =
    (status as { selected_node?: { name: string; type: string } })?.selected_node?.name ?? "未选择";
  const selectedType =
    (status as { selected_node?: { name: string; type: string } })?.selected_node?.type ?? "";

  return (
    <div className="mb-10 grid gap-3 sm:grid-cols-2">
      <DashCard title="当前代理" icon="hub" action={<LinkTo to="/nodes">更换</LinkTo>}>
        <p className="font-title-lg text-title-lg text-on-surface">{selectedName}</p>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {selectedType && <TypeBadge>{selectedType}</TypeBadge>}
          {checkMs && (
            <span className="font-body-sm text-body-sm text-on-surface-variant">{checkMs}</span>
          )}
        </div>
        <button
          type="button"
          disabled={busy || !alive}
          className="mt-3 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container disabled:opacity-40"
          onClick={onTest}
        >
          延迟测试
        </button>
      </DashCard>

      <DashCard title="订阅" icon="dns" action={<LinkTo to="/sources">管理</LinkTo>}>
        <p className="font-title-lg text-title-lg text-on-surface">{sourceCount} 个来源</p>
        <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
          拉取后记得应用配置并启动核心
        </p>
        <button
          type="button"
          disabled={busy}
          className="mt-3 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container disabled:opacity-40"
          onClick={onApply}
        >
          应用配置
        </button>
      </DashCard>

      <DashCard title="混合端口" icon="lan">
        <code className="block select-all font-mono-md text-mono-md text-on-surface">
          127.0.0.1:{status?.port ?? "—"}
        </code>
        {alive && (
          <button
            type="button"
            className="mt-3 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container"
            onClick={onCopyProxyURL}
          >
            复制 socks5h URL
          </button>
        )}
      </DashCard>

      <DashCard title="运行模式" icon="router">
        <p className="font-title-lg text-title-lg text-on-surface">全局 · 单跳</p>
        <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
          P0：MATCH → ROUTE，无规则/TUN（对标 Clash 全局模式简化版）
        </p>
      </DashCard>
    </div>
  );
}

function DashCard({
  title,
  icon,
  action,
  children,
}: {
  title: string;
  icon: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="rounded-xl border border-outline-variant bg-surface p-4">
      <div className="mb-3 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-on-surface-variant">
          <span className="material-symbols-outlined text-[18px]">{icon}</span>
          <span className="font-label-md text-label-md font-medium">{title}</span>
        </div>
        {action}
      </div>
      {children}
    </div>
  );
}

function LinkTo({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link
      to={to}
      className="rounded-lg px-2 py-1 font-label-md text-label-md text-secondary hover:bg-surface-container"
    >
      {children}
    </Link>
  );
}

function TypeBadge({ children }: { children: ReactNode }) {
  return (
    <span className="rounded-lg bg-surface-container px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
      {children}
    </span>
  );
}