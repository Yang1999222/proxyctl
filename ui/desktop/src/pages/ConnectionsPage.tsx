import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { api, type ConnectionRow, type ConnectionsSnapshot, type Status } from "../api";
import {
  connectionChainLabel,
  connectionDestination,
  connectionExitIsReject,
  connectionProtocol,
} from "../lib/connections";

export function ConnectionsPage() {
  const [status, setStatus] = useState<Status | null>(null);
  const [statusReady, setStatusReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [snap, setSnap] = useState<ConnectionsSnapshot | null>(null);
  const [connErr, setConnErr] = useState("");
  const [startErr, setStartErr] = useState("");
  const [copied, setCopied] = useState(false);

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

  const alive = !!status?.core.controller_alive;
  const rows = snap?.connections ?? [];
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

  async function closeAll() {
    setBusy(true);
    try {
      await api.closeAllConnections();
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

  const countLabel = useMemo(() => {
    if (!alive) return "活跃连接";
    if (loadingConnections) return "活跃连接 · 加载中";
    return `活跃连接 · ${rows.length}`;
  }, [alive, loadingConnections, rows.length]);

  return (
    <div>
      <StitchLayout
        icon="device_hub"
        title="连接"
        subtitle="完整 IP 与本地路径不会出现在此页。"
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
                onClick={() => void closeAll()}
              >
                断开全部
              </button>
            )}
          </div>
        }
      />

      {statusReady && alive && !connErr && (
        <section className="mb-6">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
            <p className="font-body-md text-body-md text-on-surface">{countLabel}</p>
            <p className="font-body-sm text-body-sm text-on-surface-variant">127.0.0.1:{portLabel}</p>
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
              <p className="font-body-md text-body-md font-medium">当前没有活跃连接</p>
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
                把浏览器或应用的 SOCKS5 / HTTP 代理设为 127.0.0.1:{portLabel}
                。需要带认证的地址时，点击复制代理地址；凭据只在这次显式点击后返回。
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

          {rows.length > 0 && (
            <div className="overflow-x-auto rounded-xl border border-outline-variant bg-surface">
              <table className="w-full min-w-[640px] text-left font-body-sm text-body-sm">
                <thead className="border-b border-outline-variant bg-surface-container text-on-surface-variant">
                  <tr>
                    <th className="px-3 py-2.5 font-label-md text-label-md">目标</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">协议</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">链路</th>
                    <th className="px-3 py-2.5 font-label-md text-label-md">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-outline-variant">
                  {rows.map((c) => (
                    <ConnectionTableRow
                      key={c.id}
                      row={c}
                      busy={busy}
                      onClose={() => void closeConn(c.id)}
                    />
                  ))}
                </tbody>
              </table>
            </div>
          )}

          <div className="mt-4">
            <Link
              to="/diagnostics"
              className="inline-flex rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
            >
              检查连接
            </Link>
          </div>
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
    </div>
  );
}

function ConnectionTableRow({
  row,
  busy,
  onClose,
}: {
  row: ConnectionRow;
  busy: boolean;
  onClose: () => void;
}) {
  const reject = connectionExitIsReject(row);
  return (
    <tr className="hover:bg-surface-container-low">
      <td className="max-w-[280px] truncate px-3 py-2.5 font-mono-md text-mono-md">
        {connectionDestination(row)}
      </td>
      <td className="whitespace-nowrap px-3 py-2.5 font-mono-md text-mono-md">{connectionProtocol(row)}</td>
      <td
        className={`max-w-[240px] truncate px-3 py-2.5 ${reject ? "font-medium text-danger" : "text-on-surface-variant"}`}
      >
        {connectionChainLabel(row)}
      </td>
      <td className="px-3 py-2.5">
        <button
          type="button"
          disabled={busy}
          className="font-label-sm text-label-sm text-danger hover:underline disabled:opacity-40"
          onClick={onClose}
        >
          断开
        </button>
      </td>
    </tr>
  );
}

function EmptyStateCard({
  icon,
  title,
  detail,
  actions,
  children,
}: {
  icon: string;
  title: string;
  detail: string;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <section className="mb-6 flex flex-wrap items-start justify-between gap-3 rounded-xl border border-outline-variant bg-surface px-4 py-4">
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
