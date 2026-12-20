import { useEffect, useMemo, useState } from "react";
import type { NodeRow, ResidentialSlotsResponse, Status } from "../../api";
import {
  DEFAULT_MIXED_PORT,
  type ChainDraft,
  type EntryMode,
  type NodeDelayMap,
} from "../../lib/chainBuilder";

type StrategyMode = "single" | "url-test" | "fallback";

type FlowchartCanvasProps = {
  draft: ChainDraft;
  nodes: NodeRow[];
  filteredEntryCandidates: NodeRow[];
  delays: NodeDelayMap;
  status: Status | null;
  residential: ResidentialSlotsResponse | null;
  dnsProtectionOn: boolean;
  dnsBusy: boolean;
  entryProbeBusy: boolean;
  statusLabel: string;
  chainIdLabel: string;
  onRenameDraft: (name: string) => void;
  onChangeEntryMode: (mode: EntryMode) => void;
  onChangeStrategy: (strategy: "url-test" | "fallback") => void;
  onRemoveEntryHop: () => void;
  onAddEntryHop: () => void;
  onOpenPicker: (mode: "entry-single" | "entry-group" | "landing") => void;
  onTestEntryBatch: () => void;
  onToggleDnsProtection: (next: boolean) => void;
};

function delayLabel(delays: NodeDelayMap, nodeId: string): string {
  const d = delays[nodeId];
  if (d?.ok && typeof d.delay_ms === "number") return `${d.delay_ms}ms`;
  if (d?.ok === false) return "超时";
  return "--";
}

