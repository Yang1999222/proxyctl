import { type UIEvent, useEffect, useMemo, useRef, useState } from "react";
import type { NodeRow } from "../../api";
import { regionForNodeName } from "../../lib/region";
import { unlockSummaryChips } from "../../lib/unlockMeta";

const INITIAL_VISIBLE_COUNT = 60;

type IndexedNode = {
  row: NodeRow;
  regionKey: string;
  unlockChips: string[];
  searchText: string;
};

export type NodePickerMode = "entry-single" | "entry-group" | "landing";

export type NodeDelayEntry = {
  ok?: boolean;
  delay_ms?: number;
  error?: string;
};

type NodePickerModalProps = {
  open: boolean;
  mode: NodePickerMode | null;
  nodes: NodeRow[];
  delays: Record<string, NodeDelayEntry>;
  selectedNodeId?: string;
  selectedSourceId?: string;
  selectedStrategy?: "url-test" | "fallback";
  onSelectNode: (nodeId: string) => void;
  onSelectGroup: (sourceId: string, strategy: "url-test" | "fallback") => void;
  onClose: () => void;
};

export function NodePickerModal({
  open,
  mode,
  nodes,
  delays,
  selectedNodeId,
  selectedSourceId,
  selectedStrategy = "url-test",
  onSelectNode,
  onSelectGroup,
  onClose,
}: NodePickerModalProps) {
  const [query, setQuery] = useState("");
  const [regionFilter, setRegionFilter] = useState("ALL");
  const [strategy, setStrategy] = useState<"url-test" | "fallback">(selectedStrategy);
  const [visibleCount, setVisibleCount] = useState(INITIAL_VISIBLE_COUNT);
  const listRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setRegionFilter("ALL");
    setStrategy(selectedStrategy);
    setVisibleCount(INITIAL_VISIBLE_COUNT);
    if (listRef.current) {
      listRef.current.scrollTop = 0;
    }
  }, [open, mode, selectedStrategy]);

  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  const sources = useMemo(() => {
    const map = new Map<string, { id: string; name: string; count: number }>();
    for (const row of nodes) {
      const existing = map.get(row.source_id);
      if (existing) {
        existing.count += 1;
      } else {
        map.set(row.source_id, { id: row.source_id, name: row.source_name, count: 1 });
      }
    }
    return [...map.values()];
  }, [nodes]);

  const { indexedNodes, availableRegions } = useMemo(() => {
    const items: IndexedNode[] = new Array(nodes.length);
    const counts = new Map<string, number>();

    for (let i = 0; i < nodes.length; i += 1) {
      const row = nodes[i];
      const rg = regionForNodeName(row.node.name);
      counts.set(rg.key, (counts.get(rg.key) ?? 0) + 1);
      items[i] = {
        row,
        regionKey: rg.key,
        unlockChips: unlockSummaryChips(row.node.meta).slice(0, 3),
        searchText:
          `${row.node.name}\0${row.node.type}\0${row.source_name}\0${rg.key}\0${rg.label}`.toLowerCase(),
      };
    }

    return {
      indexedNodes: items,
      availableRegions: [...counts.entries()],
    };
  }, [nodes]);

  const filteredNodes = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (regionFilter === "ALL" && !q) {
      return indexedNodes;
    }
    return indexedNodes.filter((item) => {
      if (regionFilter !== "ALL" && item.regionKey !== regionFilter) return false;
      if (!q) return true;
      return item.searchText.includes(q);
    });
  }, [indexedNodes, query, regionFilter]);

  const visibleNodes = useMemo(
    () => filteredNodes.slice(0, visibleCount),
    [filteredNodes, visibleCount],
  );

  function handleQueryChange(next: string) {
    setQuery(next);
    setVisibleCount(INITIAL_VISIBLE_COUNT);
    if (listRef.current) {
      listRef.current.scrollTop = 0;
    }
  }

  function handleRegionSelect(next: string) {
    setRegionFilter(next);
    setVisibleCount(INITIAL_VISIBLE_COUNT);
    if (listRef.current) {
      listRef.current.scrollTop = 0;
    }
  }

  function handleListScroll(e: UIEvent<HTMLDivElement>) {
    const el = e.currentTarget;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 120) {
      setVisibleCount((prev) =>
        prev >= filteredNodes.length ? prev : Math.min(filteredNodes.length, prev + INITIAL_VISIBLE_COUNT),
      );
    }
  }

  if (!open || !mode) return null;

  const isGroup = mode === "entry-group";
  const title =
    mode === "landing"
      ? "选择落地节点（固定 IP）"
      : mode === "entry-group"
        ? "配置前置入口策略组"
        : "选择前置入口节点";

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="node-picker-title"
      onClick={onClose}
    >
      <div
        className="flex max-h-[82vh] w-full max-w-xl flex-col rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-3 flex items-center justify-between gap-3">
          <div>
            <h3 id="node-picker-title" className="font-title-lg text-title-lg text-on-surface">
              {title}
            </h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
              {isGroup
                ? "选择入口来源订阅与测速策略（url-test 自动优选 / fallback 顺序故障转移）"
                : "支持按名称、协议、来源或地区检索节点"}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭节点选择器"
            className="rounded-lg p-1 text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-on-surface"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>

        {isGroup ? (
          <div className="flex flex-col gap-4 overflow-y-auto">
            <div>
              <span className="mb-1.5 block font-label-md text-label-md text-on-surface-variant">
                调度策略
              </span>
              <div className="grid grid-cols-2 gap-2">
                {(
                  [
                    { id: "url-test", label: "url-test", desc: "每 300s 自动测速选最低延迟" },
                    { id: "fallback", label: "fallback", desc: "按列表顺序自动故障转移" },
                  ] as const
                ).map((item) => {
                  const active = strategy === item.id;
                  return (
                    <button
                      key={item.id}
                      type="button"
                      onClick={() => setStrategy(item.id)}
                      className={[
                        "rounded-lg border p-3 text-left transition-colors",
                        active
                          ? "border-secondary bg-secondary-container/25 text-on-surface"
                          : "border-outline-variant bg-surface-container-low/50 text-on-surface-variant hover:border-outline",
                      ].join(" ")}
                    >
                      <div className="font-mono-sm text-mono-sm font-medium text-on-surface">
                        {item.label}
                      </div>
                      <div className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
                        {item.desc}
                      </div>
                    </button>
                  );
                })}
              </div>
            </div>

            <div>
              <span className="mb-1.5 block font-label-md text-label-md text-on-surface-variant">
                选择订阅来源
              </span>
              {sources.length === 0 ? (
                <div className="rounded-lg border border-outline-variant bg-surface-container-low p-4 text-center font-body-sm text-body-sm text-on-surface-variant">
                  暂无可用订阅来源，请先前往「来源」页导入订阅。
                </div>
              ) : (
                <div className="space-y-2">
                  {sources.map((src) => {
                    const active = src.id === selectedSourceId;
                    return (
                      <button
                        key={src.id}
                        type="button"
                        onClick={() => {
                          onSelectGroup(src.id, strategy);
                          onClose();
                        }}
                        className={[
                          "flex w-full items-center justify-between rounded-lg border px-3.5 py-2.5 text-left transition-colors",
                          active
                            ? "border-secondary bg-secondary-container/25"
                            : "border-outline-variant bg-surface-container-lowest hover:bg-surface-container-low",
                        ].join(" ")}
                      >
                        <div className="min-w-0">
                          <div className="truncate font-body-md text-body-md font-medium text-on-surface">
                            {src.name}
                          </div>
                          <div className="font-mono-sm text-mono-sm text-on-surface-variant">
                            {src.id}
                          </div>
                        </div>
                        <span className="shrink-0 rounded-full bg-surface-container px-2 py-0.5 font-mono-sm text-mono-sm text-on-surface-variant">
                          {src.count} 节点
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        ) : (
          <>
            <div className="relative mb-3">
              <span className="material-symbols-outlined absolute left-2.5 top-1/2 -translate-y-1/2 text-[16px] text-on-surface-variant">
                search
              </span>
              <input
                type="text"
                autoFocus
                value={query}
                onChange={(e) => handleQueryChange(e.target.value)}
                placeholder="搜索节点名、协议、来源或地区..."
                className="w-full rounded-lg border border-outline-variant bg-surface py-1.5 pl-8 pr-3 font-body-sm text-body-sm text-on-surface placeholder:text-on-surface-variant/70 focus:border-secondary focus:outline-none"
              />
            </div>

            {availableRegions.length > 0 && (
              <div className="mb-3 flex flex-wrap gap-1.5">
                <button
                  type="button"
                  onClick={() => handleRegionSelect("ALL")}
                  className={[
                    "rounded px-2 py-0.5 font-mono-sm text-mono-sm border transition-colors",
                    regionFilter === "ALL"
                      ? "border-secondary bg-secondary-container/30 text-secondary font-medium"
                      : "border-outline-variant bg-surface-container-low text-on-surface-variant hover:border-outline",
                  ].join(" ")}
                >
                  全部 ({nodes.length})
                </button>
                {availableRegions.map(([key, count]) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => handleRegionSelect(key)}
                    className={[
                      "rounded px-2 py-0.5 font-mono-sm text-mono-sm border transition-colors",
                      regionFilter === key
                        ? "border-secondary bg-secondary-container/30 text-secondary font-medium"
                        : "border-outline-variant bg-surface-container-low text-on-surface-variant hover:border-outline",
                    ].join(" ")}
                  >
                    {key} ({count})
                  </button>
                ))}
              </div>
            )}

            <div
              ref={listRef}
              onScroll={handleListScroll}
              className="flex-1 space-y-1.5 overflow-y-auto pr-1"
            >
              {filteredNodes.length === 0 ? (
                <div className="rounded-lg border border-outline-variant bg-surface-container-low p-6 text-center font-body-sm text-body-sm text-on-surface-variant">
                  {nodes.length === 0 ? "暂无节点，请先在来源页导入订阅" : "没有匹配的节点"}
                </div>
              ) : (
                <>
                  {visibleNodes.map(({ row, regionKey, unlockChips }) => {
                    const selected = row.node.id === selectedNodeId;
                    const delay = delays[row.node.id];
                    return (
                      <button
                        key={row.node.id}
                        type="button"
                        onClick={() => {
                          onSelectNode(row.node.id);
                          onClose();
                        }}
                        className={[
                          "flex w-full items-center justify-between gap-3 rounded-lg border px-3 py-2 text-left transition-colors",
                          selected
                            ? "border-secondary bg-secondary-container/25"
                            : "border-outline-variant bg-surface-container-lowest hover:bg-surface-container-low",
                        ].join(" ")}
                      >
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2">
                            <span className="truncate font-body-md text-body-md font-medium text-on-surface">
                              {row.node.name}
                            </span>
                            {selected && (
                              <span className="shrink-0 rounded bg-secondary-container/40 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
                                当前
                              </span>
                            )}
                          </div>
                          <div className="mt-1 flex flex-wrap items-center gap-1.5 font-mono-sm text-mono-sm text-on-surface-variant">
                            <span className="rounded border border-outline-variant bg-surface-container-low px-1.5 py-0.5 text-[11px]">
                              {regionKey}
                            </span>
                            <span className="rounded border border-outline-variant bg-surface-container-low px-1.5 py-0.5 text-[11px]">
                              {row.node.type}
                            </span>
                            <span className="truncate text-[11px]">{row.source_name}</span>
                            {unlockChips.map((chip) => (
                              <span
                                key={chip}
                                className="rounded border border-outline-variant bg-surface-container-low px-1.5 py-0.5 text-[11px] text-secondary"
                              >
                                {chip}
                              </span>
                            ))}
                          </div>
                        </div>
                        <div className="shrink-0 text-right font-mono-sm text-mono-sm">
                          {delay?.ok && typeof delay.delay_ms === "number" ? (
                            <span className="rounded bg-secondary-container/40 px-2 py-0.5 text-secondary">
                              {delay.delay_ms} ms
                            </span>
                          ) : delay?.ok === false ? (
                            <span className="text-danger">超时</span>
                          ) : (
                            <span className="text-on-surface-variant/60">—</span>
                          )}
                        </div>
                      </button>
                    );
                  })}
                  {visibleCount < filteredNodes.length && (
                    <button
                      type="button"
                      onClick={() =>
                        setVisibleCount((prev) =>
                          Math.min(filteredNodes.length, prev + INITIAL_VISIBLE_COUNT),
                        )
                      }
                      className="w-full rounded-lg border border-outline-variant bg-surface-container-low py-2 text-center font-label-sm text-label-sm text-on-surface-variant transition-colors hover:border-secondary hover:text-secondary"
                    >
                      显示更多（已显示 {visibleNodes.length} / {filteredNodes.length}）
                    </button>
                  )}
                </>
              )}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
