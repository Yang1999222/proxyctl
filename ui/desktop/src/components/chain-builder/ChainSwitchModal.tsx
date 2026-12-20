import { useEffect, useMemo, useState } from "react";
import type { ChainView, NodeRow } from "../../api";
import {
  buildNodeIndex,
  classifyChainHealth,
  isFailedChainHealth,
  type NodeDelayMap,
  type NodeIndex,
} from "../../lib/chainBuilder";

type ChainSwitchModalProps = {
  open: boolean;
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
  onRepairChain: (chain: ChainView) => void;
  onDeleteChain: (chain: ChainView) => void;
  onClose: () => void;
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

export function ChainSwitchModal({
  open,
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
  onRepairChain,
  onDeleteChain,
  onClose,
}: ChainSwitchModalProps) {
  const [query, setQuery] = useState("");
  const resolvedNodeIndex = useMemo(
    () => nodeIndex ?? buildNodeIndex(nodes),
    [nodeIndex, nodes],
  );

  useEffect(() => {
    if (!open) return;
    setQuery("");
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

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

  if (!open) return null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="chain-switch-title"
      onClick={onClose}
    >
      <div
        className="flex max-h-[82vh] w-full max-w-lg flex-col rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-3 flex items-center justify-between gap-3">
          <h3 id="chain-switch-title" className="font-title-lg text-title-lg text-on-surface">
            切换链路
          </h3>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭切换链路"
            className="rounded-lg p-1 text-on-surface-variant hover:bg-surface-container-low hover:text-on-surface"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="搜索链路名称..."
          aria-label="搜索链路名称"
          className="mb-3 w-full rounded-lg border border-outline-variant bg-surface py-1.5 px-3 font-body-sm text-body-sm text-on-surface placeholder:text-on-surface-variant/70 focus:border-secondary focus:outline-none"
        />
        <div className="min-h-0 flex-1 space-y-1.5 overflow-y-auto">
          {selectedIsNew ? (
            <div className="rounded-xl border border-primary/40 bg-surface-container-lowest p-3">
              <div className="font-body-md text-body-md font-semibold text-on-surface">未保存链路</div>
              <span className={`mt-2 inline-flex rounded px-1.5 py-0.5 font-label-sm text-label-sm ${chipClass(applying ? "busy" : "draft")}`}>
                {applying ? "应用中" : "草稿"}
              </span>
            </div>
          ) : null}
          {items.length === 0 ? (
            <div className="rounded-xl border border-outline-variant bg-surface-container-low p-4 text-center font-body-sm text-body-sm text-on-surface-variant">
              {chains.length === 0 ? "暂无已保存链路" : "未找到匹配链路"}
            </div>
          ) : (
            items.map(({ chain, health }) => {
              const isSelected = chain.id === selectedChainId;
              const failed = isFailedChainHealth(health.status);
              const isApplying = applying && isSelected;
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
              else if (isPending) chip = { kind: "pending", label: "待应用" };
              else if (health.status === "running") chip = { kind: "applied", label: "已应用" };
              else if (failed) chip = { kind: "fail", label: failLabel || "失败" };

              return (
                <div
                  key={chain.id}
                  role="button"
                  tabIndex={0}
                  onClick={() => {
                    onSelectChain(chain);
                    onClose();
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      onSelectChain(chain);
                      onClose();
                    }
                  }}
                  className={[
                    "w-full cursor-pointer rounded-xl border p-3 text-left",
                    isSelected
                      ? "border-primary/40 bg-surface-container-lowest"
                      : "border-outline-variant hover:bg-surface-container-low",
                  ].join(" ")}
                >
                  <div className="flex items-start justify-between gap-2">
                    <span className="min-w-0 font-body-md text-body-md font-medium text-on-surface">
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
                      className="rounded p-0.5 text-on-surface-variant/70 hover:text-danger"
                    >
                      <span className="material-symbols-outlined text-[14px]">close</span>
                    </button>
                  </div>
                  <div className="mt-2 flex items-center justify-between gap-2">
                    <span className={`inline-flex rounded px-1.5 py-0.5 font-label-sm text-label-sm ${chipClass(chip.kind)}`}>
                      {chip.label}
                    </span>
                    {failed ? (
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          onRepairChain(chain);
                          onClose();
                        }}
                        className="inline-flex items-center gap-1 font-label-sm text-label-sm text-danger underline underline-offset-2"
                      >
                        去修复
                      </button>
                    ) : (
                      <span className="truncate font-mono-sm text-mono-sm text-on-surface-variant">
                        {health.miniPath || "—"}
                      </span>
                    )}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}