export function FlowchartCanvas({
  draft,
  nodes,
  filteredEntryCandidates,
  delays,
  status,
  residential,
  dnsProtectionOn,
  dnsBusy,
  entryProbeBusy,
  statusLabel,
  chainIdLabel,
  onRenameDraft,
  onChangeEntryMode,
  onChangeStrategy,
  onRemoveEntryHop,
  onAddEntryHop,
  onOpenPicker,
  onTestEntryBatch,
  onToggleDnsProtection,
}: FlowchartCanvasProps) {
  const [editingName, setEditingName] = useState(false);
  const [nameInput, setNameInput] = useState(draft.name);

  useEffect(() => {
    setNameInput(draft.name);
    setEditingName(false);
  }, [draft.id, draft.name]);

  const coreAlive = !!status?.core.controller_alive;
  const port = status?.port && status.port > 0 ? status.port : DEFAULT_MIXED_PORT;
  const listenAddr = `127.0.0.1:${port}`;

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

  const landingMissing = !!draft.landingNodeId.trim() && !landingNode;
  const landingReady = !!landingNode;

  const strategyMode: StrategyMode =
    draft.entryMode === "single"
      ? "single"
      : draft.entryStrategy === "fallback"
        ? "fallback"
        : "url-test";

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

  const activeResidentialSlot = useMemo(() => {
    if (!residential) return null;
    const active = residential.slots.find((s) => s.index === residential.active_slot);
    if (active?.uri_configured) return active;
    return residential.slots.find((s) => s.uri_configured) ?? null;
  }, [residential]);

  function commitName() {
    const trimmed = nameInput.trim();
    if (trimmed && trimmed !== draft.name) {
      onRenameDraft(trimmed);
    } else {
      setNameInput(draft.name);
    }
    setEditingName(false);
  }

  function handleStrategy(mode: StrategyMode) {
    if (mode === "single") {
      onChangeEntryMode("single");
      return;
    }
    onChangeEntryMode("group");
    onChangeStrategy(mode);
  }

  return (
    <section className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background">
      <div className="flex shrink-0 items-center justify-between gap-4 border-b border-outline-variant bg-surface px-8 py-4">
        <div className="flex min-w-0 flex-wrap items-center gap-3">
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
              className="w-64 max-w-full rounded border border-secondary bg-surface-container-lowest px-2 py-0.5 font-headline-sm text-headline-sm text-on-surface focus:outline-none"
            />
          ) : (
            <button
              type="button"
              onClick={() => setEditingName(true)}
              title="点击编辑链路名称"
              className="min-w-0 truncate font-headline-sm text-headline-sm text-on-surface"
            >
              {draft.name || "未命名链路"}
            </button>
          )}
          <span className="text-outline-variant">|</span>
          <span
            className={[
              "inline-flex items-center gap-1.5 font-body-sm text-body-sm",
              landingReady && statusLabel.includes("已应用")
                ? "text-secondary"
                : landingReady
                  ? "text-on-surface-variant"
                  : "text-danger",
            ].join(" ")}
          >
            <span className="material-symbols-outlined text-[16px]">
              {landingReady && statusLabel.includes("已应用") ? "check_circle" : "info"}
            </span>
            <span>{statusLabel}</span>
          </span>
        </div>
        <span className="shrink-0 rounded bg-surface-container px-2 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
          {chainIdLabel}
        </span>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto flex w-full max-w-2xl flex-col items-stretch p-8">
          <div className="rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-surface-container text-on-surface">
                  <span className="material-symbols-outlined text-[20px]">laptop_mac</span>
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-body-md text-body-md font-semibold text-on-surface">本机入口</span>
                    <span className="rounded bg-surface-container px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                      INBOUND
                    </span>
                  </div>
                  <div className="mt-0.5 font-mono-md text-mono-md text-on-surface-variant">
                    {listenAddr} · SOCKS5 / HTTP
                  </div>
                </div>
              </div>
              {coreAlive ? (
                <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-secondary">
                  <span className="h-1.5 w-1.5 rounded-full bg-secondary" />
                  监听中
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-on-surface-variant">
                  <span className="h-1.5 w-1.5 rounded-full bg-outline" />
                  已停止
                </span>
              )}
            </div>
          </div>

          <div className="flex justify-center py-2">
            <div className="flex flex-col items-center">
              <div className="h-4 w-px bg-outline-variant" />
              <span className="material-symbols-outlined text-[16px] text-on-surface-variant">
                arrow_downward
              </span>
            </div>
          </div>

          {hasEntryHop ? (
            <div className="rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-center gap-3">
                  <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-surface-container text-on-surface">
                    <span className="material-symbols-outlined text-[20px]">hub</span>
                  </div>
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-body-md text-body-md font-semibold text-on-surface">
                        可选前置入口
                      </span>
                      <span className="rounded bg-surface-container px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                        01 入口跳
                      </span>
                    </div>
                    <div className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">
                      用于中转至固定落地节点，支持多节点自动测速选优
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() =>
                      onOpenPicker(draft.entryMode === "group" ? "entry-group" : "entry-single")
                    }
                    className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-sm text-label-sm text-on-surface hover:bg-surface-container-low"
                  >
                    <span className="material-symbols-outlined text-[14px]">swap_horiz</span>
                    更换
                  </button>
                  <button
                    type="button"
                    disabled={entryProbeBusy}
                    onClick={onTestEntryBatch}
                    className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-sm text-label-sm text-on-surface hover:bg-surface-container-low disabled:opacity-45"
                  >
                    <span className="material-symbols-outlined text-[14px]">speed</span>
                    {entryProbeBusy ? "检测中…" : "延迟检测"}
                  </button>
                  <button
                    type="button"
                    onClick={onRemoveEntryHop}
                    title="移除入口跳，改为单跳固定落地"
                    aria-label="移除入口跳"
                    className="rounded p-0.5 text-on-surface-variant/70 hover:bg-surface-container-low hover:text-danger"
                  >
                    <span className="material-symbols-outlined text-[14px]">close</span>
                  </button>
                </div>
              </div>

              <div className="mt-3.5 space-y-2.5 border-t border-outline-variant/70 pt-3.5">
                <div className="flex items-center justify-between gap-3">
                  <span className="font-label-md text-label-md text-on-surface-variant">入口策略切换：</span>
                  <div
                    className="inline-flex rounded-lg border border-outline-variant/60 bg-surface-container p-0.5"
                    role="group"
                    aria-label="入口策略"
                  >
                    {(
                      [
                        ["single", "固定节点"],
                        ["url-test", "url-test"],
                        ["fallback", "fallback"],
                      ] as const
                    ).map(([mode, label]) => (
                      <button
                        key={mode}
                        type="button"
                        onClick={() => handleStrategy(mode)}
                        className={[
                          "rounded px-2.5 py-1 font-label-sm text-label-sm",
                          strategyMode === mode
                            ? "border border-outline-variant/60 bg-surface-container-lowest font-semibold text-on-surface"
                            : "text-on-surface-variant hover:text-on-surface",
                        ].join(" ")}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-outline-variant/60 bg-surface-container-low p-2.5">
                  <div className="flex items-center gap-1.5 font-body-sm text-body-sm text-on-surface">
                    <span className="material-symbols-outlined text-[16px] text-secondary">auto_awesome</span>
                    <span>
                      当前策略：
                      <span className="font-mono-sm text-mono-sm font-medium">
                        {strategyMode === "single" ? "固定节点" : strategyMode}
                      </span>
                    </span>
                  </div>
                  <div className="flex flex-wrap items-center gap-2 font-mono-sm text-mono-sm">
                    {draft.entryMode === "single" ? (
                      <span className="rounded border border-outline-variant bg-surface-container-lowest px-2 py-0.5 text-on-surface">
                        {entryNode?.node.name ?? "未选择入口节点"}{" "}
                        {entryNode ? (
                          <span className="text-secondary">{delayLabel(delays, entryNode.node.id)}</span>
                        ) : null}
                      </span>
                    ) : topGroupCandidates.length > 0 ? (
                      topGroupCandidates.slice(0, 2).map((row) => {
                        const isBest = row.node.id === fastestCandidateId;
                        return (
                          <span
                            key={row.node.id}
                            className={[
                              "rounded border px-2 py-0.5",
                              isBest
                                ? "border-outline-variant bg-surface-container-lowest text-on-surface"
                                : "border-outline-variant bg-surface-container-lowest text-on-surface-variant",
                            ].join(" ")}
                          >
                            {row.node.name}{" "}
                            <span className={isBest ? "text-secondary" : ""}>
                              {delayLabel(delays, row.node.id)}
                            </span>
                          </span>
                        );
                      })
                    ) : (
                      <span className="text-on-surface-variant">当前筛选下暂无候选节点</span>
                    )}
                  </div>
                </div>
              </div>
            </div>
          ) : (
            <div className="flex items-center justify-between gap-3 rounded-xl border border-dashed border-outline-variant bg-surface-container-lowest px-4 py-3">
              <span className="font-body-sm text-body-sm text-on-surface-variant">
                未添加前置入口，流量将直接进入固定落地；落地缺失时 REJECT
              </span>
              <button
                type="button"
                onClick={onAddEntryHop}
                className="shrink-0 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-sm text-label-sm text-on-surface hover:border-secondary hover:text-secondary"
              >
                + 添加前置入口
              </button>
            </div>
          )}

          <div className="flex justify-center py-2">
            <div className="flex flex-col items-center">
              <div className="h-3 w-px bg-outline-variant" />
              <span className="my-0.5 rounded-full border border-outline-variant bg-surface-container px-2.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                dialer-proxy 级联连线
              </span>
              <div className="h-3 w-px bg-outline-variant" />
              <span className="material-symbols-outlined text-[16px] text-on-surface-variant">
                arrow_downward
              </span>
            </div>
          </div>

          <div
            className={[
              "rounded-xl border bg-surface-container-lowest p-4",
              landingReady ? "border-outline-variant" : "border-danger/40",
            ].join(" ")}
          >
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-secondary-container/40 text-secondary">
                  <span className="material-symbols-outlined text-[20px]">home_work</span>
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <span className="font-body-md text-body-md font-semibold text-on-surface">固定落地</span>
                    <span className="rounded bg-surface-container px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                      02 落地跳
                    </span>
                  </div>
                  <div className="mt-1 flex items-center gap-2">
                    <span className="font-body-md text-body-md font-medium text-on-surface">
                      {landingNode?.node.name ??
                        (landingMissing ? "固定落地缺失" : "未选择落地节点")}
                    </span>
                    {landingNode ? (
                      <span className="rounded bg-surface-container px-1.5 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                        {landingNode.node.type}
                      </span>
                    ) : (
                      <span className="rounded bg-danger/15 px-1.5 py-0.5 font-mono-sm text-mono-sm text-danger">
                        REJECT
                      </span>
                    )}
                    {activeResidentialSlot ? (
                      <span className="rounded bg-secondary-container/60 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
                        {activeResidentialSlot.label || `住宅槽 ${activeResidentialSlot.index}`}
                      </span>
                    ) : null}
                  </div>
                </div>
              </div>
              <button
                type="button"
                onClick={() => onOpenPicker("landing")}
                className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-sm text-label-sm text-on-surface hover:bg-surface-container-low"
              >
                <span className="material-symbols-outlined text-[14px]">swap_horiz</span>
                更换
              </button>
            </div>
          </div>

          <div className="mt-6 flex items-start gap-3 rounded-xl border border-amber-200/80 bg-amber-50 px-4 py-3">
            <span className="material-symbols-outlined mt-0.5 shrink-0 text-[20px] text-amber-800">
              warning
            </span>
            <div className="min-w-0 flex-1 space-y-2">
              <div className="font-body-md text-body-md font-semibold text-amber-950">
                Fail-Closed 故障保护策略
              </div>
              <p className="font-body-sm text-body-sm leading-relaxed text-amber-900">
                固定落地节点不可用时，出口将明确返回{" "}
                <span className="font-mono-sm text-mono-sm font-semibold">REJECT</span>
                （拒绝连接），绝不会回退直连；请前往「节点」恢复可用落地。无链路时保持 MATCH,REJECT。
              </p>
              <div className="flex items-center justify-between gap-4 border-t border-amber-200/80 pt-2">
                <div>
                  <div className="font-body-sm text-body-sm font-medium text-on-surface">防 DNS 泄露</div>
                  <div className="font-label-sm text-label-sm text-on-surface-variant">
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
        </div>
      </div>
    </section>
  );
}
