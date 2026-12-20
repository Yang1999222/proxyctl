import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge } from "../components/StatusBadge";
import { api, type ConnectionRow, type ConnectionsSnapshot, type Status } from "../api";
import { formatBytes } from "../lib/format";
import {
  connectionChainLabel,
  connectionDestination,
  connectionExitIsReject,
  connectionExitLabel,
  connectionMatchesQuery,
  connectionRuleLabel,
  connectionTransport,
  formatDuration,
  formatStartTime,
} from "../lib/connections";

export function ConnectionsPage() {
  const [status, setStatus] = useState<Status | null>(null);
  const [statusReady, setStatusReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [snap, setSnap] = useState<ConnectionsSnapshot | null>(null);
  const [connErr, setConnErr] = useState("");
  const [startErr, setStartErr] = useState("");
  const [copied, setCopied] = useState(false);
  const [query, setQuery] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [now, setNow] = useState(() => Date.now());

  const refresh = useCallback(async () => {
    setStatus(await api.status());
    setStatusReady(true);
  }, []);

  const refreshConnections = useCallback(async () => {
    if (!status?.core.controller_alive) {
      setSnap(null);
      return;
    }
    try {
      setConnErr("");
      setSnap(await api.connections());
    } catch (e) {
      setSnap(null);
      setConnErr(e instanceof Error ? e.message : String(e));
    }
  }, [status?.core.controller_alive]);

  useEffect(() => {
    void refresh().catch(() => {
      setStatus(null);
      setStatusReady(true);
    });
  }, [refresh]);

  useEffect(() => {
    void refreshConnections();
    if (!status?.core.controller_alive) return;
    const t = setInterval(() => void refreshConnections(), 3000);
    return () => clearInterval(t);
  }, [status?.core.controller_alive, refreshConnections]);

  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  const alive = !!status?.core.controller_alive;
  const rows = snap?.connections ?? [];
  const filtered = useMemo(
    () => rows.filter((c) => connectionMatchesQuery(c, query)),
    [rows, query],
  );

  const selectedIdInView =
    selectedId && filtered.some((c) => c.id === selectedId)
      ? selectedId
      : (filtered[0]?.id ?? null);
  const selected: ConnectionRow | undefined = filtered.find((c) => c.id === selectedIdInView);
  const loadingConnections = alive && !connErr && snap === null;
  const portLabel = status?.port != null ? String(status.port) : "—";

  async function closeConn(id: string) {
    setBusy(true);
    try {
      await api.closeConnection(id);
      await refreshConnections();
    } finally {
      setBusy(false);
    }
  }

  async function startCore() {
    setBusy(true);
    setStartErr("");
    try {
      await api.start();
      setConnErr("");
      await refresh();
    } catch (e) {
      setStartErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function copyProxyURL() {
    const url = await api.proxyURL();
    await navigator.clipboard.writeText(url);
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1600);
  }

  return (
    <div>
      <StitchLayout
        icon="device_hub"
        title="连接"
        subtitle="当前活跃连接列表与实时会话详情（仅展示当前可获取的实时数据）。完整 IP 与进程路径不会出现在此页。"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() => {
                void refresh();
                void refreshConnections();
              }}
            >
              <span className="material-symbols-outlined text-[16px]" aria-hidden>
                refresh
              </span>
              刷新
            </button>
            {alive && (
              <button
                type="button"
                disabled={busy || rows.length === 0}
                className="inline-flex items-center gap-1.5 rounded-lg border border-danger/30 px-3 py-1.5 font-label-md text-label-md text-danger hover:bg-danger/5 disabled:opacity-40"
                onClick={() => {
                  setBusy(true);
                  void api
                    .closeAllConnections()
                    .then(() => refreshConnections())
                    .finally(() => setBusy(false));
                }}
              >
                <span className="material-symbols-outlined text-[16px]" aria-hidden>
                  link_off
                </span>
                断开全部
              </button>
            )}
          </div>
        }
      />

      {statusReady && alive && !connErr && (
        <section className="mb-6">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <label className="relative min-w-[240px] max-w-xl flex-1">
              <span className="sr-only">搜索连接</span>
              <span
                className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 material-symbols-outlined text-[18px] text-outline"
                aria-hidden
              >
                search
              </span>
              <input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索目标域名、规则或链路…"
                className="w-full rounded-lg border border-outline-variant bg-surface py-2 pl-10 pr-3 font-body-sm text-body-sm outline-none focus:border-primary"
              />
            </label>
            <div className="inline-flex items-center gap-2 rounded-full border border-outline-variant bg-surface px-3 py-1">
              <StatusBadge tone="ok" label="核心运行中" />
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                127.0.0.1:{portLabel} · 当前 {filtered.length} 条活跃连接
              </p>
            </div>
          </div>

          {loadingConnections && (
            <div className="rounded-xl border border-outline-variant bg-surface px-4 py-4">
              <p className="font-body-md text-body-md font-medium">加载中</p>
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
                正在从本机控制面读取活动连接。
              </p>
            </div>
          )}

          {snap && rows.length === 0 && (
            <div className="rounded-xl border border-outline-variant bg-surface px-4 py-4">
              <p className="font-body-md text-body-md font-medium">暂无活动连接</p>
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
                把浏览器或应用的 SOCKS5 / HTTP 代理设为 127.0.0.1:{portLabel}
                ，流量才会出现在此表。需要带认证的地址时，点击复制代理地址；凭据只在这次显式点击后返回。
              </p>
              <button
                type="button"
                className="mt-3 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
                onClick={() => void copyProxyURL()}
              >
                {copied ? "已复制代理地址" : "复制代理地址"}
              </button>
            </div>
          )}

          {rows.length > 0 && filtered.length === 0 && (
            <div className="rounded-xl border border-outline-variant bg-surface px-4 py-4">
              <p className="font-body-md text-body-md font-medium">没有匹配的连接</p>
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">试试目标域名、规则或链路名称。</p>
            </div>
          )}

          {filtered.length > 0 && (
            <div className="overflow-x-auto rounded-xl border border-outline-variant bg-surface">
              <table className="w-full min-w-[760px] text-left font-body-sm text-body-sm">
                <thead className="border-b border-outline-variant bg-surface-container text-on-surface-variant">
                  <tr>
                    <th className="px-3 py-2.5 font-label-md text-label-md">目标</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">规则与出口</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">传输</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">上传/下载</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">时长</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-outline-variant">
                  {filtered.map((c) => {
                    const reject = connectionExitIsReject(c);
                    return (
                      <tr
                        key={c.id}
                        className={`cursor-pointer hover:bg-surface-container-low ${c.id === selectedIdInView ? "bg-surface-container-low" : ""}`}
                        onClick={() => setSelectedId(c.id)}
                      >
                        <td className="max-w-[220px] truncate px-3 py-2.5 font-mono-md text-mono-md">
                          {connectionDestination(c)}
                        </td>
                        <td className="max-w-[240px] truncate px-3 py-2.5 text-on-surface-variant">
                          <RuleExitLabel row={c} reject={reject} />
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 font-mono-md text-mono-md">
                          {connectionTransport(c)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 font-mono-md text-mono-md text-on-surface-variant">
                          {formatBytes(c.upload)} / {formatBytes(c.download)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2.5 font-mono-md text-mono-md">
                          {formatDuration(c.start, now)}
                        </td>
                        <td className="px-3 py-2.5">
                          <div className="flex flex-wrap gap-2">
                            <button
                              type="button"
                              className="font-label-sm text-label-sm text-on-surface-variant hover:text-on-surface"
                              onClick={(e) => {
                                e.stopPropagation();
                                setSelectedId(c.id);
                              }}
                            >
                              详情
                            </button>
                            <button
                              type="button"
                              disabled={busy}
                              className="font-label-sm text-label-sm text-danger hover:underline disabled:opacity-40"
                              onClick={(e) => {
                                e.stopPropagation();
                                void closeConn(c.id);
                              }}
                            >
                              断开
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}

          {selected && (
            <section className="mt-4 rounded-xl border border-outline-variant bg-surface p-5">
              <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
                <h2 className="flex items-center gap-2 font-headline-sm text-headline-sm">
                  <span className="material-symbols-outlined text-[20px] text-on-surface-variant" aria-hidden>
                    lan
                  </span>
                  连接详情：{connectionDestination(selected)}
                </h2>
                <button
                  type="button"
                  disabled={busy}
                  className="rounded-lg border border-danger/30 px-3 py-1.5 font-label-md text-label-md text-danger hover:bg-danger/5 disabled:opacity-40"
                  onClick={() => void closeConn(selected.id)}
                >
                  断开此连接
                </button>
              </div>
              <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                <DetailItem label="会话 ID" value={selected.id} />
                <DetailItem label="网络类型" value={connectionTransport(selected)} />
                <DetailItem label="命中规则" value={connectionRuleLabel(selected) || "—"} />
                <DetailItem
                  label="实际出口链路"
                  value={connectionChainLabel(selected)}
                  danger={connectionExitIsReject(selected)}
                />
                <DetailItem label="建立时间" value={formatStartTime(selected.start)} />
                <DetailItem label="时长" value={formatDuration(selected.start, now)} />
              </dl>
            </section>
          )}
        </section>
      )}

      {statusReady && !alive && (
        <EmptyStateCard
          icon="link_off"
          title="核心未运行"
          detail="Mihomo 核心未运行，无法获取连接列表。无链路时出站保持 MATCH,REJECT，不会改走直连。"
          actions={
            <>
              <button
                type="button"
                disabled={busy}
                className="rounded-lg bg-secondary px-3 py-1.5 font-label-md text-label-md text-on-secondary disabled:opacity-40"
                onClick={() => void startCore()}
              >
                启动核心
              </button>
              <Link
                to="/overview"
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              >
                前往「概览」启动核心
              </Link>
            </>
          }
        >
          {startErr && (
            <p className="mt-3 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{startErr}</p>
          )}
        </EmptyStateCard>
      )}

      {statusReady && alive && connErr && (
        <EmptyStateCard
          icon="info"
          title="无连接 / 加载中 / 获取失败"
          detail={`控制面接口不可达或获取失败，无法展示连接列表。可点击「重试」或前往「诊断」排查。${connErr ? ` ${connErr}` : ""}`}
          actions={
            <>
              <button
                type="button"
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
                onClick={() => void refreshConnections()}
              >
                重试
              </button>
              <Link
                to="/diagnostics"
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              >
                前往「诊断」
              </Link>
            </>
          }
        />
      )}

      {!statusReady && (
        <div className="mb-6 rounded-xl border border-outline-variant bg-surface px-4 py-4">
          <p className="font-body-md text-body-md font-medium">加载中</p>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">正在读取核心状态。</p>
        </div>
      )}

      {statusReady && alive && !connErr && (
        <section className="mt-8">
          <h2 className="mb-3 font-label-md text-label-md text-on-surface-variant">状态边界与异常恢复说明</h2>
          <div className="space-y-3">
            <EmptyStateCard
              icon="link_off"
              title="核心未运行"
              detail="Mihomo 核心未运行，无法获取连接列表。"
              muted
              actions={
                <Link
                  to="/overview"
                  className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
                >
                  前往「概览」启动核心
                </Link>
              }
            />
            <EmptyStateCard
              icon="info"
              title="无连接 / 加载中 / 获取失败"
              detail="无活跃会话时展示空列表提示；刷新期间展示加载中状态；若控制面接口不可达导致获取失败，可点击「重试」或前往「诊断」排查。"
              muted
            />
          </div>
        </section>
      )}
    </div>
  );
}

function RuleExitLabel({ row, reject }: { row: ConnectionRow; reject: boolean }) {
  const rule = connectionRuleLabel(row);
  const exit = connectionExitLabel(row);
  if (!rule && !exit) return <>—</>;
  return (
    <>
      {rule || "—"}
      {exit ? " → " : ""}
      {exit ? <span className={reject ? "font-medium text-danger" : ""}>{exit}</span> : null}
    </>
  );
}

function EmptyStateCard({
  icon,
  title,
  detail,
  actions,
  muted,
  children,
}: {
  icon: string;
  title: string;
  detail: string;
  actions?: ReactNode;
  muted?: boolean;
  children?: ReactNode;
}) {
  return (
    <section
      className={`mb-6 flex flex-wrap items-start justify-between gap-3 rounded-xl border border-outline-variant px-4 py-4 ${
        muted ? "bg-surface-container-low" : "bg-surface"
      }`}
    >
      <div className="min-w-[240px] flex-1">
        <p className="flex items-center gap-2 font-body-md text-body-md font-medium">
          <span className="material-symbols-outlined text-[18px] text-on-surface-variant" aria-hidden>
            {icon}
          </span>
          {title}
        </p>
        <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">{detail}</p>
        {children}
      </div>
      {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
    </section>
  );
}

function DetailItem({ label, value, danger }: { label: string; value: string; danger?: boolean }) {
  return (
    <div>
      <dt className="font-label-md text-label-md text-on-surface-variant">{label}</dt>
      <dd className={`mt-1 break-all font-mono-md text-mono-md ${danger ? "text-danger" : "text-on-surface"}`}>{value}</dd>
    </div>
  );
}
