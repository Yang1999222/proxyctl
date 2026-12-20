import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { ProgressBar, StatusBadge } from "../components/StatusBadge";
import { api, type NodeRow } from "../api";
import { chunkNodeIds, DEFAULT_DELAY_BATCH_CONCURRENCY } from "../lib/delayBatch";
import { formatDelayLabel } from "../lib/format";
import { regionForNodeName } from "../lib/region";

type TestKind = "latency" | "bandwidth";

type RowState = {
  delayMs?: number;
  delayOk?: boolean;
  delayError?: string;
  delayTesting?: boolean;
  speed?: number;
  speedOk?: boolean;
  speedError?: string;
  speedTesting?: boolean;
  lastFail?: "latency" | "bandwidth";
};

function bandwidthFailLabel(error?: string): string {
  const raw = (error || "").trim();
  if (!raw) return "失败";
  if (raw === "core_not_running") return "核心未运行";
  if (raw === "bandwidth_cancelled") return "已停止";
  if (raw.startsWith("restore_route_failed:")) return "恢复路由失败";
  if (raw.startsWith("bandwidth_sample_failed:")) return "失败";
  return raw.length > 18 ? `${raw.slice(0, 18)}…` : raw;
}

function isAbortError(err: unknown): boolean {
  return (
    (err instanceof DOMException && err.name === "AbortError") ||
    (err instanceof Error && err.name === "AbortError")
  );
}

function sourceRegionLabel(row: NodeRow): string {
  const region = regionForNodeName(row.node.name);
  const regionLabel = region.key === "OTHER" ? "未标记地区" : `${region.label}（人工标记）`;
  return `${row.source_name} · ${regionLabel}`;
}

function rowStatus(state: RowState | undefined): { tone: "ok" | "warn" | "busy" | "fail" | "idle"; label: string } {
  if (!state) return { tone: "idle", label: "未测" };
  if (state.delayTesting) return { tone: "busy", label: "测延迟中" };
  if (state.speedTesting) return { tone: "busy", label: "带宽测试中" };
  if (state.lastFail === "bandwidth" || (state.speedOk === false && state.delayOk !== false)) {
    return { tone: "fail", label: "失败" };
  }
  if (state.delayOk === false) return { tone: "fail", label: "超时" };
  if (state.speedOk === false) return { tone: "fail", label: "失败" };
  if (state.delayOk || state.speedOk) return { tone: "ok", label: "已完成" };
  return { tone: "idle", label: "未测" };
}

