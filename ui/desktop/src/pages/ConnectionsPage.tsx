import { useCallback, useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";
import { ChainMapPanel } from "../components/ChainMapPanel";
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

  const alive = status?.core.controller_alive;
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

  const rows = snap?.connections ?? [];

  return (
    <div>
      <StitchLayout
        icon="device_hub"
        title="连接"
        subtitle="本机 mixed 端口、实时活动连接（mihomo）与出口检测。"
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
          <span
            className={[
              "rounded-full px-3 py-1 font-label-md text-label-md",
              alive ? "bg-accent/15 text-accent" : "bg-surface-container text-outline",
            ].join(" ")}
          >
            {alive ? "核心运行中" : "已停止"}
          </span>
        </div>
        <div className="mt-4 flex flex-wrap gap-2">
          {alive && (
            <button
              type="button"
              className="rounded-lg bg-primary-container px-4 py-2 font-label-md text-label-md text-on-primary"
              onClick={() =>
                void (async () => {
                  const url = await api.proxyURL();
                  await navigator.clipboard.writeText(url);
                })()
              }
            >
              复制 socks5h URL
            </button>
          )}
          {!alive ? (
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-4 py-2 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() =>
                void api
                  .start()
                  .then(() => {
                    setConnErr("");
                    return refresh();
                  })
                  .catch((e) => setConnErr(e instanceof Error ? e.message : String(e)))
              }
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
          <p className="font-body-sm text-body-sm text-on-surface-variant">核心未运行</p>
        )}
        {connErr && (
          <p className="mb-3 whitespace-pre-line break-words font-body-sm text-body-sm text-danger">{connErr}</p>
        )}
        {alive && rows.length === 0 && !connErr && (
          <p className="font-body-sm text-body-sm text-on-surface-variant">暂无活动连接</p>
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