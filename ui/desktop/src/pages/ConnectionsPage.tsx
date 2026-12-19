import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { ChainMapPanel } from "../components/ChainMapPanel";
import { StatusBadge } from "../components/StatusBadge";
import {
  api,
  type ChainMapResponse,
  type ConnectionsSnapshot,
  type DelayResult,
  type Status,
} from "../api";
import { formatBytes, formatCoreVersion, formatDelayLabel } from "../lib/format";

export function ConnectionsPage() {
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState(false);
  const [checkOut, setCheckOut] = useState<DelayResult | null>(null);
  const [snap, setSnap] = useState<ConnectionsSnapshot | null>(null);
  const [chainMap, setChainMap] = useState<ChainMapResponse | null>(null);
  const [connErr, setConnErr] = useState("");
  const [startErr, setStartErr] = useState("");
  const [copied, setCopied] = useState(false);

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

  const alive = !!status?.core.controller_alive;
  const delay = checkOut ? formatDelayLabel(checkOut) : null;
  const egressIp = checkOut?.egress_ip;

  async function runCheck() {
    setBusy(true);
    try {
      setCheckOut(await api.check("https://api.ipify.org?format=json"));
    } finally {
      setBusy(false);
    }
  }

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

  const rows = snap?.connections ?? [];

  return (
    <div>
      <StitchLayout
        icon="device_hub"
        title="连接"
        subtitle="本机 mixed 端口、实时活动连接与出口检测。"
      />

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <h2 className="mb-3 font-headline-sm text-headline-sm">Chain Map（P3.1）</h2>
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          对标 LumaRoute：当前 dialer-proxy 路径与活动连接的 proxy 链对照。
        </p>
        <ChainMapPanel data={chainMap} />
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="font-body-md text-body-md font-medium">混合端口</p>
            <code className="mt-1 block font-mono-md text-mono-md">
              127.0.0.1:{status?.port ?? "—"}
            </code>
            <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
              {formatCoreVersion(status?.core.version) || "—"} · 用户 {status?.user ?? "—"}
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
        {startErr && (
          <p className="mt-3 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{startErr}</p>
        )}
      </section>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-headline-sm text-headline-sm">活动连接</h2>
          <div className="flex flex-wrap items-center gap-2">
            {snap && (
              <p className="font-body-sm text-body-sm text-on-surface-variant">
                共 {rows.length} · ↓ {formatBytes(snap.downloadTotal)} · ↑ {formatBytes(snap.uploadTotal)}
              </p>
            )}
            {alive && rows.length > 0 && (
              <button
                type="button"
                disabled={busy}
                className="rounded-lg border border-outline-variant px-2 py-1 font-label-md text-label-md text-danger hover:bg-surface-container-high disabled:opacity-40"
                onClick={() => {
                  setBusy(true);
                  void api
                    .closeAllConnections()
                    .then(() => refreshConnections())
                    .finally(() => setBusy(false));
                }}
              >
                关闭全部
              </button>
            )}
          </div>
        </div>

        {!alive && (
          <div className="rounded-lg border border-outline-variant bg-surface p-4">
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
          </div>
        )}

        {alive && connErr && (
          <div className="mb-3 rounded-lg border border-danger/30 bg-danger/5 p-4">
            <p className="font-body-md text-body-md font-medium text-danger">加载失败</p>
            <p className="mt-2 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{connErr}</p>
            <button
              type="button"
              className="mt-3 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() => void refreshConnections()}
            >
              重试
            </button>
          </div>
        )}

        {alive && rows.length === 0 && !connErr && (
          <div className="rounded-lg border border-outline-variant bg-surface p-4">
            <p className="font-body-md text-body-md font-medium">暂无活动连接</p>
            <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
              把浏览器或应用的 SOCKS5 / HTTP 代理设为 127.0.0.1:{status?.port ?? "—"}，流量才会出现在此表。需要带认证的地址时，点击复制代理地址；凭据只在这次显式点击后返回。
            </p>
            {alive && (
              <button
                type="button"
                className="mt-3 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
                onClick={() => void copyProxyURL()}
              >
                {copied ? "已复制代理地址" : "复制代理地址"}
              </button>
            )}
          </div>
        )}

        {rows.length > 0 && (
          <div className="overflow-x-auto rounded-lg border border-outline-variant">
            <table className="w-full min-w-[640px] text-left font-body-sm text-body-sm">
              <thead className="border-b border-outline-variant bg-surface-container text-on-surface-variant">
                <tr>
                  <th className="px-3 py-2 font-label-md text-label-md">目标</th>
                  <th className="px-3 py-2 font-label-md text-label-md">链路</th>
                  <th className="px-3 py-2 font-label-md text-label-md">流量</th>
                  <th className="px-3 py-2 font-label-md text-label-md" />
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant">
                {rows.map((c) => {
                  const host =
                    c.metadata?.host ||
                    c.metadata?.destinationIP ||
                    "—";
                  const port = c.metadata?.destinationPort;
                  const label = port ? `${host}:${port}` : host;
                  const chain = (c.chains ?? []).join(" → ") || "—";
                  return (
                    <tr key={c.id} className="hover:bg-surface-container-low">
                      <td className="max-w-[220px] truncate px-3 py-2 font-mono-md text-mono-md">
                        {label}
                      </td>
                      <td className="max-w-[180px] truncate px-3 py-2 text-on-surface-variant">
                        {chain}
                      </td>
                      <td className="whitespace-nowrap px-3 py-2 font-mono-md text-mono-md text-on-surface-variant">
                        ↓{formatBytes(c.download)} ↑{formatBytes(c.upload)}
                      </td>
                      <td className="px-3 py-2 text-right">
                        <button
                          type="button"
                          disabled={busy}
                          className="rounded-lg border border-outline-variant px-2 py-1 font-label-sm text-label-sm hover:bg-surface-container-high disabled:opacity-40"
                          onClick={() => void closeConn(c.id)}
                        >
                          关闭
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="rounded-xl border border-outline-variant bg-surface p-5">
        <h2 className="mb-2 font-headline-sm text-headline-sm">出口检测</h2>
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          经当前链路发起延迟测试；IP 地理与 ASN 仍在后续迭代。
        </p>
        <button
          type="button"
          disabled={!alive || busy}
          className="rounded-lg border border-outline-variant px-4 py-2 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-40"
          onClick={() => void runCheck()}
        >
          {busy ? "检测中…" : "检测当前出口"}
        </button>

        {delay && delay !== "未测速" && (
          <div className="mt-4 rounded-xl border border-outline-variant bg-surface-container-low p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="font-body-md text-body-md font-medium">连通性</p>
              <span className="inline-flex items-center gap-1.5 font-label-md text-label-md text-accent">
                <span className="material-symbols-outlined text-[18px]">check_circle</span>
                已测试
              </span>
            </div>
            <p className="mt-2 font-mono-md text-mono-md text-on-surface">{delay}</p>
            {egressIp && (
              <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
                出口 IP <code className="font-mono-md text-mono-md text-on-surface">{egressIp}</code>
              </p>
            )}
          </div>
        )}

        {checkOut && (
          <details className="mt-4">
            <summary className="cursor-pointer font-label-md text-label-md text-on-surface-variant">
              原始响应
            </summary>
            <pre className="mt-2 overflow-x-auto rounded-lg bg-surface-container-low p-3 font-mono-sm text-mono-sm text-on-surface-variant">
              {JSON.stringify(checkOut, null, 2)}
            </pre>
          </details>
        )}
      </section>
    </div>
  );
}