export function SpeedtestPage() {
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [states, setStates] = useState<Record<string, RowState>>({});
  const [err, setErr] = useState("");
  const [loadErr, setLoadErr] = useState("");
  const [busyKind, setBusyKind] = useState<TestKind | "row" | null>(null);
  const [progress, setProgress] = useState<{ done: number; total: number; kind: TestKind } | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    void api
      .nodes()
      .then((list) => {
        setNodes(list);
        setLoadErr("");
      })
      .catch((e) => setLoadErr(e instanceof Error ? e.message : String(e)));
  }, []);

  const busy = busyKind != null;

  function patchRow(id: string, patch: Partial<RowState>) {
    setStates((prev) => ({ ...prev, [id]: { ...prev[id], ...patch } }));
  }

  function beginRun(): AbortController {
    abortRef.current?.abort();
    const ctrl = new AbortController();
    abortRef.current = ctrl;
    setErr("");
    return ctrl;
  }

  function stopTests() {
    abortRef.current?.abort();
  }

  async function runLatency(ids: string[], batch: boolean) {
    if (!ids.length) {
      setErr("无节点可测");
      return;
    }
    const ctrl = beginRun();
    setBusyKind(batch ? "latency" : "row");
    setProgress(batch ? { done: 0, total: ids.length, kind: "latency" } : null);
    for (const id of ids) patchRow(id, { delayTesting: true, delayError: undefined });
    try {
      let done = 0;
      for (const chunk of chunkNodeIds(ids)) {
        if (ctrl.signal.aborted) break;
        const result = await api.nodesDelayBatch(chunk, DEFAULT_DELAY_BATCH_CONCURRENCY, ctrl.signal);
        for (const row of result.results) {
          const id = row.node_id;
          if (!id) continue;
          const ok = row.ok !== false && typeof row.delay_ms === "number" && row.delay_ms > 0;
          setStates((prev) => {
            const cur = prev[id] ?? {};
            return {
              ...prev,
              [id]: {
                ...cur,
                delayTesting: false,
                delayOk: ok,
                delayMs: ok ? row.delay_ms : undefined,
                delayError: ok ? undefined : row.error?.trim() || "超时",
                lastFail: ok ? (cur.speedOk === false ? "bandwidth" : undefined) : "latency",
              },
            };
          });
        }
        for (const id of chunk) {
          setStates((prev) => {
            const cur = prev[id];
            if (!cur?.delayTesting) return prev;
            return { ...prev, [id]: { ...cur, delayTesting: false } };
          });
        }
        done += chunk.length;
        if (batch) setProgress({ done: Math.min(done, ids.length), total: ids.length, kind: "latency" });
      }
    } catch (e) {
      if (!isAbortError(e) && !ctrl.signal.aborted) {
        setErr(e instanceof Error ? e.message : String(e));
      }
    } finally {
      for (const id of ids) {
        setStates((prev) => {
          const cur = prev[id];
          if (!cur?.delayTesting) return prev;
          return { ...prev, [id]: { ...cur, delayTesting: false } };
        });
      }
      setBusyKind(null);
      setProgress(null);
      if (abortRef.current === ctrl) abortRef.current = null;
    }
  }

  async function runBandwidth(ids: string[], batch: boolean) {
    if (!ids.length) {
      setErr("无节点可测");
      return;
    }
    const ctrl = beginRun();
    setBusyKind(batch ? "bandwidth" : "row");
    setProgress(batch ? { done: 0, total: ids.length, kind: "bandwidth" } : null);
    try {
      let done = 0;
      for (const id of ids) {
        if (ctrl.signal.aborted) break;
        patchRow(id, { speedTesting: true, speedError: undefined });
        try {
          const result = await api.nodeBandwidth(id, ctrl.signal);
          const ok = result.ok === true && typeof result.speed_mb_s === "number";
          setStates((prev) => {
            const cur = prev[id] ?? {};
            return {
              ...prev,
              [id]: {
                ...cur,
                speedTesting: false,
                speedOk: ok,
                speed: ok ? result.speed_mb_s : undefined,
                speedError: ok ? undefined : result.error?.trim() || "失败",
                lastFail: ok ? (cur.delayOk === false ? "latency" : undefined) : "bandwidth",
              },
            };
          });
        } catch (e) {
          if (isAbortError(e) || ctrl.signal.aborted) {
            patchRow(id, { speedTesting: false });
            break;
          }
          patchRow(id, {
            speedTesting: false,
            speedOk: false,
            speedError: e instanceof Error ? e.message : String(e),
            lastFail: "bandwidth",
          });
        }
        done += 1;
        if (batch) setProgress({ done, total: ids.length, kind: "bandwidth" });
      }
    } finally {
      for (const id of ids) {
        setStates((prev) => {
          const cur = prev[id];
          if (!cur?.speedTesting) return prev;
          return { ...prev, [id]: { ...cur, speedTesting: false } };
        });
      }
      setBusyKind(null);
      setProgress(null);
      if (abortRef.current === ctrl) abortRef.current = null;
    }
  }

  const nodeIds = useMemo(() => nodes.map((n) => n.node.id), [nodes]);
  const progressPct =
    progress && progress.total > 0 ? Math.round((progress.done / progress.total) * 100) : 0;

  return (
    <div>
      <StitchLayout
        icon="speed"
        title="测速"
        subtitle="延迟检测与带宽测速（区分测试类型，不自动切换当前出口）"
        actions={
          <>
            <button
              type="button"
              disabled={busy || nodes.length === 0}
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container disabled:opacity-40"
              onClick={() => void runLatency(nodeIds, true)}
            >
              批量延迟测速
            </button>
            <button
              type="button"
              disabled={busy || nodes.length === 0}
              className="rounded-lg bg-primary px-3 py-1.5 font-label-md text-label-md text-on-primary hover:opacity-90 disabled:opacity-40"
              onClick={() => void runBandwidth(nodeIds, true)}
            >
              批量带宽测速
            </button>
          </>
        }
      />

      <p className="mb-4 rounded-xl border border-amber-400/40 bg-amber-500/10 px-3 py-2 font-body-sm text-body-sm text-amber-800 dark:text-amber-300">
        带宽测试影响说明：执行带宽测速时将临时切换测试路由并占用本地带宽，可能影响当前正在进行的连接；测速完成后不会自动更改当前已生效的出口节点。
      </p>

      {progress ? (
        <div className="mb-4 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
          <div className="mb-2 flex items-center justify-between gap-3">
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              批量测速进行中：已完成 {progress.done} / {progress.total} 个节点 ({progressPct}%)
            </p>
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
              onClick={stopTests}
            >
              停止测速
            </button>
          </div>
          <ProgressBar value={progress.done} max={progress.total} />
        </div>
      ) : null}

      {loadErr && (
        <p className="mb-4 rounded-xl border border-outline-variant bg-surface-container px-3 py-2 font-body-sm text-body-sm">
          {loadErr}{" "}
          <Link className="text-secondary underline" to="/nodes">
            前往节点
          </Link>
        </p>
      )}
      {err && (
        <p className="mb-4 rounded-xl border border-outline-variant bg-surface-container px-3 py-2 font-body-sm text-body-sm">
          {err}{" "}
          <Link className="text-secondary underline" to="/nodes">
            前往节点
          </Link>
        </p>
      )}

      <div className="overflow-x-auto rounded-xl border border-outline-variant">
        <table className="w-full min-w-[44rem] text-left font-body-sm text-body-sm">
          <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
            <tr>
              <th className="px-3 py-2">节点名称</th>
              <th className="px-3 py-2">来源 / 地区标记</th>
              <th className="px-3 py-2">延迟测试</th>
              <th className="px-3 py-2">带宽测试</th>
              <th className="px-3 py-2">状态</th>
              <th className="px-3 py-2">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-outline-variant/60">
            {nodes.length === 0 && !loadErr && (
              <tr>
                <td colSpan={6} className="px-3 py-8 text-center text-outline">
                  暂无节点。请先在来源页导入订阅。
                </td>
              </tr>
            )}
            {nodes.map((row) => {
              const id = row.node.id;
              const state = states[id] ?? {};
              const status = rowStatus(state);
              const delayFailed = state.delayOk === false;
              const speedFailed = state.speedOk === false;
              const delayText = state.delayTesting
                ? "…"
                : delayFailed
                  ? "超时"
                  : state.delayMs
                    ? formatDelayLabel({ delay_ms: state.delayMs })
                    : "—";
              const speedText = state.speedTesting
                ? "…"
                : speedFailed
                  ? bandwidthFailLabel(state.speedError)
                  : state.speed != null
                    ? `${state.speed.toFixed(1)} MB/s`
                    : "—";
              return (
                <tr key={id} className="hover:bg-surface-container-low/80">
                  <td className="px-3 py-2 font-medium">{row.node.name}</td>
                  <td className="px-3 py-2 text-on-surface-variant">{sourceRegionLabel(row)}</td>
                  <td className={["px-3 py-2 font-mono-md", delayFailed ? "text-danger" : ""].join(" ")}>
                    {delayText}
                  </td>
                  <td className={["px-3 py-2 font-mono-md", speedFailed ? "text-danger" : ""].join(" ")}>
                    {speedText}
                  </td>
                  <td className="px-3 py-2">
                    <StatusBadge tone={status.tone} label={status.label} />
                  </td>
                  <td className="px-3 py-2">
                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        disabled={busy}
                        className="font-label-md text-label-md text-secondary hover:underline disabled:opacity-40"
                        onClick={() => void runLatency([id], false)}
                      >
                        {delayFailed ? "重试延迟" : "测延迟"}
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        className="font-label-md text-label-md text-secondary hover:underline disabled:opacity-40"
                        onClick={() => void runBandwidth([id], false)}
                      >
                        {speedFailed ? "重试带宽" : "测带宽"}
                      </button>
                      {busy && (state.delayTesting || state.speedTesting) ? (
                        <button
                          type="button"
                          className="font-label-md text-label-md text-danger hover:underline"
                          onClick={stopTests}
                        >
                          停止
                        </button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      <div className="mt-4 space-y-1 font-body-sm text-body-sm text-on-surface-variant">
        <p>
          状态说明：未测（尚未执行检测）、测试中（正在建立探测连接或传输测试负载）、超时（规定时间内未收到节点响应）、失败（握手异常或连接被重置）。
        </p>
        <p>若单节点出现超时或失败，可点击对应行的「重试延迟 / 重试带宽」单独复测，或前往诊断页面排查本地路由与连通性。</p>
      </div>
    </div>
  );
}
