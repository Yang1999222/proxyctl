import { useEffect, useMemo, useState } from "react";
import type {
  DelayResult,
  NodeRow,
  ResidentialSlotsResponse,
  Status,
} from "../../api";
import type { ChainDraft, EntryMode, NodeDelayMap } from "../../lib/chainBuilder";

const UNLOCK_DISPLAY: Record<string, string> = {
  netflix: "Netflix",
  openai: "ChatGPT",
  chatgpt: "ChatGPT",
  youtube: "YouTube",
  disney: "Disney+",
  claude: "Claude",
};

type FlowchartCanvasProps = {
  draft: ChainDraft;
  nodes: NodeRow[];
  filteredEntryCandidates: NodeRow[];
  delays: NodeDelayMap;
  status: Status | null;
  residential: ResidentialSlotsResponse | null;
  ruleCount: number;
  dnsProtectionOn: boolean;
  dnsBusy: boolean;
  egressBusy: boolean;
  entryProbeBusy: boolean;
  egressResult: DelayResult | null;
  chainLatencyMs?: number;
  onRenameDraft: (name: string) => void;
  onChangeEntryMode: (mode: EntryMode) => void;
  onRemoveEntryHop: () => void;
  onAddEntryHop: () => void;
  onOpenPicker: (mode: "entry-single" | "entry-group" | "landing") => void;
  onTestEntryBatch: () => void;
  onCheckEgress: () => void;
  onToggleDnsProtection: (next: boolean) => void;
};

