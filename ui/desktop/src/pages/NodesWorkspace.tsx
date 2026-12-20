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
  nodeRowStatus,
  type NodeUiState,
} from "../lib/nodeStatus";
import { NODE_SORT_OPTIONS, sortNodeRows, type NodeSortKey } from "../lib/nodeList";
import {
  nodeHasUnlockMeta,
  nodeHasUnlockedService,
  unlockSummaryChips,
  type NodeMeta,
} from "../lib/unlockMeta";
import { formatRouteHopLabel, routeHasRelay } from "../lib/route";
import { REGION_RULES, regionForNodeName } from "../lib/region";
import { formatImportResult, skipSummaryParts } from "../lib/skipSummary";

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
  const [sortKey, setSortKey] = useState<NodeSortKey>("region");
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
  const advancedRoute =
    routeHops.length > 2 || routeHasRelay(routeHops);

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
  const transitId =
    status?.transit_node?.id ?? status?.route_hops?.[0]?.node_id ?? "";
  const transitName = status?.transit_node?.name ?? (transitId ? "已选" : "未选择");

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

  const grouped = useMemo(() => {
    const m = new Map<string, NodeRow[]>();
    for (const row of filtered) {
      const { key, label } = regionForNodeName(row.node.name);
      const k = `${key}|${label}`;
      if (!m.has(k)) m.set(k, []);
      m.get(k)!.push(row);
    }
    return [...m.entries()].sort((a, b) => a[0].localeCompare(b[0]));
  }, [filtered]);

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

  function renderNodeRow(row: NodeRow) {
    return (
      <NodeRowItem
        key={row.node.id}
        row={row}
        chainMode={chainMode}
        busy={listBusy}
        alive={!!alive}
        testing={!!testingIds[row.node.id]}
        latency={latencies[row.node.id]}
        onSelect={() => void run("选择", () => applyRoute(row.node.id))}
        onTransit={() =>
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
        onTest={() =>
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
        onToggleUnlock={(service) =>
          void run("解锁标注", () => cycleNodeUnlock(row.node.id, service, row.node.meta))
        }
      />
    );
  }

  return (
    <div>
      <StitchLayout
        icon="hub"
        title="节点"
        subtitle={
          <>
            选择出口、测速与人工地区标记。两跳链式在此配置；多跳见{" "}
            <Link className="text-secondary underline" to="/routes">
              链路
            </Link>
            。
          </>
        }
        actions={
          batchRunning ? (
            <OutlineBtn onClick={stopBatch} icon="stop">
              停止测速
            </OutlineBtn>
          ) : (
            <OutlineBtn
              disabled={listBusy || filtered.length === 0}
              onClick={() => void startBatch(filtered.map((r) => r.node.id))}
              icon="speed"
            >
              批量测速
            </OutlineBtn>
          )
        }
      />

      {(err || msg) && (
        <MotionErrBanner
          err={err}
          msg={msg}
          busy={!!busy}
          onInit={() => void run("初始化", api.init)}
        />
      )}

      {batchProgress ? (
        <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
          <div className="min-w-0 flex-1">
            <ProgressBar value={batchProgress.done} max={batchProgress.total} label="批量测速进行中" />
          </div>
          <OutlineBtn onClick={stopBatch} icon="stop">
            停止测速
          </OutlineBtn>
        </div>
      ) : null}

      <Card className="mb-6">
        <CardHeader
          icon="folder_open"
          title="从 Clash 配置导入"
          subtitle="自动扫描本机常见 Clash / mihomo 配置目录"
          action={
            <button
              type="button"
              disabled={!!busy || detecting}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={() => void detect()}
            >
              <span className="material-symbols-outlined text-[16px]">refresh</span>
              重新检测
            </button>
          }
        />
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
                      {c.location}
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
        <p className="mt-4 border-t border-outline-variant pt-4 font-body-sm text-body-sm text-on-surface-variant">
          导入后选择出口并「应用代理」。原软件的分组、分流与监听端口仍由原软件管理。
        </p>
      </Card>

      <Card className="mb-6">
        <CardHeader title="配置连接方式" />
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          直接使用一个出口，或经中转连接住宅代理（链式：P1）。
        </p>
        <div className="mb-6 flex justify-end">
          <div className="inline-flex rounded-lg border border-outline-variant p-0.5">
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
                chainMode ? "bg-surface-container-highest text-on-surface" : "text-on-surface-variant opacity-60",
              ].join(" ")}
              onClick={() => setChainMode(true)}
            >
              链式代理
            </button>
          </div>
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
          <>
            <div className="mb-4 flex items-start gap-3">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-outline-variant font-label-md text-label-md">
                1
              </span>
              <div className="flex-1">
                <p className="font-body-md text-body-md font-medium">中转（第一跳）</p>
                <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
                  当前：<span className="text-on-surface">{transitName}</span>
                </p>
              </div>
            </div>
            <div className="mb-4 flex items-start gap-3">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-outline-variant font-label-md text-label-md">
                2
              </span>
              <div className="flex-1">
                <p className="font-body-md text-body-md font-medium">最终出口（第二跳）</p>
                <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
                  当前：<span className="text-on-surface">{selectedName}</span>
                  {ver && <span className="ml-2 text-outline">· {ver}</span>}
                </p>
              </div>
            </div>
            {!advancedRoute && (
              <FlowPath transit={transitId ? transitName : undefined} exit={selectedName} />
            )}
            {!advancedRoute && !transitId && (
              <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
                在节点列表中点击「+ 中转」选择第一跳，再「设为出口」选择第二跳。
              </p>
            )}
          </>
        ) : (
          <>
            <div className="mb-4 flex items-start gap-3">
              <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-outline-variant font-label-md text-label-md">
                1
              </span>
              <div className="flex-1">
                <p className="font-body-md text-body-md font-medium">最终出口</p>
                <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
                  当前：<span className="text-on-surface">{selectedName}</span>
                  {ver && <span className="ml-2 text-outline">· {ver}</span>}
                </p>
              </div>
            </div>
            <FlowPath exit={selectedName} />
          </>
        )}

        <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-outline-variant pt-4">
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
            <OutlineBtn disabled={!!busy} onClick={() => void run("应用", api.apply)} icon="refresh">
              重新应用
            </OutlineBtn>
            {!alive && (
              <PrimaryBtn disabled={!!busy} onClick={() => void run("启动", api.start)}>
                启动核心
              </PrimaryBtn>
            )}
          </div>
        </div>
      </Card>

      <section>
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 className="font-headline-sm text-headline-sm">节点</h2>
          <Link
            to="/sources"
            className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
          >
            + 添加来源
          </Link>
        </div>

        <div className="mb-4 flex flex-wrap gap-2">
          <MotionSearch value={query} onChange={setQuery} />
          <select
            className="rounded-lg border border-outline-variant bg-surface px-3 py-2 font-body-md text-body-md"
            value={sourceFilter}
            onChange={(e) => setSourceFilter(e.target.value)}
            aria-label="来源"
          >
            <option value="">全部来源</option>
            {sources.map(([id, name]) => (
              <option key={id} value={id}>
                {name}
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
                {opt.label}
              </option>
            ))}
          </select>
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
          {batchRunning ? (
            <OutlineBtn onClick={stopBatch} icon="stop">
              停止测速
            </OutlineBtn>
          ) : (
            <OutlineBtn
              disabled={listBusy || filtered.length === 0}
              onClick={() => void startBatch(filtered.map((r) => r.node.id))}
              icon="speed"
            >
              测速
            </OutlineBtn>
          )}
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

        <MotionChips region={region} setRegion={setRegion} counts={regionCounts} />

        <div className="mb-4 flex flex-wrap gap-2">
          <button
            type="button"
            className={[
              "rounded-full px-3 py-1 font-label-md text-label-md",
              typeFilter === "ALL" ? "bg-secondary-container text-on-secondary" : "border border-outline-variant",
            ].join(" ")}
            onClick={() => setTypeFilter("ALL")}
          >
            全部协议
          </button>
          <span className="mx-1 text-on-surface-variant">|</span>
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
          {nodeTypes.map((typ) => (
            <button
              key={typ}
              type="button"
              className={[
                "rounded-full px-3 py-1 font-label-md text-label-md font-mono-sm",
                typeFilter === typ ? "bg-secondary-container text-on-secondary" : "border border-outline-variant",
              ].join(" ")}
              onClick={() => setTypeFilter(typ)}
            >
              {typ}
            </button>
          ))}
        </div>

        {sortKey === "region"
          ? grouped.map(([key, rows]) => {
              const label = key.split("|")[1] ?? key;
              return (
                <MotionGroup key={key} label={label} count={rows.length}>
                  {rows.map((row) => renderNodeRow(row))}
                </MotionGroup>
              );
            })
          : (
            <MotionGroup
              label={NODE_SORT_OPTIONS.find((o) => o.key === sortKey)?.label ?? "节点"}
              count={sorted.length}
            >
              {sorted.map((row) => renderNodeRow(row))}
            </MotionGroup>
          )}
      </section>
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

