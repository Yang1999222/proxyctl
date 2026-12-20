import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { ProgressBar, StatusBadge } from "../components/StatusBadge";
import { api, type ImportCandidate, type NodeRow, type Status } from "../api";
import { fetchLatencyLabelsForNodeIds, isAbortError } from "../lib/delayBatch";
import { formatCoreVersion, formatDelayLabel } from "../lib/format";
import {
  NODE_STATE_FILTERS,
  nodeMatchesStateFilter,
  nodeUiState,
  type NodeUiState,
} from "../lib/nodeStatus";
import { NODE_SORT_OPTIONS, parseDelayMs, sortNodeRows, type NodeSortKey } from "../lib/nodeList";
import {
  nodeHasUnlockMeta,
  nodeHasUnlockedService,
  unlockSummaryChips,
  type NodeMeta,
} from "../lib/unlockMeta";
import { formatRouteHopLabel, routeHasRelay } from "../lib/route";
import { REGION_RULES, regionForNodeName } from "../lib/region";
import { formatImportResult, skipSummaryParts } from "../lib/skipSummary";

function regionCode(row: NodeRow): string {
  const region = regionForNodeName(row.node.name);
  return region.key === "OTHER" ? "—" : region.key;
}

function regionManualLabel(row: NodeRow): string {
  const region = regionForNodeName(row.node.name);
  return region.key === "OTHER" ? "未标记地区" : `${region.label}（人工标记）`;
}

function delayCell(latency: string | undefined, testing: boolean): { text: string; fail: boolean } {
  if (testing) return { text: "…", fail: false };
  if (!latency) return { text: "—", fail: false };
  if (parseDelayMs(latency) != null) return { text: latency, fail: false };
  if (latency.includes("超时") || latency.toLowerCase().includes("timeout")) {
    return { text: "超时", fail: true };
  }
  return { text: latency, fail: true };
}

