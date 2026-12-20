import { useMemo, useState } from "react";
import type { ChainView, NodeRow } from "../../api";
import {
  buildNodeIndex,
  classifyChainHealth,
  isFailedChainHealth,
  type NodeDelayMap,
  type NodeIndex,
} from "../../lib/chainBuilder";

type ChainListSidebarProps = {
  chains: ChainView[];
  nodes: NodeRow[];
  nodeIndex?: NodeIndex;
  activeChainId: string;
  selectedChainId: string;
  coreAlive: boolean;
  chainDelays: NodeDelayMap;
  selectedDirty?: boolean;
  selectedIsNew?: boolean;
  applying?: boolean;
  onSelectChain: (chain: ChainView) => void;
  onNewChain: () => void;
  onRepairChain: (chain: ChainView) => void;
  onDeleteChain: (chain: ChainView) => void;
};

function chipClass(kind: "applied" | "pending" | "draft" | "busy" | "fail" | "idle") {
  switch (kind) {
    case "applied":
      return "bg-secondary-container/50 text-secondary";
    case "pending":
      return "bg-amber-500/10 text-amber-800 dark:text-amber-300";
    case "draft":
      return "bg-surface-container text-on-surface-variant";
    case "busy":
      return "bg-surface-container text-on-surface";
    case "fail":
      return "bg-danger/15 text-danger";
    default:
      return "bg-surface-container text-on-surface-variant";
  }
}