function Card({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <section
      className={["rounded-xl border border-outline-variant bg-surface-container-low p-5", className].join(" ")}
    >
      {children}
    </section>
  );
}

function CardHeader({
  icon,
  title,
  subtitle,
  action,
}: {
  icon?: string;
  title: string;
  subtitle?: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
      <div className="flex min-w-0 items-start gap-2.5">
        {icon ? (
          <span className="material-symbols-outlined mt-0.5 text-[20px] text-on-surface-variant">{icon}</span>
        ) : null}
        <div>
          <h2 className="font-headline-sm text-headline-sm">{title}</h2>
          {subtitle ? (
            <p className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">{subtitle}</p>
          ) : null}
        </div>
      </div>
      {action}
    </div>
  );
}

function FlowPath({ transit, exit }: { transit?: string; exit: string }) {
  return (
    <div className="flex flex-wrap items-center gap-2 font-body-sm text-body-sm text-on-surface-variant">
      <Pill>proxyctl</Pill>
      <span>→</span>
      {transit ? (
        <>
          <Pill>中转 {transit}</Pill>
          <span>→</span>
        </>
      ) : null}
      <Pill accent>出口 {exit}</Pill>
      <span>→</span>
      <Pill>目标网站</Pill>
    </div>
  );
}

function Pill({ children, accent }: { children: React.ReactNode; accent?: boolean }) {
  return (
    <span
      className={[
        "rounded-lg px-2.5 py-1",
        accent ? "bg-secondary/20 text-secondary" : "bg-surface-container-high text-on-surface",
      ].join(" ")}
    >
      {children}
    </span>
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
        placeholder="搜索节点、来源或协议"
        className="w-full rounded-lg border border-outline-variant bg-surface py-2 pl-10 pr-3 font-body-md text-body-md outline-none focus:border-secondary"
      />
    </div>
  );
}

