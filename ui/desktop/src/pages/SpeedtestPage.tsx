import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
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

type StatusTone = "ok" | "busy" | "fail" | "idle";

function bandwidthFailLabel(error?: string): string {
  const raw = (error || "").trim();
  if (!raw) return "失败";
  if (raw === "core_not_running") return "核心未运行";
  if (raw === "bandwidth_cancelled") return "已停止";
  if (raw.startsWith("restore_route_failed:")) return "恢复路由失败";
  if (raw.startsWith("bandwidth_sample_failed:")) {
    const reason = raw.slice("bandwidth_sample_failed:".length).toLowerCase();
    if (reason.includes("reset")) return "失败（连接重置）";
    if (reason.includes("timeout") || reason.includes("deadline")) return "超时";
    return "失败";
  }
  const lower = raw.toLowerCase();
  if (lower === "timeout" || lower.includes("timeout") || lower.includes("deadline")) return "超时";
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

function rowStatus(state: RowState | undefined): { tone: StatusTone; label: string } {
  if (!state) return { tone: "idle", label: "未测" };
  if (state.delayTesting) return { tone: "busy", label: "测延迟中..." };
  if (state.speedTesting) return { tone: "busy", label: "带宽测试中..." };
  if (state.lastFail === "bandwidth" || (state.speedOk === false && state.delayOk !== false)) {
    return { tone: "fail", label: "失败" };
  }
  if (state.delayOk === false) return { tone: "fail", label: "超时" };
  if (state.speedOk === false) return { tone: "fail", label: "失败" };
  if (state.delayOk || state.speedOk) return { tone: "ok", label: "已完成" };
  return { tone: "idle", label: "未测" };
}

const STATUS_ICON: Record<StatusTone, string> = {
  ok: "check_circle",
  busy: "progress_activity",
  fail: "cancel",
  idle: "radio_button_unchecked",
};

const STATUS_TONE: Record<StatusTone, string> = {
  ok: "text-secondary",
  busy: "text-on-surface-variant",
  fail: "text-danger",
  idle: "text-outline",
};

function SpeedStatus({ tone, label }: { tone: StatusTone; label: string }) {
  const timeout = label === "超时";
  return (
    <span className={["inline-flex min-w-0 items-center gap-1 font-label-md text-label-md", STATUS_TONE[tone]].join(" ")}>
      <span
        className={[
          "material-symbols-outlined shrink-0 text-[16px]",
          tone === "busy" ? "animate-spin" : "",
        ].join(" ")}
        aria-hidden
      >
        {timeout ? "timer_off" : STATUS_ICON[tone]}
      </span>
      <span className="min-w-0 truncate">{label}</span>
    </span>
  );
}

function ActionLink({
  children,
  disabled,
  danger,
  onClick,
}: {
  children: string;
  disabled?: boolean;
  danger?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      className={[
        "font-label-md text-label-md hover:underline disabled:opacity-40",
        danger ? "text-danger" : "text-on-surface-variant",
      ].join(" ")}
      onClick={onClick}
    >
      {children}
    </button>
  );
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
    <div className="min-w-0">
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

      <p className="mb-4 flex items-start gap-2 rounded-xl border border-amber-200/80 bg-[#f6f1e4] px-3 py-2.5 font-body-sm text-body-sm text-[#6b5a3e] dark:border-amber-400/40 dark:bg-amber-500/10 dark:text-amber-300">
        <span className="material-symbols-outlined mt-0.5 shrink-0 text-[18px]" aria-hidden>
          info
        </span>
        <span>
          带宽测试影响说明：执行带宽测速时将临时切换测试路由并占用本地带宽，可能影响当前正在进行的连接；测速完成后不会自动更改当前已生效的出口节点。
        </span>
      </p>

      {progress ? (
        <div className="mb-4 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
          <div className="mb-2 flex items-center justify-between gap-3">
            <p className="flex min-w-0 items-center gap-2 font-body-sm text-body-sm text-on-surface-variant">
              <span className="material-symbols-outlined shrink-0 animate-spin text-[18px]" aria-hidden>
                progress_activity
              </span>
              <span className="min-w-0">
                批量测速进行中：已完成 {progress.done} / {progress.total} 个节点（{progressPct}%）
              </span>
            </p>
            <button
              type="button"
              className="shrink-0 rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
              onClick={stopTests}
            >
              停止测速
            </button>
          </div>
          <div className="h-2 overflow-hidden rounded-full bg-surface-container-high">
            <div
              className="h-full rounded-full bg-primary transition-[width] duration-200"
              style={{ width: `${progressPct}%` }}
            />
          </div>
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

      <div data-speedtest-table className="min-w-0 overflow-hidden rounded-xl border border-outline-variant">
        <table className="w-full table-fixed text-left font-body-sm text-body-sm">
          <colgroup>
            <col className="w-[13%]" />
            <col className="w-[25%]" />
            <col className="w-[11%]" />
            <col className="w-[16%]" />
            <col className="w-[15%]" />
            <col className="w-[20%]" />
          </colgroup>
          <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
            <tr>
              <th className="px-3 py-2.5 font-medium">节点名称</th>
              <th className="px-3 py-2.5 font-medium">来源 / 地区标记</th>
              <th className="px-3 py-2.5 font-medium">延迟测试</th>
              <th className="px-3 py-2.5 font-medium">带宽测试</th>
              <th className="px-3 py-2.5 font-medium">状态</th>
              <th className="px-3 py-2.5 font-medium">操作</th>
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
              const rowTesting = !!(state.delayTesting || state.speedTesting);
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
                  <td className="break-words px-3 py-2.5 font-medium">{row.node.name}</td>
                  <td className="break-words px-3 py-2.5 text-on-surface-variant">{sourceRegionLabel(row)}</td>
                  <td className={["break-words px-3 py-2.5 font-mono-md", delayFailed ? "text-danger" : ""].join(" ")}>
                    {delayText}
                  </td>
                  <td className={["break-words px-3 py-2.5 font-mono-md", speedFailed ? "text-danger" : ""].join(" ")}>
                    {speedText}
                  </td>
                  <td className="px-3 py-2.5">
                    <SpeedStatus tone={status.tone} label={status.label} />
                  </td>
                  <td className="px-3 py-2.5">
                    <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 xl:flex-nowrap">
                      {rowTesting ? (
                        <>
                          {state.speedTesting ? (
                            <ActionLink disabled onClick={() => void runLatency([id], false)}>
                              测延迟
                            </ActionLink>
                          ) : (
                            <ActionLink disabled onClick={() => void runBandwidth([id], false)}>
                              测带宽
                            </ActionLink>
                          )}
                          <span className="text-outline" aria-hidden>
                            ·
                          </span>
                          <ActionLink danger onClick={stopTests}>
                            停止
                          </ActionLink>
                        </>
                      ) : (
                        <>
                          <ActionLink disabled={busy} onClick={() => void runLatency([id], false)}>
                            {delayFailed ? "重试延迟" : "测延迟"}
                          </ActionLink>
                          <span className="text-outline" aria-hidden>
                            ·
                          </span>
                          <ActionLink disabled={busy} onClick={() => void runBandwidth([id], false)}>
                            {speedFailed ? "重试带宽" : "测带宽"}
                          </ActionLink>
                        </>
                      )}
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
          状态说明：<span className="text-outline">未测</span>（尚未执行检测）、测试中（正在建立探测连接或传输测试负载）、
          <span className="text-danger">超时</span>（规定时间内未收到节点响应）、
          <span className="text-danger">失败</span>（握手异常或连接被重置）。
        </p>
        <p>若单节点出现超时或失败，可点击对应行的「重试延迟 / 重试带宽」单独复测，或前往诊断页面排查本地路由与连通性。</p>
      </div>
    </div>
  );
}