export function ChainListSidebar({
  chains,
  nodes,
  nodeIndex,
  activeChainId,
  selectedChainId,
  coreAlive,
  chainDelays,
  selectedDirty = false,
  selectedIsNew = false,
  applying = false,
  onSelectChain,
  onNewChain,
  onRepairChain,
  onDeleteChain,
}: ChainListSidebarProps) {
  const [query, setQuery] = useState("");

  const resolvedNodeIndex = useMemo(
    () => nodeIndex ?? buildNodeIndex(nodes),
    [nodeIndex, nodes],
  );

  const items = useMemo(() => {
    const q = query.trim().toLowerCase();
    return chains
      .map((chain) => ({
        chain,
        health: classifyChainHealth(
          chain,
          nodes,
          activeChainId,
          coreAlive,
          resolvedNodeIndex,
          chainDelays[chain.id]?.ok === false,
        ),
      }))
      .filter(({ chain, health }) => {
        if (!q) return true;
        return (
          chain.name.toLowerCase().includes(q) ||
          health.miniPath.toLowerCase().includes(q)
        );
      });
  }, [chains, nodes, resolvedNodeIndex, activeChainId, coreAlive, chainDelays, query]);

  return (
    <section className="flex min-h-0 w-60 shrink-0 flex-col border-r border-outline-variant bg-surface-container-low/50">
      <div className="space-y-2.5 border-b border-outline-variant p-3">
        <div className="flex items-center justify-between gap-2">
          <h2 className="font-body-md text-body-md font-semibold text-on-surface">链路列表</h2>
          <button
            type="button"
            onClick={onNewChain}
            className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-sm text-label-sm text-on-surface transition-colors duration-150 hover:bg-surface-container"
          >
            <span className="material-symbols-outlined text-[14px]">add</span>
            <span>新建链路</span>
          </button>
        </div>
        <div className="relative">
          <span className="material-symbols-outlined pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[16px] text-on-surface-variant">
            search
          </span>
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索链路名称..."
            aria-label="搜索链路名称"
            className="box-border w-full min-w-0 rounded-lg border border-outline-variant bg-surface-container-lowest py-1.5 pl-8 pr-2.5 font-body-sm text-body-sm text-on-surface placeholder:text-on-surface-variant/70 focus:border-primary focus:outline-none"
          />
        </div>
      </div>

      <div className="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
        {selectedIsNew ? (
          <div className="rounded-xl border border-primary/40 bg-surface-container-lowest p-2.5">
            <div className="font-body-md text-body-md font-semibold text-on-surface">未保存链路</div>
            <div className="mt-2 flex items-center justify-between gap-1.5">
              <span className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-label-sm text-label-sm ${chipClass(applying ? "busy" : "draft")}`}>
                {applying ? "应用中" : "草稿"}
              </span>
              <span className="font-mono-sm text-mono-sm text-on-surface-variant">--</span>
            </div>
          </div>
        ) : null}

        {items.length === 0 ? (
          <div className="rounded-xl border border-outline-variant bg-surface-container-lowest p-3 text-center font-body-sm text-body-sm text-on-surface-variant">
            {chains.length === 0 ? "暂无已保存链路" : "未找到匹配链路"}
          </div>
        ) : (
          items.map(({ chain, health }) => {
            const isSelected = chain.id === selectedChainId;
            const delayInfo = chainDelays[chain.id];
            const latencyText =
              delayInfo?.ok && typeof delayInfo.delay_ms === "number"
                ? `${delayInfo.delay_ms}ms`
                : "--";
            const failed = isFailedChainHealth(health.status);
            const isApplying = applying && isSelected;
            const isDraft = !isApplying && isSelected && selectedDirty && !chain.id;
            const isPending = !isApplying && isSelected && selectedDirty && !!chain.id;
            const failLabel =
              health.missingReason === "落地节点缺失" || health.missingReason === "落地节点地址缺失"
                ? "失败：固定落地缺失"
                : failed
                  ? `失败：${health.missingReason || "链路不可用"}`
                  : "";

            let chip: { kind: "applied" | "pending" | "draft" | "busy" | "fail" | "idle"; label: string } = {
              kind: "idle",
              label: "未启用",
            };
            if (isApplying) chip = { kind: "busy", label: "应用中" };
            else if (isDraft) chip = { kind: "draft", label: "草稿" };
            else if (isPending) chip = { kind: "pending", label: "待应用" };
            else if (health.status === "running") chip = { kind: "applied", label: "已应用" };
            else if (failed) chip = { kind: "fail", label: failLabel || "失败" };

            return (
              <div
                key={chain.id}
                role="button"
                tabIndex={0}
                onClick={() => onSelectChain(chain)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    onSelectChain(chain);
                  }
                }}
                className={[
                  "group relative w-full cursor-pointer rounded-xl border p-2.5 text-left transition-colors duration-150",
                  isSelected
                    ? "border-primary/40 bg-surface-container-lowest"
                    : "border-transparent hover:border-outline-variant hover:bg-surface-container-lowest",
                ].join(" ")}
              >
                <div className="flex items-start justify-between gap-2">
                  <span
                    className={[
                      "min-w-0 leading-snug text-on-surface",
                      isSelected
                        ? "font-body-md text-body-md font-semibold"
                        : "font-body-md text-body-md font-medium",
                    ].join(" ")}
                  >
                    {chain.name}
                  </span>
                  <button
                    type="button"
                    title="删除链路"
                    aria-label={`删除链路 ${chain.name}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      onDeleteChain(chain);
                    }}
                    className="rounded p-0.5 text-on-surface-variant/60 opacity-0 transition-opacity hover:bg-surface-container hover:text-danger group-hover:opacity-100 focus:opacity-100"
                  >
                    <span className="material-symbols-outlined text-[14px]">close</span>
                  </button>
                </div>
                <div className="mt-2 flex items-center justify-between gap-1.5">
                  <span
                    className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-label-sm text-label-sm ${chipClass(chip.kind)}`}
                    title={health.missingReason}
                  >
                    {chip.label}
                  </span>
                  {failed ? null : (
                    <span className="font-mono-sm text-mono-sm text-on-surface-variant">{latencyText}</span>
                  )}
                </div>
                {failed ? (
                  <button
                    type="button"
                    onClick={(e) => {
                      e.stopPropagation();
                      onRepairChain(chain);
                    }}
                    className="mt-1.5 inline-flex items-center gap-1 font-label-sm text-label-sm text-danger underline underline-offset-2"
                  >
                    <span className="material-symbols-outlined text-[13px]">build</span>
                    去修复
                  </button>
                ) : null}
              </div>
            );
          })
        )}
      </div>
    </section>
  );
}
