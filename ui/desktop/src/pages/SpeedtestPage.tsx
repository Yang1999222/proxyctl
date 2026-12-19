import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { ProgressBar, StatusBadge, delayTone } from "../components/StatusBadge";
import { api } from "../api";
import { formatDelayLabel } from "../lib/format";
import { useAdvanced } from "../lib/advanced";

type Scope = "all" | "source" | "per_source_3";

type ResultRow = {
  node_id: string;
  name: string;
  source_name: string;
  direct_delay_ms?: number;
  direct_ok?: boolean;
  res_ok: "—" | "OK" | "Fail";
  speed_mb_s: string;
  error?: string;
};

export function SpeedtestPage() {
  const { enabled: advanced, loaded: advancedLoaded } = useAdvanced();
  const [scope, setScope] = useState<Scope>("all");
  const [resHop, setResHop] = useState("slot1");
  const [busy, setBusy] = useState(false);
  const [rows, setRows] = useState<ResultRow[]>([]);
  const [err, setErr] = useState("");
  const [benchMeta, setBenchMeta] = useState("");
  const [topBandwidthN, setTopBandwidthN] = useState(3);
  const [sources, setSources] = useState<{ id: string; name: string }[]>([]);
  const [activeSource, setActiveSource] = useState("");
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [resSlots, setResSlots] = useState<Awaited<ReturnType<typeof api.residentialSlots>> | null>(
    null,
  );

  useEffect(() => {
    void api.sources().then((list) => {
      setSources(list.map((s) => ({ id: s.id, name: s.name })));
      if (list[0]) setActiveSource(list[0].id);
    });
  }, []);

  useEffect(() => {
    if (!advancedLoaded) return;
    if (!advanced) {
      setResSlots(null);
      return;
    }
    void api.residentialSlots().then(setResSlots).catch(() => setResSlots(null));
  }, [advanced, advancedLoaded]);

  const resOptions = useMemo(
    () =>
      (resSlots?.slots ?? []).map((s) => ({
        id: `slot${s.index}`,
        label: `Slot${s.index} ${s.country} ${s.is_dynamic ? "动态" : "静态"}`,
      })),
    [resSlots?.slots],
  );

  const residentialHop = () => (advanced ? Number(resHop.replace(/^slot/, "")) || 1 : undefined);

  async function setRelay(nodeID: string, sourceName: string) {
    const src = sources.find((s) => s.name === sourceName);
    try {
      await api.benchmarkSwitchRelay({
        node_id: nodeID,
        source_id: src?.id,
        residential_hop: residentialHop(),
      });
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  async function runSpeedtest() {
    setBusy(true);
    setErr("");
    setBenchMeta("");
    setRows([]);
    setProgress({ done: 0, total: 1 });
    try {
      const bench = await api.benchmarkRelays({
        scope,
        source_id: scope === "source" ? activeSource : undefined,
        residential_hop: residentialHop(),
        max_per_source: scope === "per_source_3" ? 3 : undefined,
        limit: 20,
        top_bandwidth_n: topBandwidthN > 0 ? topBandwidthN : undefined,
      });
      const mapped: ResultRow[] = (bench.results ?? []).map((r) => ({
        node_id: r.node_id,
        name: r.name,
        source_name: r.source_name ?? "",
        direct_delay_ms: r.direct_delay_ms,
        direct_ok: r.direct_ok,
        res_ok: r.res_ok ? "OK" : "—",
        speed_mb_s: r.speed_mb_s != null ? String(r.speed_mb_s) : "—",
        error: r.error,
      }));
      setRows(mapped);
      setProgress({ done: 1, total: 1 });
      const parts: string[] = [];
      if (bench.top_bandwidth_n) {
        parts.push(`Top 带宽 N=${bench.top_bandwidth_n}`);
        if (bench.bandwidth_sampled != null) {
          parts.push(`已采样 ${bench.bandwidth_sampled} 行`);
        }
        if (bench.bandwidth_reload_count != null) {
          parts.push(`Mihomo reload ≈${bench.bandwidth_reload_count} 次（含恢复路由）`);
        }
      } else if (bench.bandwidth_note) {
        parts.push(bench.bandwidth_note);
      }
      if (bench.duration_ms != null) {
        parts.push(`${bench.duration_ms} ms`);
      }
      setBenchMeta(parts.join(" · "));
      if (!mapped.length) setErr("无节点可测");
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
      setProgress(null);
    }
  }

  return (
    <div>
      <StitchLayout
        icon="speed"
        title="测速"
        subtitle="先看延迟，再按需采样带宽。设为跳板会临时改当前路由。"
      />

      <div className="mb-4 flex flex-wrap items-center gap-2">
        {(
          [
            ["all", "全部订阅"],
            ["source", "当前订阅"],
            ["per_source_3", "每源 3 节点"],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            className={[
              "rounded-full px-3 py-1 font-label-md text-label-md",
              scope === key
                ? "bg-secondary text-on-secondary"
                : "border border-outline-variant text-on-surface-variant hover:bg-surface-container",
            ].join(" ")}
            onClick={() => setScope(key)}
          >
            {label}
          </button>
        ))}
      </div>

      {scope === "source" && (
        <label className="mb-4 block font-label-md text-label-md text-on-surface-variant">
          订阅
          <select
            className="mt-1 block rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"
            value={activeSource}
            onChange={(e) => setActiveSource(e.target.value)}
          >
            {sources.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
      )}

      {topBandwidthN > 0 && (
        <p className="mb-4 rounded-xl border border-amber-400/40 bg-amber-500/10 px-3 py-2 font-body-sm text-body-sm text-amber-700 dark:text-amber-300">
          带宽采样会临时改路由并多次热重载。测完后请确认当前链路仍是你要的出口。
        </p>
      )}

      <div className="mb-6 flex flex-wrap items-end gap-4">
        <label className="font-label-md text-label-md text-on-surface-variant">
          Top 带宽 N（0=仅延迟）
          <select
            className="mt-1 block rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"
            value={topBandwidthN}
            onChange={(e) => setTopBandwidthN(Number(e.target.value))}
          >
            {[0, 1, 2, 3, 4, 5].map((n) => (
              <option key={n} value={n}>
                {n === 0 ? "关" : n}
              </option>
            ))}
          </select>
        </label>
        {advanced && (
          <label className="font-label-md text-label-md text-on-surface-variant">
            住宅验证跳
            <select
              className="mt-1 block min-w-[12rem] rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"
              value={resHop}
              onChange={(e) => setResHop(e.target.value)}
            >
              {resOptions.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>
        )}
        <button
          type="button"
          disabled={busy}
          className="rounded-lg bg-secondary px-4 py-2 font-label-md text-label-md text-on-secondary hover:opacity-90 disabled:opacity-40"
          onClick={() => void runSpeedtest()}
        >
          {busy ? "测速中…" : "开始测速"}
        </button>
      </div>

      {progress ? <ProgressBar value={progress.done} max={progress.total} label="测速进度" /> : null}

      {err && (
        <p className="mb-4 rounded-xl border border-outline-variant bg-surface-container px-3 py-2 font-body-sm text-body-sm">
          {err}{" "}
          <Link className="text-secondary underline" to="/nodes">
            前往节点
          </Link>
        </p>
      )}
      {benchMeta && !err && (
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">{benchMeta}</p>
      )}

      <div className="overflow-x-auto rounded-xl border border-outline-variant">
        <table className="w-full min-w-[36rem] text-left font-body-sm text-body-sm">
          <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
            <tr>
              <th className="px-3 py-2">节点</th>
              <th className="px-3 py-2">状态</th>
              <th className="px-3 py-2">延迟</th>
              {advanced && <th className="px-3 py-2">住宅</th>}
              <th className="px-3 py-2">带宽 MB/s</th>
              <th className="px-3 py-2">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-outline-variant/60">
            {rows.length === 0 && !busy && (
              <tr>
                <td colSpan={advanced ? 6 : 5} className="px-3 py-8 text-center text-outline">
                  点击「开始测速」加载排行
                </td>
              </tr>
            )}
            {busy && rows.length === 0 && (
              <tr>
                <td colSpan={advanced ? 6 : 5} className="px-3 py-8 text-center">
                  <StatusBadge tone="busy" label="测试中" />
                </td>
              </tr>
            )}
            {rows.map((r) => {
              const delayLabel = formatDelayLabel({ delay_ms: r.direct_delay_ms });
              const st =
                r.direct_ok === false || r.error
                  ? { tone: "fail" as const, label: "超时" }
                  : delayTone(r.direct_delay_ms ? delayLabel : undefined, false);
              return (
                <tr key={r.node_id} className="hover:bg-surface-container-low/80">
                  <td className="px-3 py-2">
                    <p className="font-medium">{r.name}</p>
                    <p className="font-mono-sm text-mono-sm text-outline">{r.source_name}</p>
                  </td>
                  <td className="px-3 py-2">
                    <StatusBadge tone={st.tone} label={st.label} />
                  </td>
                  <td className="px-3 py-2 font-mono-md">{delayLabel}</td>
                  {advanced && <td className="px-3 py-2">{r.res_ok}</td>}
                  <td className="px-3 py-2 text-outline">{r.speed_mb_s}</td>
                  <td className="px-3 py-2">
                    <button
                      type="button"
                      className="rounded-lg border border-outline-variant px-2 py-0.5 font-label-md text-label-md hover:bg-surface-container-high"
                      onClick={() => void setRelay(r.node_id, r.source_name)}
                    >
                      设为跳板
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      <p className="mt-4 font-body-sm text-body-sm text-on-surface-variant">
        按节点逐条测延迟见{" "}
        <Link className="text-secondary underline" to="/nodes">
          节点页
        </Link>
        。
      </p>
    </div>
  );
}