function MotionChips({
  region,
  setRegion,
  counts,
}: {
  region: string;
  setRegion: (r: string) => void;
  counts: Map<string, number>;
}) {
  const chips = [{ key: "ALL", label: "全部" }, ...REGION_RULES.map((r) => ({ key: r.key, label: r.label }))];
  return (
    <div className="mb-6">
      <p className="mb-2 font-label-md text-label-md text-on-surface-variant">人工地区标记（按节点名称）</p>
      <div className="flex flex-wrap gap-2">
      {chips.map((c) => {
        const n = counts.get(c.key) ?? 0;
        if (c.key !== "ALL" && n === 0) return null;
        return (
          <button
            key={c.key}
            type="button"
            onClick={() => setRegion(c.key)}
            className={[
              "rounded-full px-3 py-1 font-label-md text-label-md transition-colors",
              region === c.key
                ? "bg-secondary text-white"
                : "border border-outline-variant text-on-surface-variant hover:border-outline",
            ].join(" ")}
          >
            {c.label} {n}
          </button>
        );
      })}
      </div>
    </div>
  );
}

function MotionGroup({
  label,
  count,
  children,
}: {
  label: string;
  count: number;
  children: React.ReactNode;
}) {
  return (
    <MotionSection className="mb-6 overflow-hidden rounded-xl border border-outline-variant">
      <div className="flex items-center justify-between border-b border-outline-variant bg-surface-container px-4 py-2.5">
        <span className="font-body-md text-body-md font-medium">
          {label} <span className="text-on-surface-variant">{count}</span>
        </span>
      </div>
      <ul className="divide-y divide-outline-variant">{children}</ul>
    </MotionSection>
  );
}