export function FlowchartCanvas({
  draft,
  nodes,
  filteredEntryCandidates,
  delays,
  status,
  residential,
  ruleCount,
  dnsProtectionOn,
  dnsBusy,
  egressBusy,
  entryProbeBusy,
  egressResult,
  chainLatencyMs,
  onRenameDraft,
  onChangeEntryMode,
  onRemoveEntryHop,
  onAddEntryHop,
  onOpenPicker,
  onTestEntryBatch,
  onCheckEgress,
  onToggleDnsProtection,
}: FlowchartCanvasProps) {
  const [zoom, setZoom] = useState(100);
  const [editingName, setEditingName] = useState(false);
  const [nameInput, setNameInput] = useState(draft.name);

  useEffect(() => {
    setNameInput(draft.name);
    setEditingName(false);
  }, [draft.id, draft.name]);

  const coreAlive = !!status?.core.controller_alive;
  const port = status?.port && status.port > 0 ? status.port : 17890;

  const hasEntryHop =
    (draft.entryMode === "group" && !!draft.entrySourceId.trim()) ||
    (draft.entryMode === "single" && !!draft.entryNodeId.trim());

  const entryNode = useMemo(
    () => nodes.find((r) => r.node.id === draft.entryNodeId),
    [nodes, draft.entryNodeId],
  );

  const landingNode = useMemo(
    () => nodes.find((r) => r.node.id === draft.landingNodeId),
    [nodes, draft.landingNodeId],
  );

  const entrySourceName = useMemo(() => {
    const match = nodes.find((r) => r.source_id === draft.entrySourceId);
    return match?.source_name ?? (draft.entrySourceId || "未选择来源");
  }, [nodes, draft.entrySourceId]);

  const hopCount =
    (hasEntryHop ? 1 : 0) +
    draft.extraMiddleHops.length +
    (draft.landingNodeId.trim() ? 1 : 0);

  const hopLabel =
    hopCount <= 1
      ? "单跳直连"
      : hopCount === 2
        ? "双跳链式"
        : `${hopCount} 跳链式`;

  const subtitleLatency =
    typeof chainLatencyMs === "number" && chainLatencyMs > 0
      ? `端到端 ${chainLatencyMs} ms`
      : landingNode
        ? "待测速"
        : "请选择落地节点";

  const activeResidentialSlot = useMemo(() => {
    if (!residential) return null;
    const active = residential.slots.find((s) => s.index === residential.active_slot);
    if (active?.uri_configured) return active;
    return residential.slots.find((s) => s.uri_configured) ?? null;
  }, [residential]);

  const landingUnlockChips = useMemo(() => {
    const unlock = landingNode?.node.meta?.unlock;
    if (!unlock) return [];
    return Object.entries(unlock).map(([key, entry]) => {
      const name = UNLOCK_DISPLAY[key.toLowerCase()] ?? key;
      const unlocked = entry.status === "unlocked";
      const suffix = unlocked ? "✓" : entry.status === "blocked" ? "✗" : "?";
      const regionTag = unlocked && entry.region ? `·${entry.region}` : "";
      return {
        key,
        label: `${name}${regionTag} ${suffix}`,
        unlocked,
      };
    });
  }, [landingNode]);

  const topGroupCandidates = useMemo(
    () => filteredEntryCandidates.slice(0, 4),
    [filteredEntryCandidates],
  );

  const fastestCandidateId = useMemo(() => {
    let bestId = "";
    let bestMs = Number.POSITIVE_INFINITY;
    for (const row of topGroupCandidates) {
      const d = delays[row.node.id];
      if (d?.ok && typeof d.delay_ms === "number" && d.delay_ms > 0 && d.delay_ms < bestMs) {
        bestMs = d.delay_ms;
        bestId = row.node.id;
      }
    }
    return bestId || topGroupCandidates[0]?.node.id || "";
  }, [topGroupCandidates, delays]);

  const egressDisplay =
    egressResult?.egress_ip ||
    status?.diagnostics?.bound_ipv4?.trim() ||
    "未检测";

  function commitName() {
    const trimmed = nameInput.trim();
    if (trimmed && trimmed !== draft.name) {
      onRenameDraft(trimmed);
    } else {
      setNameInput(draft.name);
    }
    setEditingName(false);
  }

  return (
    <section className="dot-grid-canvas flex min-h-0 min-w-0 flex-1 flex-col gap-3 overflow-hidden border-r border-outline-variant p-4 lg:p-5">
      {/* Canvas Top Bar */}
      <div className="flex shrink-0 items-center justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-0.5">
          {editingName ? (
            <input
              type="text"
              autoFocus
              value={nameInput}
              onChange={(e) => setNameInput(e.target.value)}
              onBlur={commitName}
              onKeyDown={(e) => {
                if (e.key === "Enter") commitName();
                if (e.key === "Escape") {
                  setNameInput(draft.name);
                  setEditingName(false);
                }
              }}
              aria-label="链路名称"
              className="w-64 max-w-full rounded border border-secondary bg-surface-container-lowest px-2 py-0.5 font-body-md text-body-md font-semibold text-on-surface focus:outline-none"
            />
          ) : (
            <button
              type="button"
              onClick={() => setEditingName(true)}
              title="点击编辑链路名称"
              className="group flex min-w-0 items-center gap-1.5 text-left"
            >
              <span className="truncate font-body-md text-body-md font-semibold text-on-surface">
                {draft.name || "未命名链路"}
              </span>
              <span className="material-symbols-outlined text-[14px] text-on-surface-variant opacity-0 transition-opacity group-hover:opacity-100">
                edit
              </span>
              {draft.dirty && (
                <span className="shrink-0 rounded bg-amber-500/15 px-1.5 py-0.5 font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
                  {draft.id ? "待应用" : "草稿"}
                </span>
              )}
            </button>
          )}
          <span className="truncate font-mono-sm text-mono-sm text-on-surface-variant">
            {hopLabel} · {subtitleLatency}
          </span>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <div className="inline-flex items-center rounded-full border border-outline-variant bg-surface-container-lowest font-mono-sm text-mono-sm text-on-surface shadow-xs">
            <button
              type="button"
              onClick={() => setZoom((z) => Math.max(70, z - 10))}
              aria-label="缩小画布"
              className="rounded-l-full px-2.5 py-1 transition-colors hover:bg-surface-container-low"
            >
              −
            </button>
            <span className="min-w-[44px] border-x border-outline-variant px-2 py-1 text-center">
              {zoom}%
            </span>
            <button
              type="button"
              onClick={() => setZoom((z) => Math.min(130, z + 10))}
              aria-label="放大画布"
              className="rounded-r-full px-2.5 py-1 transition-colors hover:bg-surface-container-low"
            >
              +
            </button>
          </div>
          <button
            type="button"
            onClick={() => setZoom(100)}
            className="inline-flex items-center gap-1 whitespace-nowrap rounded-full border border-outline-variant bg-surface-container-lowest px-3 py-1 font-label-md text-label-md text-on-surface shadow-xs transition-colors hover:bg-surface-container-low"
          >
            <span className="material-symbols-outlined text-[15px]">account_tree</span>
            <span>自动布局</span>
          </button>
        </div>
      </div>

      {/* Vertical Flowchart */}
      <div className="min-h-0 flex-1 overflow-y-auto overflow-x-auto py-1">
        <div
          className="mx-auto flex w-full origin-top flex-col items-center transition-transform duration-150"
          style={{ transform: `scale(${zoom / 100})` }}
        >
        {/* Node 1: Local Core */}
        <div className="w-[420px] max-w-full rounded-lg border border-outline-variant bg-surface-container-lowest p-3.5 shadow-xs">
          <div className="mb-1.5 flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <span className="material-symbols-outlined text-[16px] text-on-surface-variant">
                laptop_mac
              </span>
              <span className="font-label-sm text-label-sm text-on-surface-variant">本地核心</span>
            </div>
            {coreAlive ? (
              <span className="inline-flex items-center gap-1.5 rounded-full border border-secondary/30 bg-secondary-container/25 px-2 py-0.5 font-mono-sm text-mono-sm text-secondary">
                <span className="h-1.5 w-1.5 rounded-full bg-secondary" />
                监听中 :{port}
              </span>
            ) : (
              <span className="inline-flex items-center gap-1.5 rounded-full border border-outline-variant bg-surface-container-low px-2 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                <span className="h-1.5 w-1.5 rounded-full bg-outline" />
                已停止
              </span>
            )}
          </div>
          <div className="flex items-baseline justify-between gap-2">
            <div className="font-body-md text-body-md font-semibold text-on-surface">
              本机 / mihomo
            </div>
            <div className="font-mono-sm text-mono-sm text-on-surface-variant">
              127.0.0.1:{port}
            </div>
          </div>
        </div>

        {/* Connector 1 */}
        <div className="flex flex-col items-center py-0.5 text-outline">
          <div className="h-5 w-px bg-outline-variant" />
          <span className="material-symbols-outlined -mt-1.5 text-[16px]">arrow_downward</span>
        </div>

        {/* Node 2: 01 Entry Hop */}
        {hasEntryHop ? (
          <div className="w-[420px] max-w-full rounded-lg border border-outline-variant bg-surface-container-lowest p-3.5 shadow-xs">
            <div className="mb-2 flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-1.5">
                <span className="shrink-0 rounded border border-outline-variant bg-surface-container-low px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                  01 入口跳
                </span>
                <span className="shrink-0 font-label-sm text-label-sm text-on-surface-variant">
                  前置入口
                </span>
                <div
                  className="inline-flex rounded-lg border border-outline-variant bg-surface-container-low p-0.5"
                  role="group"
                  aria-label="入口模式"
                >
                  <button
                    type="button"
                    onClick={() => onChangeEntryMode("single")}
                    className={[
                      "rounded px-2 py-0.5 font-label-sm text-label-sm transition-colors",
                      draft.entryMode === "single"
                        ? "border border-outline-variant bg-surface-container-lowest font-medium text-on-surface"
                        : "text-on-surface-variant hover:text-on-surface",
                    ].join(" ")}
                  >
                    指定节点
                  </button>
                  <button
                    type="button"
                    onClick={() => onChangeEntryMode("group")}
                    className={[
                      "rounded px-2 py-0.5 font-label-sm text-label-sm transition-colors",
                      draft.entryMode === "group"
                        ? "border border-outline-variant bg-surface-container-lowest font-medium text-on-surface"
                        : "text-on-surface-variant hover:text-on-surface",
                    ].join(" ")}
                  >
                    策略组
                  </button>
                </div>
              </div>

              <div className="flex shrink-0 items-center gap-1.5">
                <button
                  type="button"
                  onClick={() =>
                    onOpenPicker(
                      draft.entryMode === "group" ? "entry-group" : "entry-single",
                    )
                  }
                  className="font-label-sm text-label-sm text-on-surface-variant transition-colors hover:text-secondary"
                >
                  更换
                </button>
                <button
                  type="button"
                  onClick={onRemoveEntryHop}
                  title="移除入口跳（改为单跳直连落地）"
                  aria-label="移除入口跳"
                  className="rounded p-0.5 text-on-surface-variant/70 transition-colors hover:bg-surface-container-low hover:text-danger"
                >
                  <span className="material-symbols-outlined text-[14px]">close</span>
                </button>
              </div>
            </div>

            {draft.entryMode === "group" ? (
              <div>
                <div className="mb-2 flex items-center justify-between gap-2 rounded-lg border border-outline-variant bg-surface-container-low px-2.5 py-1.5">
                  <span className="truncate font-body-md text-body-md font-semibold text-on-surface">
                    {draft.entryStrategy === "fallback" ? "入口-故障转移" : "入口-自动选择"}
                    <span className="ml-1.5 font-mono-sm text-mono-sm font-normal text-on-surface-variant">
                      · {entrySourceName}
                    </span>
                  </span>
                  <span className="shrink-0 font-mono-sm text-mono-sm text-on-surface-variant">
                    {draft.entryStrategy}
                  </span>
                </div>

                {topGroupCandidates.length > 0 ? (
                  <div className="mb-2 grid grid-cols-2 gap-2">
                    {topGroupCandidates.slice(0, 2).map((row) => {
                      const d = delays[row.node.id];
                      const isBest = row.node.id === fastestCandidateId;
                      return (
                        <div
                          key={row.node.id}
                          className={[
                            "flex items-center justify-between gap-1.5 rounded border px-2.5 py-1.5 font-mono-sm text-mono-sm",
                            isBest
                              ? "border-secondary/35 bg-secondary-container/25"
                              : "border-outline-variant bg-surface-container-low/60",
                          ].join(" ")}
                        >
                          <span className="flex min-w-0 items-center gap-1.5 truncate text-on-surface">
                            {isBest && (
                              <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-secondary" />
                            )}
                            <span className="truncate">{row.node.name}</span>
                          </span>
                          <span
                            className={[
                              "shrink-0 rounded px-1.5 py-0.5 text-[11px]",
                              d?.ok && typeof d.delay_ms === "number"
                                ? isBest
                                  ? "bg-secondary-container/60 text-secondary"
                                  : "bg-surface-container text-on-surface-variant"
                                : d?.ok === false
                                  ? "text-danger"
                                  : "text-on-surface-variant/70",
                            ].join(" ")}
                          >
                            {d?.ok && typeof d.delay_ms === "number"
                              ? `${d.delay_ms} ms`
                              : d?.ok === false
                                ? "超时"
                                : "—"}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                ) : (
                  <div className="mb-2 rounded border border-outline-variant bg-surface-container-low/60 px-2.5 py-2 font-body-sm text-body-sm text-on-surface-variant">
                    当前筛选条件下暂无候选节点
                  </div>
                )}

                <div className="flex items-center justify-between gap-2">
                  <span className="font-label-sm text-label-sm text-on-surface-variant/85">
                    共 {filteredEntryCandidates.length} 个候选节点 ·{" "}
                    {draft.entryStrategy === "fallback" ? "故障转移" : "每 300s 自动测速"}
                  </span>
                  <button
                    type="button"
                    disabled={entryProbeBusy || filteredEntryCandidates.length === 0}
                    onClick={onTestEntryBatch}
                    className="shrink-0 rounded border border-outline-variant bg-surface-container-low/60 px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-secondary disabled:opacity-45"
                  >
                    {entryProbeBusy ? "测速中…" : "测速"}
                  </button>
                </div>
              </div>
            ) : (
              <div>
                <div className="flex items-center justify-between gap-2 rounded-lg border border-secondary/30 bg-secondary-container/20 px-2.5 py-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-secondary" />
                    <span className="truncate font-body-md text-body-md font-semibold text-on-surface">
                      {entryNode?.node.name ?? "未选择入口节点"}
                    </span>
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    {entryNode && delays[entryNode.node.id]?.ok && (
                      <span className="rounded bg-secondary-container/60 px-1.5 py-0.5 font-mono-sm text-mono-sm text-secondary">
                        {delays[entryNode.node.id]?.delay_ms} ms
                      </span>
                    )}
                    <button
                      type="button"
                      disabled={entryProbeBusy || !entryNode}
                      onClick={onTestEntryBatch}
                      className="rounded border border-outline-variant bg-surface-container-lowest px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant transition-colors hover:text-secondary disabled:opacity-45"
                    >
                      {entryProbeBusy ? "测速中…" : "测速"}
                    </button>
                  </div>
                </div>
                <div className="mt-2 font-label-sm text-label-sm text-on-surface-variant/85">
                  已锁定单个前置节点 · 不参与自动切换
                </div>
              </div>
            )}
          </div>
        ) : (
          <div className="flex w-[420px] max-w-full items-center justify-between gap-3 rounded-lg border border-dashed border-outline-variant bg-surface-container-lowest/80 px-3.5 py-2.5">
            <span className="font-body-sm text-body-sm text-on-surface-variant">
              单跳模式（直连落地节点，无前置入口）
            </span>
            <button
              type="button"
              onClick={onAddEntryHop}
              className="shrink-0 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-sm text-label-sm text-on-surface transition-colors hover:border-secondary hover:text-secondary"
            >
              + 添加前置入口
            </button>
          </div>
        )}

        {/* Connector 2: dialer-proxy */}
        {hasEntryHop ? (
          <div className="flex flex-col items-center py-0.5 text-secondary">
            <span className="h-1.5 w-1.5 rounded-full bg-secondary" />
            <div className="h-3 w-px bg-secondary" />
            <span className="my-0.5 rounded-full border border-secondary/40 bg-surface-container-lowest px-2.5 py-0.5 font-mono-sm text-mono-sm text-secondary shadow-xs">
              {draft.entryMode === "group" ? "dialer-proxy · 自动故障转移" : "dialer-proxy"}
            </span>
            <div className="h-3 w-px bg-secondary" />
            <span className="h-1.5 w-1.5 rounded-full bg-secondary" />
            <span className="material-symbols-outlined -mt-1 text-[16px]">arrow_downward</span>
          </div>
        ) : (
          <div className="flex flex-col items-center py-0.5 text-outline">
            <div className="h-5 w-px bg-outline-variant" />
            <span className="material-symbols-outlined -mt-1.5 text-[16px]">arrow_downward</span>
          </div>
        )}

        {/* Node 3: 02 Landing Node (Fixed IP) */}
        <div
          className={[
            "w-[420px] max-w-full overflow-hidden rounded-lg border bg-surface-container-lowest shadow-xs",
            landingNode ? "border-secondary/60" : "border-amber-400/70",
          ].join(" ")}
        >
          <div
            className={`h-1 w-full ${landingNode ? "bg-secondary/80" : "bg-amber-400"}`}
          />
          <div className="p-3.5">
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="rounded border border-secondary/30 bg-secondary-container/30 px-1.5 py-0.5 font-mono-sm text-mono-sm font-medium text-secondary">
                  02 落地跳
                </span>
                <span className="font-label-sm text-label-sm font-medium text-secondary">
                  落地节点（固定 IP）
                </span>
                {landingNode && (
                  <span className="rounded border border-outline-variant bg-surface-container-low px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface">
                    {landingNode.node.type}
                  </span>
                )}
              </div>
              <button
                type="button"
                onClick={() => onOpenPicker("landing")}
                className="font-label-sm text-label-sm text-on-surface-variant transition-colors hover:text-secondary"
              >
                更换
              </button>
            </div>

            <div className="mb-2 flex items-center justify-between gap-2">
              <div className="min-w-0 truncate font-body-md text-body-md font-semibold text-on-surface">
                {landingNode?.node.name ?? "未选择落地节点（请点击更换）"}
              </div>
              {activeResidentialSlot && (
                <span className="shrink-0 rounded bg-secondary-container/60 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
                  {activeResidentialSlot.label || `住宅槽 ${activeResidentialSlot.index}`}
                </span>
              )}
            </div>

            {landingUnlockChips.length > 0 ? (
              <div className="flex flex-wrap gap-1.5 font-label-sm text-label-sm">
                {landingUnlockChips.map((chip) => (
                  <span
                    key={chip.key}
                    className={[
                      "rounded border border-outline-variant bg-surface-container-low px-1.5 py-0.5",
                      chip.unlocked ? "text-secondary" : "text-on-surface-variant",
                    ].join(" ")}
                  >
                    {chip.label}
                  </span>
                ))}
              </div>
            ) : (
              <div className="font-label-sm text-label-sm text-on-surface-variant/80">
                {landingNode
                  ? `来源：${landingNode.source_name}`
                  : "固定 IP 落地缺失时将按安全策略返回 REJECT"}
              </div>
            )}
          </div>
        </div>

        {/* Connector 3 */}
        <div className="flex flex-col items-center py-0.5 text-outline">
          <div className="h-5 w-px bg-outline-variant" />
          <span className="material-symbols-outlined -mt-1.5 text-[16px]">arrow_downward</span>
        </div>

        {/* Node 4: Target Website / Egress */}
        <div className="w-[420px] max-w-full rounded-lg border border-outline-variant bg-surface-container-lowest p-3.5 shadow-xs">
          <div className="mb-1.5 flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <span className="material-symbols-outlined text-[16px] text-on-surface-variant">
                public
              </span>
              <span className="font-label-sm text-label-sm text-on-surface-variant">出口</span>
            </div>
            <button
              type="button"
              disabled={egressBusy}
              onClick={onCheckEgress}
              className="rounded border border-outline-variant bg-surface-container-low/60 px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-secondary disabled:opacity-45"
            >
              {egressBusy ? "探测中…" : "测出口 IP"}
            </button>
          </div>
          <div className="flex items-baseline justify-between gap-2">
            <div className="font-body-md text-body-md font-semibold text-on-surface">
              目标网站
            </div>
            <div className="font-mono-sm text-mono-sm text-on-surface-variant">
              {egressDisplay}
            </div>
          </div>
          <div className="mt-1 flex items-center justify-between gap-2 font-label-sm text-label-sm text-on-surface-variant/85">
            <span>已承接 {ruleCount} 条分流规则</span>
            {(egressResult?.error || egressResult?.fetch_error) && (
              <span className="truncate text-danger">
                {egressResult.error || egressResult.fetch_error}
              </span>
            )}
          </div>
        </div>
        </div>
      </div>

      {/* Bottom Safety Policy Card */}
      <div className="flex shrink-0 items-start gap-3 rounded-lg border border-outline-variant bg-surface-container-lowest p-3.5 shadow-xs">
        <span className="material-symbols-outlined mt-0.5 text-[20px] text-secondary">
          shield
        </span>
        <div className="flex-1 space-y-3">
          {/* Row 1: Fail-closed REJECT (LOCKED ON - never toggleable to DIRECT) */}
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="font-body-sm text-body-sm font-medium text-on-surface">
                落地节点不可用时：REJECT（不回退直连）
              </div>
              <div className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
                落地节点消失时链路返回 REJECT，避免真实 IP 泄露
              </div>
            </div>
            <div
              className="flex shrink-0 items-center gap-2"
              aria-label="安全锁死：不可关闭"
              title="安全策略已锁死为 REJECT，禁止回退 DIRECT"
            >
              <span className="inline-flex items-center gap-1 rounded-full border border-secondary/30 bg-secondary-container/25 px-2 py-0.5 font-label-sm text-label-sm text-secondary">
                <span className="material-symbols-outlined text-[12px]">lock</span>
                安全锁死
              </span>
              <span
                aria-hidden="true"
                className="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full bg-secondary opacity-90"
              >
                <span className="inline-block h-4 w-4 translate-x-4 transform rounded-full bg-surface-container-lowest shadow-xs" />
              </span>
            </div>
          </div>

          {/* Row 2: Anti-DNS leak toggle */}
          <div className="flex items-center justify-between gap-4 border-t border-outline-variant pt-2.5">
            <div>
              <div className="font-body-sm text-body-sm font-medium text-on-surface">
                防 DNS 泄露
              </div>
              <div className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
                域名解析强制走远端落地节点，禁止本地 DNS 泄露
              </div>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={dnsProtectionOn}
              aria-label="防 DNS 泄露"
              disabled={dnsBusy}
              onClick={() => onToggleDnsProtection(!dnsProtectionOn)}
              className={[
                "relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors disabled:opacity-50",
                dnsProtectionOn ? "bg-secondary" : "bg-outline-variant",
              ].join(" ")}
            >
              <span
                className={[
                  "inline-block h-4 w-4 transform rounded-full bg-surface-container-lowest shadow-xs transition-transform",
                  dnsProtectionOn ? "translate-x-4" : "translate-x-0.5",
                ].join(" ")}
              />
            </button>
          </div>
        </div>
      </div>
    </section>
  );
}