export function NodesWorkspace() {
  const [status, setStatus] = useState<Status | null>(null);
  const [candidates, setCandidates] = useState<ImportCandidate[]>([]);
  const [detectErr, setDetectErr] = useState("");
  const [detecting, setDetecting] = useState(true);
  const [nodes, setNodes] = useState<NodeRow[]>([]);
  const [query, setQuery] = useState("");
  const [region, setRegion] = useState("ALL");
  const [sourceFilter, setSourceFilter] = useState("");
  const [typeFilter, setTypeFilter] = useState("ALL");
  const [unlockFilter, setUnlockFilter] = useState<"ALL" | "LABELED" | "netflix" | "youtube">("ALL");
  const [stateFilter, setStateFilter] = useState<"ALL" | NodeUiState>("ALL");
  const [sortKey, setSortKey] = useState<NodeSortKey>("delay");
  const [chainMode, setChainMode] = useState(false);
  const [busy, setBusy] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [latencies, setLatencies] = useState<Record<string, string>>({});
  const [testingIds, setTestingIds] = useState<Record<string, boolean>>({});
  const [batchProgress, setBatchProgress] = useState<{ done: number; total: number } | null>(null);
  const [batchRunning, setBatchRunning] = useState(false);
  const batchAbortRef = useRef<AbortController | null>(null);
  const [rankRows, setRankRows] = useState<Awaited<ReturnType<typeof api.nodesRank>>["results"] | null>(
    null,
  );
  const [clashOpen, setClashOpen] = useState(false);
  const [modeOpen, setModeOpen] = useState(false);

  const refresh = useCallback(async () => {
    setErr("");
    try {
      const [s, n] = await Promise.all([api.status(), api.nodes(sourceFilter || undefined)]);
      setStatus(s);
      setNodes(Array.isArray(n) ? n : []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }, [sourceFilter]);

  const detect = useCallback(async () => {
    setDetectErr("");
    setDetecting(true);
    try {
      setCandidates(await api.importCandidates());
    } catch (e) {
      setCandidates([]);
      setDetectErr(e instanceof Error ? e.message : String(e));
    } finally {
      setDetecting(false);
    }
  }, []);

  async function importLocal(path: string): Promise<string> {
    try {
      return formatImportResult(await api.importLocal(path));
    } catch (e) {
      if (!(e instanceof Error && e.message.includes("尚未初始化"))) throw e;
      await api.init(true);
      return formatImportResult(await api.importLocal(path));
    }
  }

  useEffect(() => {
    void refresh();
    void detect();
    const t = setInterval(() => void refresh(), 5000);
    return () => clearInterval(t);
  }, [refresh, detect]);

  useEffect(() => {
    if ((status?.route_hops?.length ?? 0) >= 2) setChainMode(true);
  }, [status?.route_hops?.length]);

  const routeHops = status?.route_hops ?? [];
  const routeLabels = useMemo(
    () => routeHops.map((h) => formatRouteHopLabel(h, nodes)),
    [routeHops, nodes],
  );
  const advancedRoute = routeHops.length > 2 || routeHasRelay(routeHops);

  async function run(label: string, fn: () => Promise<unknown>) {
    setBusy(label);
    setMsg("");
    setErr("");
    try {
      const result = await fn();
      setMsg(typeof result === "string" && result ? result : `${label} 完成`);
      await refresh();
      await detect();
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  }

  const selectedId = status?.selected ?? "";
  const alive = status?.core.controller_alive;
  const selectedName = status?.selected_node?.name ?? "未选择";
  const unlockProbeEnabled = !!status?.diagnostics?.unlock_probe_enabled;
  const transitId = status?.transit_node?.id ?? status?.route_hops?.[0]?.node_id ?? "";
  const transitName = status?.transit_node?.name ?? (transitId ? "已选" : "未选择");
  const pendingApply = !!status?.pending_apply || (!!selectedId && !alive);
  const listenLabel = status?.port ? `127.0.0.1:${status.port}` : "127.0.0.1";
  const modeLabel = chainMode || routeHops.length >= 2 ? "链式" : "单节点";
  const applyLabel = !selectedId ? "MATCH,REJECT" : pendingApply ? "待应用" : "已应用";

  async function applyRoute(exitId: string, transitIdOpt?: string) {
    const tr = (transitIdOpt ?? transitId).trim();
    if (chainMode && tr) {
      await api.route(exitId, tr);
    } else {
      await api.select(exitId);
    }
    if (alive) await api.apply();
  }

  async function batchDelay(ids: string[]): Promise<string> {
    batchAbortRef.current?.abort();
    const ac = new AbortController();
    batchAbortRef.current = ac;
    setBatchRunning(true);
    setTestingIds(Object.fromEntries(ids.map((id) => [id, true])));
    setBatchProgress({ done: 0, total: ids.length });
    try {
      const next = await fetchLatencyLabelsForNodeIds(
        ids,
        (chunk, concurrency, signal) => api.nodesDelayBatch(chunk, concurrency, signal),
        undefined,
        (done, total) => setBatchProgress({ done, total }),
        {
          signal: ac.signal,
          onChunk: (labels) => setLatencies((p) => ({ ...p, ...labels })),
        },
      );
      setLatencies((p) => ({ ...p, ...next }));
      return `已测速 ${ids.length} 个节点`;
    } catch (e) {
      if (isAbortError(e) || ac.signal.aborted) {
        return "已停止批量测速";
      }
      throw e;
    } finally {
      if (batchAbortRef.current === ac) batchAbortRef.current = null;
      setTestingIds({});
      setBatchProgress(null);
      setBatchRunning(false);
    }
  }

  function stopBatch() {
    batchAbortRef.current?.abort();
  }

  async function startBatch(ids: string[]) {
    setMsg("");
    setErr("");
    try {
      const result = await batchDelay(ids);
      setMsg(result);
      await refresh();
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  const sources = useMemo(() => {
    const m = new Map<string, string>();
    nodes.forEach((n) => m.set(n.source_id, n.source_name));
    return [...m.entries()];
  }, [nodes]);

  const nodeTypes = useMemo(() => {
    const s = new Set<string>();
    nodes.forEach((row) => s.add(row.node.type));
    return [...s].sort();
  }, [nodes]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return nodes.filter((row) => {
      if (typeFilter !== "ALL" && row.node.type !== typeFilter) {
        return false;
      }
      if (region !== "ALL") {
        const rg = regionForNodeName(row.node.name);
        if (rg.key !== region) return false;
      }
      if (unlockFilter === "LABELED" && !nodeHasUnlockMeta(row.node.meta)) {
        return false;
      }
      if (unlockFilter !== "ALL" && unlockFilter !== "LABELED") {
        if (!nodeHasUnlockedService(row.node.meta, unlockFilter)) return false;
      }
      if (
        !nodeMatchesStateFilter(row, stateFilter, {
          alive: !!alive,
          latency: latencies[row.node.id],
          testing: !!testingIds[row.node.id],
        })
      ) {
        return false;
      }
      if (!q) return true;
      return (
        row.node.name.toLowerCase().includes(q) ||
        row.node.type.toLowerCase().includes(q) ||
        row.source_name.toLowerCase().includes(q)
      );
    });
  }, [nodes, query, region, typeFilter, unlockFilter, stateFilter, alive, latencies, testingIds]);

  const sorted = useMemo(
    () => sortNodeRows(filtered, sortKey, latencies),
    [filtered, sortKey, latencies],
  );

  async function cycleNodeUnlock(nodeId: string, service: string, meta?: NodeMeta) {
    const prev = meta?.unlock ?? {};
    const cur = prev[service];
    let nextStatus: "unlocked" | "blocked" | "unknown" = "unlocked";
    if (cur?.status === "unlocked") nextStatus = "blocked";
    else if (cur?.status === "blocked") nextStatus = "unknown";
    const unlock = { ...prev, [service]: { status: nextStatus, source: "manual" } };
    if (nextStatus === "unknown") {
      delete unlock[service];
    }
    await api.nodeUnlockSet(nodeId, unlock);
  }

  const regionCounts = useMemo(() => {
    const c = new Map<string, number>([["ALL", nodes.length]]);
    for (const row of nodes) {
      const k = regionForNodeName(row.node.name).key;
      c.set(k, (c.get(k) ?? 0) + 1);
    }
    return c;
  }, [nodes]);

  const ver = formatCoreVersion(status?.core.version);
  const listBusy = !!busy || batchRunning;
  const progressPct =
    batchProgress && batchProgress.total > 0
      ? Math.round((batchProgress.done / batchProgress.total) * 100)
      : 0;

  return (
    <div>
      <StitchLayout
        icon="hub"
        title="节点"
        subtitle={`全部节点 · ${nodes.length}`}
        actions={
          <>
            <OutlineBtn disabled={!!busy} onClick={() => void run("应用", api.apply)}>
              应用配置
            </OutlineBtn>
            {batchRunning ? (
              <PrimaryBtn onClick={stopBatch}>停止测速</PrimaryBtn>
            ) : (
              <PrimaryBtn
                disabled={listBusy || filtered.length === 0}
                onClick={() => void startBatch(filtered.map((r) => r.node.id))}
              >
                批量测速
              </PrimaryBtn>
            )}
          </>
        }
      />

      <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2 font-body-sm text-body-sm">
          <span className="material-symbols-outlined text-[18px] text-on-surface-variant">tune</span>
          <span className="whitespace-nowrap text-on-surface-variant">当前出口</span>
          <span className="text-outline">·</span>
          <span className="font-medium text-on-surface">{selectedName}</span>
          <span className="text-outline">·</span>
          <span className="whitespace-nowrap">{modeLabel}</span>
          <span className="text-outline">·</span>
          <span
            className={[
              "whitespace-nowrap",
              pendingApply || !selectedId ? "text-amber-700 dark:text-amber-300" : "text-secondary",
            ].join(" ")}
          >
            {applyLabel}
          </span>
          <span className="whitespace-nowrap font-mono-sm text-mono-sm text-on-surface-variant">{listenLabel}</span>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            className="inline-flex items-center gap-1 font-label-md text-label-md text-on-surface-variant hover:text-on-surface"
            aria-expanded={clashOpen}
            onClick={() => {
              setClashOpen((v) => !v);
              setModeOpen(false);
            }}
          >
            <span className="material-symbols-outlined text-[16px]">folder_open</span>
            从 Clash 导入
          </button>
          <button
            type="button"
            className="inline-flex items-center gap-1 font-label-md text-label-md text-on-surface-variant hover:text-on-surface"
            aria-expanded={modeOpen}
            onClick={() => {
              setModeOpen((v) => !v);
              setClashOpen(false);
            }}
          >
            <span className="material-symbols-outlined text-[16px]">account_tree</span>
            配置连接方式
          </button>
        </div>
      </div>

      {clashOpen ? (
        <section className="mb-4 rounded-xl border border-outline-variant bg-surface-container-low p-4">
          <div className="mb-3 flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="font-headline-sm text-headline-sm">从 Clash 配置导入</h2>
              <p className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">
                扫描本机常见 Clash / mihomo 配置。界面不展示本地路径。
              </p>
            </div>
            <OutlineBtn disabled={!!busy || detecting} onClick={() => void detect()} icon="refresh">
              重新检测
            </OutlineBtn>
          </div>
          <ul className="overflow-hidden rounded-lg border border-outline-variant bg-surface-container-lowest divide-y divide-outline-variant">
            {detectErr && (
              <li className="px-4 py-4 font-body-sm text-body-sm text-danger">扫描失败：{detectErr}</li>
            )}
            {detecting && candidates.length === 0 && (
              <li className="px-4 py-4 font-body-sm text-body-sm text-on-surface-variant">正在扫描…</li>
            )}
            {!detecting && !detectErr && candidates.length === 0 && (
              <li className="px-4 py-4 font-body-sm text-body-sm text-on-surface-variant">
                未检测到本地配置（可在「来源」页添加订阅 URL）
              </li>
            )}
            {candidates.map((c) => (
              <li key={c.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <div>
                  <div className="font-body-md text-body-md font-medium">{c.label}</div>
                  <div className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
                    {c.supported ? (
                      <>
                        <span className="text-on-surface">{c.node_count} 个可导入节点</span>
                        {skipSummaryParts(c.skip).map((part, i) => (
                          <span key={part}>
                            <span className="mx-1.5">·</span>
                            {i === 0 ? `已跳过 ${part}` : part}
                          </span>
                        ))}
                        <span className="mx-1.5">·</span>
                        {c.location || "本地"}
                      </>
                    ) : (
                      <span className="text-on-surface-variant">{c.unavailable_reason ?? "不可导入"}</span>
                    )}
                  </div>
                </div>
                <button
                  type="button"
                  disabled={!!busy || !c.supported}
                  className="rounded-lg bg-primary-container px-4 py-2 font-label-md text-label-md text-on-primary disabled:cursor-not-allowed disabled:opacity-40"
                  onClick={() => void run("导入", () => importLocal(c.path))}
                >
                  导入此配置
                </button>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {modeOpen ? (
        <section className="mb-4 rounded-xl border border-outline-variant bg-surface-container-low p-4">
          <h2 className="mb-2 font-headline-sm text-headline-sm">配置连接方式</h2>
          <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
            直接使用一个出口，或经中转连接住宅代理。多跳见{" "}
            <Link className="text-secondary underline" to="/routes">
              链路
            </Link>
            。
          </p>
          <div className="mb-4 inline-flex rounded-lg border border-outline-variant p-0.5">
            <button
              type="button"
              className={[
                "rounded-md px-3 py-1 font-label-md text-label-md",
                !chainMode ? "bg-surface-container-highest text-on-surface" : "text-on-surface-variant",
              ].join(" ")}
              onClick={() => {
                setChainMode(false);
                if (transitId && selectedId) {
                  void run("单跳", () => api.select(selectedId).then(() => (alive ? api.apply() : undefined)));
                }
              }}
            >
              单节点
            </button>
            <button
              type="button"
              title="P1"
              className={[
                "rounded-md px-3 py-1 font-label-md text-label-md",
                chainMode ? "bg-surface-container-highest text-on-surface" : "text-on-surface-variant",
              ].join(" ")}
              onClick={() => setChainMode(true)}
            >
              链式代理
            </button>
          </div>

          {chainMode && advancedRoute && routeLabels.length > 0 && (
            <div className="mb-4 rounded-lg border border-secondary/40 bg-secondary/5 px-3 py-2 font-body-sm text-body-sm">
              当前 route（{routeHops.length} 跳）：{" "}
              <span className="font-mono-sm">{routeLabels.join(" → ")}</span>
              <span className="mt-1 block text-on-surface-variant">
                在<Link className="text-secondary underline" to="/routes">链路</Link>页编辑命名链并激活。
              </span>
            </div>
          )}
          {chainMode ? (
            <div className="space-y-2 font-body-sm text-body-sm text-on-surface-variant">
              <p>
                中转（第一跳）：<span className="text-on-surface">{transitName}</span>
              </p>
              <p>
                最终出口（第二跳）：<span className="text-on-surface">{selectedName}</span>
                {ver && <span className="ml-2 text-outline">· {ver}</span>}
              </p>
              {!advancedRoute && !transitId && (
                <p>在节点表中选择「中转」作为第一跳，再点「使用」选择第二跳。</p>
              )}
            </div>
          ) : (
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              最终出口：<span className="text-on-surface">{selectedName}</span>
              {ver && <span className="ml-2 text-outline">· {ver}</span>}
            </p>
          )}

          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-outline-variant pt-3">
            <span className="font-body-sm text-body-sm text-on-surface-variant">
              {alive ? "当前配置已应用且核心运行中" : "配置已保存；核心未运行"}
            </span>
            <div className="flex gap-2">
              <OutlineBtn
                disabled={!!busy || !alive}
                onClick={() =>
                  void run("测速", async () => {
                    const r = await api.check();
                    if (selectedId) {
                      setLatencies((prev) => ({
                        ...prev,
                        [selectedId]: formatDelayLabel(r),
                      }));
                    }
                  })
                }
                icon="network_ping"
              >
                链路测速
              </OutlineBtn>
              {!alive && (
                <PrimaryBtn disabled={!!busy} onClick={() => void run("启动", api.start)}>
                  启动核心
                </PrimaryBtn>
              )}
            </div>
          </div>
        </section>
      ) : null}

      {(err || msg) && (
        <MotionErrBanner
          err={err}
          msg={msg}
          busy={!!busy}
          onInit={() => void run("初始化", api.init)}
        />
      )}

      {batchProgress ? (
        <div className="mb-4 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
          <div className="mb-2 flex items-center justify-between gap-3">
            <p className="font-body-sm text-body-sm text-on-surface-variant">
              批量测速进行中：已完成 {batchProgress.done} / {batchProgress.total} 个节点 ({progressPct}%)
            </p>
            <button
              type="button"
              className="font-label-md text-label-md text-on-surface-variant hover:text-on-surface"
              onClick={stopBatch}
            >
              停止测速
            </button>
          </div>
          <ProgressBar value={batchProgress.done} max={batchProgress.total} />
        </div>
      ) : null}

      <div className="mb-4 flex flex-wrap gap-2">
        <MotionSearch value={query} onChange={setQuery} />
        <select
          className="rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-md text-body-md"
          value={sourceFilter}
          onChange={(e) => setSourceFilter(e.target.value)}
          aria-label="来源"
        >
          <option value="">来源: 全部</option>
          {sources.map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
        <select
          className="rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-md text-body-md"
          value={typeFilter}
          onChange={(e) => setTypeFilter(e.target.value)}
          aria-label="协议"
        >
          <option value="ALL">协议: 全部</option>
          {nodeTypes.map((typ) => (
            <option key={typ} value={typ}>
              {typ}
            </option>
          ))}
        </select>
        <select
          className="rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-md text-body-md"
          value={stateFilter}
          onChange={(e) => setStateFilter(e.target.value as "ALL" | NodeUiState)}
          aria-label="状态"
        >
          {NODE_STATE_FILTERS.map((opt) => (
            <option key={opt.key} value={opt.key}>
              {opt.label}
            </option>
          ))}
        </select>
        <select
          className="rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-md text-body-md"
          value={sortKey}
          onChange={(e) => setSortKey(e.target.value as NodeSortKey)}
          aria-label="排序"
        >
          {NODE_SORT_OPTIONS.map((opt) => (
            <option key={opt.key} value={opt.key}>
              排序：{opt.label}
            </option>
          ))}
        </select>
      </div>

      <div className="mb-4 flex flex-wrap items-center gap-2">
        <select
          className="rounded-lg border border-outline-variant bg-surface px-3 py-1.5 font-body-sm text-body-sm"
          value={region}
          onChange={(e) => setRegion(e.target.value)}
          aria-label="人工地区标记"
        >
          <option value="ALL">人工地区标记: 全部 ({regionCounts.get("ALL") ?? 0})</option>
          {REGION_RULES.map((r) => {
            const n = regionCounts.get(r.key) ?? 0;
            if (n === 0) return null;
            return (
              <option key={r.key} value={r.key}>
                {r.label} ({n})
              </option>
            );
          })}
        </select>
        {(
          [
            ["ALL", "全部解锁"],
            ["LABELED", "已标注"],
            ["netflix", "NF✓"],
            ["youtube", "YT✓"],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            className={[
              "rounded-full px-3 py-1 font-label-md text-label-md",
              unlockFilter === key ? "bg-secondary-container text-on-secondary" : "border border-outline-variant",
            ].join(" ")}
            onClick={() => setUnlockFilter(key)}
          >
            {label}
          </button>
        ))}
        <OutlineBtn
          disabled={listBusy}
          onClick={() =>
            void run("跨订阅排行", async () => {
              const r = await api.nodesRank({
                source_id: sourceFilter || undefined,
                limit: 40,
              });
              setRankRows(r.results);
              const next: Record<string, string> = {};
              for (const row of r.results) {
                if (row.ok && row.delay_ms) {
                  next[row.node_id] = `${row.delay_ms} ms`;
                }
              }
              setLatencies((p) => ({ ...p, ...next }));
            })
          }
          icon="leaderboard"
        >
          跨订阅排行
        </OutlineBtn>
        {unlockProbeEnabled && (
          <OutlineBtn
            disabled={!!busy || !selectedId}
            onClick={() =>
              void run("解锁探测", async () => {
                const r = await api.nodesUnlockProbe({
                  node_ids: [selectedId],
                  targets: ["netflix"],
                  persist: true,
                });
                const row = r.results[0];
                if (!row?.ok) throw new Error(row?.error || "探测失败");
                const nf = row.targets?.netflix;
                return nf
                  ? `Netflix ${nf.status}${nf.region ? " · " + nf.region : ""}`
                  : "探测完成";
              })
            }
            icon="lock_open"
          >
            解锁探测
          </OutlineBtn>
        )}
        <Link
          to="/sources"
          className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
        >
          添加来源
        </Link>
      </div>

      {rankRows && rankRows.length > 0 && (
        <section className="mb-6 overflow-x-auto rounded-xl border border-outline-variant bg-surface-container-low p-4">
          <h2 className="mb-3 font-headline-sm text-headline-sm">跨订阅延迟排行（TCP）</h2>
          <table className="w-full min-w-[520px] text-left font-body-sm text-body-sm">
            <thead className="text-on-surface-variant">
              <tr>
                <th className="pb-2 pr-2">#</th>
                <th className="pb-2 pr-2">延迟</th>
                <th className="pb-2 pr-2">来源</th>
                <th className="pb-2 pr-2">节点</th>
              </tr>
            </thead>
            <tbody>
              {rankRows.map((row) => (
                <tr key={row.node_id} className="border-t border-outline-variant/60">
                  <td className="py-1.5 pr-2 font-mono-sm">{row.ok ? row.rank : "—"}</td>
                  <td className="py-1.5 pr-2">{row.ok ? `${row.delay_ms} ms` : row.error ?? "失败"}</td>
                  <td className="py-1.5 pr-2">{row.source_name}</td>
                  <td className="py-1.5">{row.name}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      <div className="overflow-x-auto rounded-xl border border-outline-variant">
        <table className="w-full min-w-[44rem] text-left font-body-sm text-body-sm">
          <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
            <tr>
              <th className="px-3 py-2">节点</th>
              <th className="px-3 py-2">地区</th>
              <th className="px-3 py-2">延迟</th>
              <th className="px-3 py-2">状态</th>
              <th className="px-3 py-2 text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-outline-variant/60">
            {sorted.length === 0 && (
              <tr>
                <td colSpan={5} className="px-3 py-8 text-center text-outline">
                  {nodes.length === 0
                    ? "暂无节点。请先在来源页导入订阅，或从 Clash 导入。"
                    : "没有符合筛选条件的节点。"}
                </td>
              </tr>
            )}
            {sorted.map((row) => {
              const testing = !!testingIds[row.node.id];
              const latency = latencies[row.node.id];
              const st = nodeUiState(row, { alive: !!alive, latency, testing });
              const delay = delayCell(latency, testing);
              const selected = row.selected;
              const transit = !!row.transit;
              const unlockChips = unlockSummaryChips(row.node.meta);
              const timeout = st.key === "timeout";
              return (
                <tr
                  key={row.node.id}
                  data-node-id={row.node.id}
                  data-node-name={row.node.name}
                  className="hover:bg-surface-container-low/80"
                >
                  <td className="px-3 py-2.5">
                    <div className="font-medium text-on-surface">{row.node.name}</div>
                    <div className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">
                      {row.source_name}
                      <span className="mx-1.5">·</span>
                      <span className="font-mono-sm text-mono-sm">{row.node.type}</span>
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5">
                      {unlockChips.map((chip) => (
                        <span
                          key={chip}
                          className="rounded-full border border-outline-variant bg-surface-container-low px-2 py-0.5 font-label-sm text-label-sm text-secondary"
                        >
                          {chip}
                        </span>
                      ))}
                      <button
                        type="button"
                        disabled={listBusy}
                        className="rounded-full border border-dashed border-outline-variant px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant hover:bg-surface-container-high"
                        title="点击切换 Netflix 解锁标注（未解锁→已解锁→封禁→清除）"
                        onClick={() =>
                          void run("解锁标注", () => cycleNodeUnlock(row.node.id, "netflix", row.node.meta))
                        }
                      >
                        NF±
                      </button>
                    </div>
                  </td>
                  <td className="px-3 py-2.5 text-on-surface-variant">
                    <div className="font-mono-sm text-mono-sm text-on-surface">{regionCode(row)}</div>
                    <div className="mt-0.5 font-label-sm text-label-sm">{regionManualLabel(row)}</div>
                  </td>
                  <td className={["px-3 py-2.5 font-mono-sm text-mono-sm", delay.fail ? "text-danger" : ""].join(" ")}>
                    {delay.text}
                  </td>
                  <td className="px-3 py-2.5">
                    <StatusBadge tone={st.tone} label={st.label} />
                    {transit ? (
                      <span className="ml-1.5 inline-flex items-center rounded-full bg-secondary/15 px-2 py-0.5 font-label-sm text-label-sm text-secondary">
                        中转
                      </span>
                    ) : null}
                  </td>
                  <td className="px-3 py-2.5">
                    <div className="flex flex-wrap items-center justify-end gap-2">
                      {chainMode && (
                        <button
                          type="button"
                          disabled={listBusy || selected}
                          onClick={() =>
                            void run("中转", async () => {
                              if (!selectedId) {
                                throw new Error("请先选择最终出口");
                              }
                              if (selectedId === row.node.id) {
                                throw new Error("中转不能与出口为同一节点");
                              }
                              await api.route(selectedId, row.node.id);
                              if (alive) await api.apply();
                            })
                          }
                          className={[
                            "font-label-md text-label-md hover:underline disabled:opacity-40",
                            transit ? "text-secondary" : "text-on-surface-variant",
                          ].join(" ")}
                        >
                          {transit ? "中转 ✓" : "中转"}
                        </button>
                      )}
                      {selected ? (
                        <span className="font-label-md text-label-md text-on-surface-variant">已选</span>
                      ) : (
                        <button
                          type="button"
                          disabled={listBusy}
                          className="font-label-md text-label-md text-secondary hover:underline disabled:opacity-40"
                          onClick={() =>
                            void run("选择", async () => {
                              await applyRoute(row.node.id);
                              return `已选择 ${row.node.name}`;
                            })
                          }
                        >
                          使用
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={listBusy}
                        className="font-label-md text-label-md text-secondary hover:underline disabled:opacity-40"
                        onClick={() =>
                          void run("测速", async () => {
                            setTestingIds((p) => ({ ...p, [row.node.id]: true }));
                            try {
                              const r = await api.nodeDelay(row.node.id);
                              setLatencies((p) => ({
                                ...p,
                                [row.node.id]: formatDelayLabel(r),
                              }));
                            } finally {
                              setTestingIds((p) => {
                                const next = { ...p };
                                delete next[row.node.id];
                                return next;
                              });
                            }
                          })
                        }
                      >
                        {testing ? "测速中" : timeout ? "重测" : "测速"}
                      </button>
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      <p className="mt-4 flex items-start gap-2 rounded-xl border border-outline-variant bg-surface-container-low px-3 py-2.5 font-body-sm text-body-sm text-on-surface-variant">
        <span className="material-symbols-outlined mt-0.5 text-[16px]" aria-hidden>
          info
        </span>
        <span>
          选择节点会保存出口选择，不会在测速时切换当前出口。地区标签为来源自带或人工标记，不代表实测出口位置；切换节点后需在顶部或概览「应用配置」才可生效。无链路时默认
          MATCH,REJECT，失败不回退直连。不展示节点服务器完整 IP。
        </span>
      </p>
    </div>
  );
}

function MotionErrBanner({
  err,
  msg,
  busy,
  onInit,
}: {
  err: string;
  msg: string;
  busy: boolean;
  onInit: () => void;
}) {
  const needInit = err.includes("尚未初始化");
  return (
    <div
      className={[
        "mb-4 flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2 font-body-sm text-body-sm",
        err ? "border-danger/40 text-danger" : "border-accent/40 text-accent",
      ].join(" ")}
    >
      <span className="whitespace-pre-line break-words">{err || msg}</span>
      {needInit && (
        <button
          type="button"
          disabled={busy}
          className="rounded-lg border border-outline-variant bg-surface px-3 py-1 font-label-md text-label-md text-on-surface hover:bg-surface-container-high"
          onClick={onInit}
        >
          初始化 store
        </button>
      )}
    </div>
  );
}

function MotionSearch({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <div className="relative min-w-[220px] flex-1">
      <span className="material-symbols-outlined absolute left-3 top-1/2 -translate-y-1/2 text-[18px] text-outline">
        search
      </span>
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder="搜索节点名称或来源…"
        className="w-full rounded-lg border border-outline-variant bg-surface py-2 pl-10 pr-3 font-body-md text-body-md outline-none focus:border-secondary"
      />
    </div>
  );
}

function PrimaryBtn(props: React.ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      className="rounded-lg bg-primary-container px-4 py-2 font-label-md text-label-md text-on-primary disabled:opacity-40"
      {...props}
    />
  );
}

function OutlineBtn({
  icon,
  children,
  ...props
}: React.ButtonHTMLAttributes<HTMLButtonElement> & { icon?: string }) {
  return (
    <button
      type="button"
      className="inline-flex items-center gap-1 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-40"
      {...props}
    >
      {icon && <span className="material-symbols-outlined text-[16px]">{icon}</span>}
      {children}
    </button>
  );
}
