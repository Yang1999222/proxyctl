import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { ChainMapPanel } from "../components/ChainMapPanel";
import { StatusBadge } from "../components/StatusBadge";
import {
  api,
  type ChainMapResponse,
  type ConnectionRow,
  type ConnectionsSnapshot,
  type Status,
} from "../api";
import { formatBytes, formatCoreVersion } from "../lib/format";
import {
  connectionChainLabel,
  connectionDestination,
  connectionMatchesQuery,
  connectionRuleExit,
  connectionTransport,
  formatDuration,
  formatStartTime,
} from "../lib/connections";

export function ConnectionsPage() {
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState(false);
  const [snap, setSnap] = useState<ConnectionsSnapshot | null>(null);
  const [chainMap, setChainMap] = useState<ChainMapResponse | null>(null);
  const [connErr, setConnErr] = useState("");
  const [startErr, setStartErr] = useState("");
  const [copied, setCopied] = useState(false);
  const [query, setQuery] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [now, setNow] = useState(() => Date.now());

  const refresh = useCallback(async () => {
    setStatus(await api.status());
    try {
      setChainMap(await api.chainMap());
    } catch {
      setChainMap(null);
    }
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
    void refresh().catch(() => setStatus(null));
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

  useEffect(() => {
    if (filtered.length === 0) {
      setSelectedId(null);
      return;
    }
    if (!selectedId || !filtered.some((c) => c.id === selectedId)) {
      setSelectedId(filtered[0].id);
    }
  }, [filtered, selectedId]);

  const selected: ConnectionRow | undefined = filtered.find((c) => c.id === selectedId);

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
        subtitle="当前活跃连接列表与实时会话详情。完整 IP 与进程路径不会出现在此页。"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() => {
                void refresh();
                void refreshConnections();
              }}
            >
              刷新
            </button>
            {alive && rows.length > 0 && (
              <button
                type="button"
                disabled={busy}
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md text-danger hover:bg-surface-container-high disabled:opacity-40"
                onClick={() => {
                  setBusy(true);
                  void api
                    .closeAllConnections()
                    .then(() => refreshConnections())
                    .finally(() => setBusy(false));
                }}
              >
                断开全部
              </button>
            )}
          </div>
        }
      />

      {!alive && (
        <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
          <p className="font-body-md text-body-md font-medium">核心未运行</p>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
            混合端口尚未监听，活动连接表为空。先启动核心，再把应用流量发到本机 mixed 端口。无链路时出站保持 REJECT，不会改走直连。
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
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
              前往概览
            </Link>
          </div>
          {startErr && (
            <p className="mt-3 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{startErr}</p>
          )}
        </section>
      )}

      {alive && connErr && (
        <section className="mb-6 rounded-xl border border-danger/30 bg-danger/5 p-5">
          <p className="font-body-md text-body-md font-medium text-danger">加载失败</p>
          <p className="mt-2 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{connErr}</p>
          <div className="mt-3 flex flex-wrap gap-2">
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
              前往诊断
            </Link>
          </div>
        </section>
      )}

      {alive && !connErr && (
        <section className="mb-6">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <label className="relative min-w-[240px] flex-1">
              <span className="sr-only">搜索连接</span>
              <input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索目标域名、规则或链路…"
                className="w-full rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-sm text-body-sm outline-none focus:border-primary"
              />
            </label>
            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge tone="ok" label="核心运行中" />
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                当前 {filtered.length} 条活跃连接
                {snap ? ` · ↓ ${formatBytes(snap.downloadTotal)} · ↑ ${formatBytes(snap.uploadTotal)}` : ""}
              </p>
            </div>
          </div>

          {rows.length === 0 && !connErr && (
            <div className="rounded-lg border border-outline-variant bg-surface p-4">
              <p className="font-body-md text-body-md font-medium">暂无活动连接</p>
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
                把浏览器或应用的 SOCKS5 / HTTP 代理设为 127.0.0.1:{status?.port ?? "—"}，流量才会出现在此表。需要带认证的地址时，点击复制代理地址；凭据只在这次显式点击后返回。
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
            <div className="rounded-lg border border-outline-variant bg-surface p-4">
              <p className="font-body-md text-body-md font-medium">没有匹配的连接</p>
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">试试目标域名、规则或链路名称。</p>
            </div>
          )}

          {filtered.length > 0 && (
            <div className="overflow-x-auto rounded-lg border border-outline-variant">
              <table className="w-full min-w-[760px] text-left font-body-sm text-body-sm">
                <thead className="border-b border-outline-variant bg-surface-container text-on-surface-variant">
                  <tr>
                    <th className="px-3 py-2 font-label-md text-label-md">目标地址 / 域名</th>
                    <th className="px-3 py-2 font-label-md text-label-md">规则与出口</th>
                    <th className="px-3 py-2 font-label-md text-label-md">传输</th>
                    <th className="px-3 py-2 font-label-md text-label-md">上传 / 下载</th>
                    <th className="px-3 py-2 font-label-md text-label-md">时长</th>
                    <th className="px-3 py-2 font-label-md text-label-md">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-outline-variant">
                  {filtered.map((c) => {
                    const active = c.id === selectedId;
                    return (
                      <tr
                        key={c.id}
                        className={`cursor-pointer hover:bg-surface-container-low ${active ? "bg-surface-container-low" : ""}`}
                        onClick={() => setSelectedId(c.id)}
                      >
                        <td className="max-w-[220px] truncate px-3 py-2 font-mono-md text-mono-md">
                          {connectionDestination(c)}
                        </td>
                        <td className="max-w-[220px] truncate px-3 py-2 text-on-surface-variant">
                          {connectionRuleExit(c)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2 font-mono-md text-mono-md">
                          {connectionTransport(c)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2 font-mono-md text-mono-md text-on-surface-variant">
                          {formatBytes(c.upload)} / {formatBytes(c.download)}
                        </td>
                        <td className="whitespace-nowrap px-3 py-2 font-mono-md text-mono-md">
                          {formatDuration(c.start, now)}
                        </td>
                        <td className="px-3 py-2">
                          <div className="flex flex-wrap gap-2">
                            <button
                              type="button"
                              className="rounded-lg border border-outline-variant px-2 py-1 font-label-sm text-label-sm hover:bg-surface-container-high"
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
                              className="rounded-lg border border-outline-variant px-2 py-1 font-label-sm text-label-sm text-danger hover:bg-surface-container-high disabled:opacity-40"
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
                <h2 className="font-headline-sm text-headline-sm">连接详情：{connectionDestination(selected)}</h2>
                <button
                  type="button"
                  disabled={busy}
                  className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md text-danger hover:bg-surface-container-high disabled:opacity-40"
                  onClick={() => void closeConn(selected.id)}
                >
                  断开此连接
                </button>
              </div>
              <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                <DetailItem label="会话 ID" value={selected.id} />
                <DetailItem label="网络类型" value={connectionTransport(selected)} />
                <DetailItem label="命中规则" value={selected.rulePayload || selected.rule || "—"} />
                <DetailItem label="实际出口链路" value={connectionChainLabel(selected)} />
                <DetailItem label="建立时间" value={formatStartTime(selected.start)} />
                <DetailItem label="时长" value={formatDuration(selected.start, now)} />
              </dl>
            </section>
          )}
        </section>
      )}

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="font-body-md text-body-md font-medium">混合端口</p>
            <code className="mt-1 block font-mono-md text-mono-md">
              127.0.0.1:{status?.port ?? "—"}
            </code>
            <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
              {formatCoreVersion(status?.core.version) || "—"}
            </p>
          </div>
          <StatusBadge tone={alive ? "ok" : "idle"} label={alive ? "核心运行中" : "已停止"} />
        </div>
        <div className="mt-4 flex flex-wrap gap-2">
          {alive && (
            <button
              type="button"
              className="rounded-lg bg-primary-container px-4 py-2 font-label-md text-label-md text-on-primary"
              onClick={() => void copyProxyURL()}
            >
              {copied ? "已复制" : "复制 socks5h URL"}
            </button>
          )}
          {!alive ? (
            <button
              type="button"
              disabled={busy}
              className="rounded-lg border border-outline-variant px-4 py-2 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-40"
              onClick={() => void startCore()}
            >
              启动核心
            </button>
          ) : (
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-4 py-2 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() => void api.stop().then(refresh)}
            >
              停止核心
            </button>
          )}
        </div>
        {startErr && alive && (
          <p className="mt-3 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{startErr}</p>
        )}
      </section>

      <section className="rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-3 font-headline-sm text-headline-sm">Chain Map</h2>
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          当前 dialer-proxy 路径与活动连接的 proxy 链对照。
        </p>
        <ChainMapPanel data={chainMap} />
      </section>
    </div>
  );
}

function DetailItem({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="font-label-md text-label-md text-on-surface-variant">{label}</dt>
      <dd className="mt-1 break-all font-mono-md text-mono-md text-on-surface">{value}</dd>
    </div>
  );
}
