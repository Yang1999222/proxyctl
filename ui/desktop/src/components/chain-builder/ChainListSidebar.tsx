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
          health.miniPath.toLowerCase().includes(q) ||
          health.landingHost.toLowerCase().includes(q)
        );
      });
  }, [chains, nodes, resolvedNodeIndex, activeChainId, coreAlive, chainDelays, query]);

  return (
    <section className="flex min-h-0 w-[248px] shrink-0 flex-col gap-3.5 border-r border-outline-variant bg-surface p-5">
      <div className="flex shrink-0 items-center justify-between px-0.5">
        <h2 className="font-body-md text-body-md font-semibold text-on-surface">链路列表</h2>
        <span className="font-mono-sm text-mono-sm text-on-surface-variant">
          {chains.length} 条
        </span>
      </div>

      <div className="relative shrink-0">
        <span className="material-symbols-outlined absolute left-2.5 top-1/2 -translate-y-1/2 text-[16px] text-on-surface-variant">
          search
        </span>
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="搜索链路"
          aria-label="搜索链路"
          className="w-full rounded-lg border border-outline-variant bg-surface-container-lowest py-1.5 pl-8 pr-3 font-body-sm text-body-sm text-on-surface shadow-xs placeholder:text-on-surface-variant/70 focus:border-secondary focus:outline-none"
        />
      </div>

      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto pr-0.5">
        {selectedIsNew ? (
          <div className="rounded-lg border border-amber-300/60 bg-amber-500/10 p-3 shadow-xs">
            <div className="mb-1 flex items-center justify-between gap-1.5">
              <span className="font-body-md text-body-md font-semibold text-on-surface">未保存链路</span>
              <span className="inline-flex items-center gap-1 rounded border border-amber-300/60 bg-amber-500/10 px-1.5 py-0.5 font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
                <span className="h-1.5 w-1.5 rounded-full bg-amber-500" />
                {applying ? "应用中" : "草稿"}
              </span>
            </div>
            <div className="font-body-sm text-body-sm text-on-surface-variant">
              尚未写入已保存列表，应用配置后才会生效
            </div>
          </div>
        ) : null}

        {items.length === 0 ? (
          <div className="rounded-lg border border-outline-variant bg-surface-container-lowest p-3 text-center font-body-sm text-body-sm text-on-surface-variant">
            {chains.length === 0 ? "暂无已保存链路" : "未找到匹配链路"}
          </div>
        ) : (
          items.map(({ chain, health }) => {
            const isSelected = chain.id === selectedChainId;
            const delayInfo = chainDelays[chain.id];
            const latencyText =
              delayInfo?.ok && typeof delayInfo.delay_ms === "number"
                ? `${delayInfo.delay_ms} ms`
                : null;

            const failed = isFailedChainHealth(health.status);
            const isApplying = applying && isSelected;
            const isDraft = !isApplying && isSelected && (selectedDirty || selectedIsNew);
            const barColor = isApplying
              ? "bg-outline"
              : isDraft
                ? "bg-amber-400"
                : health.status === "running"
                  ? "bg-secondary"
                  : failed
                    ? "bg-danger"
                    : "bg-outline-variant";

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
                  "group relative cursor-pointer overflow-hidden rounded-lg border p-3 pl-3.5 shadow-xs transition-all duration-150",
                  isSelected
                    ? "border-secondary/50 bg-secondary-container/20"
                    : "border-outline-variant bg-surface-container-lowest hover:border-outline",
                ].join(" ")}
              >
                <div className={`absolute bottom-0 left-0 top-0 w-[3px] ${barColor}`} />

                <div className="mb-1 flex items-center justify-between gap-1.5">
                  <span className="min-w-0 truncate font-body-md text-body-md font-semibold text-on-surface">
                    {chain.name}
                  </span>
                  <div className="flex shrink-0 items-center gap-1">
                    {isApplying ? (
                      <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-on-surface-variant">
                        <span className="h-1.5 w-1.5 rounded-full bg-outline" />
                        应用中
                      </span>
                    ) : isDraft ? (
                      <span className="inline-flex items-center gap-1 rounded border border-amber-300/60 bg-amber-500/10 px-1.5 py-0.5 font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
                        <span className="h-1.5 w-1.5 rounded-full bg-amber-500" />
                        草稿
                      </span>
                    ) : health.status === "running" ? (
                      <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-secondary">
                        <span className="h-1.5 w-1.5 rounded-full bg-secondary" />
                        已应用
                      </span>
                    ) : failed ? (
                      <span
                        className="inline-flex items-center gap-1 rounded border border-danger/40 bg-danger/10 px-1.5 py-0.5 font-label-sm text-label-sm text-danger"
                        title={health.missingReason}
                      >
                        <span className="h-1.5 w-1.5 rounded-full bg-danger" />
                        失败
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 font-label-sm text-label-sm text-on-surface-variant">
                        <span className="h-1.5 w-1.5 rounded-full bg-outline-variant" />
                        未启用
                      </span>
                    )}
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
                </div>

                <div
                  className="mb-1.5 truncate font-mono-sm text-mono-sm text-on-surface-variant/85"
                  title={health.miniPath}
                >
                  {health.miniPath}
                </div>

                <div className="flex items-center justify-between font-mono-sm text-mono-sm text-on-surface-variant">
                  <span className="truncate">{health.landingHost}</span>
                  {failed ? (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onRepairChain(chain);
                      }}
                      className="shrink-0 font-label-sm text-label-sm text-danger hover:underline"
                    >
                      去修复 →
                    </button>
                  ) : latencyText ? (
                    <span
                      className={
                        health.status === "running"
                          ? "shrink-0 text-secondary"
                          : "shrink-0 text-on-surface-variant"
                      }
                    >
                      {latencyText}
                    </span>
                  ) : (
                    <span className="shrink-0 text-on-surface-variant/60">—</span>
                  )}
                </div>
              </div>
            );
          })
        )}

        <button
          type="button"
          onClick={onNewChain}
          className="flex w-full items-center justify-center gap-1.5 rounded-lg border border-dashed border-outline-variant p-3 font-label-md text-label-md text-on-surface-variant transition-colors duration-150 hover:border-secondary hover:bg-surface-container-low/50 hover:text-secondary"
        >
          <span>+ 新建链路</span>
        </button>
      </div>
    </section>
  );
}