function MotionSection(props: React.HTMLAttributes<HTMLElement>) {
  return <section {...props} />;
}

function NodeRowItem({
  row,
  chainMode,
  busy,
  alive,
  testing,
  latency,
  onSelect,
  onTransit,
  onTest,
  onToggleUnlock,
}: {
  row: NodeRow;
  chainMode: boolean;
  busy: boolean;
  alive: boolean;
  testing: boolean;
  latency?: string;
  onSelect: () => void;
  onTransit: () => void;
  onTest: () => void;
  onToggleUnlock: (service: string) => void;
}) {
  const unlockChips = unlockSummaryChips(row.node.meta);
  const selected = row.selected;
  const transit = !!row.transit;
  const st = nodeRowStatus(row, { alive, latency, testing });
  return (
    <li
      data-node-id={row.node.id}
      data-node-name={row.node.name}
      className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 hover:bg-surface-container-low"
    >
      <div>
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-body-md text-body-md font-medium">{row.node.name}</span>
          <StatusBadge tone={st.tone} label={st.label} />
          {transit && (
            <span className="inline-flex items-center gap-1 rounded-full bg-secondary/15 px-2 py-0.5 font-label-sm text-label-sm text-secondary">
              中转
            </span>
          )}
        </div>
        <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
          {row.source_name} · {row.node.type} · 人工地区 {regionForNodeName(row.node.name).label}
          {latency && !testing ? ` · 实测 ${latency}` : ""}
        </p>
        {(unlockChips.length > 0 || !busy) && (
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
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
              disabled={busy}
              className="rounded-full border border-dashed border-outline-variant px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant hover:bg-surface-container-high"
              title="点击切换 Netflix 解锁标注（未解锁→已解锁→封禁→清除）"
              onClick={() => onToggleUnlock("netflix")}
            >
              NF±
            </button>
          </div>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {chainMode && (
          <button
            type="button"
            disabled={busy || selected}
            onClick={onTransit}
            className={[
              "rounded-lg border px-2.5 py-1 font-label-md text-label-md",
              transit
                ? "border-secondary bg-secondary/15 text-secondary"
                : "border-outline-variant text-on-surface-variant hover:bg-surface-container-high",
            ].join(" ")}
          >
            {transit ? "中转 ✓" : "+ 中转"}
          </button>
        )}
        <button
          type="button"
          disabled={busy}
          onClick={onSelect}
          className={[
            "rounded-lg px-2.5 py-1 font-label-md text-label-md",
            selected
              ? "bg-primary-container text-on-primary"
              : "border border-outline-variant hover:bg-surface-container-high",
          ].join(" ")}
        >
          {selected ? "出口 ✓" : "设为出口"}
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={onTest}
          className="min-w-[72px] rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container-high"
        >
          {latency ?? "未测速"}
        </button>
      </div>
    </li>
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