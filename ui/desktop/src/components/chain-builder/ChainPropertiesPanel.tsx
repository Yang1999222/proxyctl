import { FormEvent, useState } from "react";
import { Link } from "react-router-dom";
import type { NodeRow } from "../../api";
import {
  RELAY_INTERVAL_SEC,
  type ChainDraft,
  type EntryFilterState,
  type NodeDelayMap,
  type RuleRowView,
  type YamlSnippetLine,
} from "../../lib/chainBuilder";

const REGION_CHIPS = ["HK", "JP", "SG", "US", "TW"] as const;

type StrategyMode = "single" | "url-test" | "fallback";

type ChainPropertiesPanelProps = {
  filter: EntryFilterState;
  draft: ChainDraft;
  ruleRows: RuleRowView[];
  snippet: { lines: YamlSnippetLine[]; raw: string };
  probeBusy: boolean;
  rulesBusy: boolean;
  selectedName: string;
  runningName: string;
  lastAppliedLabel: string;
  candidates: NodeRow[];
  delays: NodeDelayMap;
  onChangeFilter: (updater: (prev: EntryFilterState) => EntryFilterState) => void;
  onProbeEntry: () => void;
  onChangeStrategyMode: (mode: StrategyMode) => void;
  onAddRule: (domain: string, target: "fixed" | "direct") => Promise<void>;
  onDeleteRule: (row: RuleRowView) => Promise<void>;
  /** 直连白名单属于高级功能；关闭时不可新增/删除 DIRECT 规则，也不在本页展示。 */
  allowDirect: boolean;
};

function delayText(delays: NodeDelayMap, nodeId: string): string {
  const d = delays[nodeId];
  if (d?.ok && typeof d.delay_ms === "number") return `${d.delay_ms}ms`;
  if (d?.ok === false) return "超时";
  return "--";
}

export function ChainPropertiesPanel({
  filter,
  draft,
  ruleRows,
  snippet,
  probeBusy,
  rulesBusy,
  selectedName,
  runningName,
  lastAppliedLabel,
  candidates,
  delays,
  onChangeFilter,
  onProbeEntry,
  onChangeStrategyMode,
  onAddRule,
  onDeleteRule,
  allowDirect,
}: ChainPropertiesPanelProps) {
  const [addingRule, setAddingRule] = useState(false);
  const [newDomain, setNewDomain] = useState("");
  const [newTarget, setNewTarget] = useState<"fixed" | "direct">("fixed");
  const [copied, setCopied] = useState(false);

  const strategyMode: StrategyMode =
    draft.entryMode === "single"
      ? "single"
      : draft.entryStrategy === "fallback"
        ? "fallback"
        : "url-test";

  const visibleRules = ruleRows.filter((row) => allowDirect || row.kind !== "direct_domain");

  function toggleRegion(code: string) {
    onChangeFilter((prev) => {
      const exists = prev.regions.includes(code);
      return {
        ...prev,
        regions: exists ? prev.regions.filter((r) => r !== code) : [...prev.regions, code],
      };
    });
  }

  async function handleAddSubmit(e: FormEvent) {
    e.preventDefault();
    const cleaned = newDomain.trim();
    if (!cleaned) return;
    await onAddRule(cleaned, allowDirect ? newTarget : "fixed");
    setNewDomain("");
    setAddingRule(false);
  }

  async function handleCopySnippet() {
    try {
      await navigator.clipboard.writeText(snippet.raw);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* ignore clipboard error in restricted context */
    }
  }

  return (
    <section className="flex min-h-0 w-[300px] shrink-0 flex-col gap-5 overflow-x-hidden overflow-y-auto border-l border-outline-variant bg-surface-container-low/50 p-4 pb-16">
      <div>
        <h3 className="mb-2.5 flex items-center gap-1.5 font-body-md text-body-md font-semibold text-on-surface">
          <span className="material-symbols-outlined text-[16px] text-on-surface-variant">info</span>
          链路状态详情
        </h3>
        <div className="space-y-2.5 rounded-xl border border-outline-variant bg-surface-container-lowest p-3">
          <div className="flex items-center justify-between gap-2">
            <span className="font-label-sm text-label-sm text-on-surface-variant">已选中编辑</span>
            <span className="truncate font-label-md text-label-md font-medium text-on-surface">
              {selectedName}
            </span>
          </div>
          <div className="flex items-center justify-between gap-2 border-t border-outline-variant/60 pt-2">
            <span className="font-label-sm text-label-sm text-on-surface-variant">当前运行中</span>
            <span className="inline-flex min-w-0 items-center gap-1 truncate font-label-md text-label-md text-secondary">
              {runningName ? (
                <>
                  <span className="material-symbols-outlined text-[14px]">check_circle</span>
                  <span className="truncate">{runningName}</span>
                </>
              ) : (
                <span className="font-mono-sm text-mono-sm text-danger">MATCH,REJECT</span>
              )}
            </span>
          </div>
          <div className="flex items-center justify-between gap-2 border-t border-outline-variant/60 pt-2">
            <span className="font-label-sm text-label-sm text-on-surface-variant">最近应用时间</span>
            <span className="font-mono-sm text-mono-sm text-on-surface-variant">{lastAppliedLabel}</span>
          </div>
        </div>
      </div>

      <div>
        <div className="mb-2.5 flex items-center justify-between gap-2">
          <h3 className="flex min-w-0 items-center gap-1.5 font-body-md text-body-md font-semibold text-on-surface">
            <span className="material-symbols-outlined text-[16px] text-on-surface-variant">tune</span>
            <span className="truncate">入口策略与节点选择</span>
          </h3>
          <button
            type="button"
            disabled={probeBusy}
            onClick={onProbeEntry}
            className="inline-flex items-center gap-1 rounded border border-outline-variant bg-surface-container-lowest px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant hover:text-secondary disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[13px]">speed</span>
            <span>{probeBusy ? "测活中…" : "测活"}</span>
          </button>
        </div>
        <div className="space-y-3 rounded-xl border border-outline-variant bg-surface-container-lowest p-3">
          <div>
            <label className="mb-1 block font-label-sm text-label-sm text-on-surface-variant" htmlFor="chain-strategy-mode">
              策略模式
            </label>
            <select
              id="chain-strategy-mode"
              value={strategyMode}
              onChange={(e) => {
                const next = e.target.value;
                onChangeStrategyMode(
                  next === "fallback" ? "fallback" : next === "single" ? "single" : "url-test",
                );
              }}
              className="w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface focus:border-primary focus:outline-none"
            >
              <option value="url-test">url-test（自动最低延迟）</option>
              <option value="fallback">fallback（故障转移）</option>
              <option value="single">固定节点</option>
            </select>
          </div>
          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className="mb-1 block font-label-sm text-label-sm text-on-surface-variant" htmlFor="chain-probe-interval">
                测速间隔
              </label>
              <input
                id="chain-probe-interval"
                type="text"
                readOnly
                value={`${RELAY_INTERVAL_SEC}s`}
                title="入口 url-test 间隔由核心编译为 300 秒，本页只读"
              className="box-border w-full min-w-0 rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
            />
            </div>
            <div>
              <label className="mb-1 block font-label-sm text-label-sm text-on-surface-variant" htmlFor="chain-probe-tolerance">
                容差阈值
              </label>
              <input
                id="chain-probe-tolerance"
                type="text"
                disabled
                value=""
                placeholder="—"
                title="当前核心没有可配置的 url-test 容差阈值"
                className="box-border w-full min-w-0 rounded-lg border border-outline-variant bg-surface-container px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface-variant"
              />
            </div>
          </div>
          <div>
            <div className="mb-1 font-label-sm text-label-sm text-on-surface-variant">候选入口节点</div>
            <div className="space-y-1.5">
              {candidates.length === 0 ? (
                <div className="rounded-lg border border-outline-variant/60 bg-surface-container-low p-1.5 font-body-sm text-body-sm text-on-surface-variant">
                  当前筛选下暂无候选节点
                </div>
              ) : (
                candidates.slice(0, 8).map((row) => (
                  <label
                    key={row.node.id}
                    className="flex items-center justify-between rounded-lg border border-outline-variant/60 bg-surface-container-low p-1.5"
                  >
                    <span className="flex min-w-0 items-center gap-2 font-mono-sm text-mono-sm text-on-surface">
                      <input
                        type="checkbox"
                        checked
                        disabled
                        title="入口组按来源与筛选纳入候选，单节点勾选暂不单独保存"
                        className="h-4 w-4 rounded border-outline-variant"
                      />
                      <span className="truncate">{row.node.name}</span>
                    </span>
                    <span
                      className={[
                        "shrink-0 font-mono-sm text-mono-sm",
                        delays[row.node.id]?.ok ? "text-secondary" : "text-on-surface-variant",
                      ].join(" ")}
                    >
                      {delayText(delays, row.node.id)}
                    </span>
                  </label>
                ))
              )}
            </div>
          </div>

          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="font-body-sm text-body-sm text-on-surface-variant">最大延迟</span>
              <span className="font-mono-sm text-mono-sm text-on-surface">&lt; {filter.maxDelayMs}ms</span>
            </div>
            <input
              type="range"
              min={50}
              max={500}
              step={10}
              value={filter.maxDelayMs}
              onChange={(e) => {
                const nextVal = Number(e.target.value);
                onChangeFilter((prev) => ({ ...prev, maxDelayMs: nextVal }));
              }}
              aria-label="最大延迟"
              className="h-1.5 w-full cursor-pointer rounded-lg bg-surface-container accent-[var(--pc-secondary)]"
            />
          </div>
          <div>
            <span className="mb-1.5 block font-body-sm text-body-sm text-on-surface-variant">地区筛选</span>
            <div className="flex flex-wrap gap-1.5">
              {REGION_CHIPS.map((code) => {
                const active = filter.regions.includes(code);
                return (
                  <button
                    key={code}
                    type="button"
                    onClick={() => toggleRegion(code)}
                    className={[
                      "rounded border px-2.5 py-0.5 font-mono-sm text-mono-sm transition-colors",
                      active
                        ? "border-secondary bg-secondary-container/35 font-medium text-secondary"
                        : "border-outline-variant bg-surface-container-low text-on-surface-variant hover:border-outline",
                    ].join(" ")}
                  >
                    {code}
                  </button>
                );
              })}
            </div>
          </div>
          <label className="flex cursor-pointer items-center gap-2">
            <input
              type="checkbox"
              checked={filter.onlyAlive}
              onChange={(e) => {
                const checked = e.target.checked;
                onChangeFilter((prev) => ({ ...prev, onlyAlive: checked }));
              }}
              className="h-4 w-4 rounded border-outline-variant accent-[var(--pc-secondary)]"
            />
            <span className="font-body-sm text-body-sm text-on-surface">仅已通过测活</span>
          </label>
          <label className="flex cursor-pointer items-center gap-2">
            <input
              type="checkbox"
              checked={filter.onlyUnlocked}
              onChange={(e) => {
                const checked = e.target.checked;
                onChangeFilter((prev) => ({ ...prev, onlyUnlocked: checked }));
              }}
              className="h-4 w-4 rounded border-outline-variant accent-[var(--pc-secondary)]"
            />
            <span className="font-body-sm text-body-sm text-on-surface">按解锁情况筛选</span>
          </label>
        </div>
      </div>

      <div>
        <div className="mb-2.5 flex items-center justify-between">
          <h3 className="flex items-center gap-1.5 font-body-md text-body-md font-semibold text-on-surface">
            <span className="material-symbols-outlined text-[16px] text-on-surface-variant">rule</span>
            规则配置入口
          </h3>
          <Link
            to="/rules-dns"
            className="font-label-sm text-label-sm text-on-surface-variant underline underline-offset-2 hover:text-on-surface"
          >
            编辑规则
          </Link>
        </div>
        <div className="divide-y divide-outline-variant/70 rounded-xl border border-outline-variant bg-surface-container-lowest">
          {visibleRules.map((row) => {
            const isCustom =
              row.kind === "route_domain" || (allowDirect && row.kind === "direct_domain");
            return (
              <div key={row.key} className="flex items-center justify-between gap-2 p-2.5">
                <span className="truncate font-mono-sm text-mono-sm text-on-surface">{row.ruleSet}</span>
                <span className="inline-flex items-center gap-1">
                  <span
                    className={[
                      "rounded px-1.5 py-0.5 font-label-sm text-label-sm",
                      row.target === "fixed"
                        ? "bg-secondary-container/40 text-secondary"
                        : row.target === "reject"
                          ? "bg-danger/15 font-mono-sm text-mono-sm text-danger"
                          : "bg-surface-container text-on-surface-variant",
                    ].join(" ")}
                  >
                    {row.targetLabel}
                  </span>
                  {isCustom ? (
                    <button
                      type="button"
                      disabled={rulesBusy}
                      onClick={() => void onDeleteRule(row)}
                      title="删除规则"
                      aria-label={`删除规则 ${row.ruleSet}`}
                      className="rounded p-0.5 text-on-surface-variant/70 hover:text-danger disabled:opacity-40"
                    >
                      <span className="material-symbols-outlined text-[13px]">close</span>
                    </button>
                  ) : null}
                </span>
              </div>
            );
          })}
        </div>

        {addingRule ? (
          <form
            onSubmit={(e) => void handleAddSubmit(e)}
            className="mt-2.5 space-y-2 rounded-lg border border-outline-variant bg-surface-container-low p-2.5"
          >
            <input
              type="text"
              autoFocus
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              placeholder="输入域名，如 openai.com"
              className="w-full rounded border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-mono-sm text-mono-sm text-on-surface placeholder:text-on-surface-variant/70 focus:border-secondary focus:outline-none"
              required
            />
            <div className="flex items-center gap-1.5">
              <select
                value={newTarget}
                onChange={(e) => setNewTarget(e.target.value === "direct" ? "direct" : "fixed")}
                aria-label="规则出口"
                className="min-w-0 flex-1 rounded border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-sm text-label-sm text-on-surface focus:border-secondary focus:outline-none"
              >
                <option value="fixed">当前链路</option>
                {allowDirect ? <option value="direct">DIRECT 直连</option> : null}
              </select>
              <button
                type="submit"
                disabled={rulesBusy}
                className="shrink-0 rounded bg-primary-container px-2.5 py-1 font-label-sm text-label-sm text-on-primary hover:bg-primary disabled:opacity-50"
              >
                {rulesBusy ? "保存中" : "添加"}
              </button>
              <button
                type="button"
                onClick={() => {
                  setAddingRule(false);
                  setNewDomain("");
                }}
                className="shrink-0 rounded border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-sm text-label-sm text-on-surface-variant hover:bg-surface-container"
              >
                取消
              </button>
            </div>
          </form>
        ) : (
          <button
            type="button"
            onClick={() => setAddingRule(true)}
            className="mt-2.5 w-full rounded-lg border border-outline-variant bg-surface-container-lowest py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container-low"
          >
            + 添加规则
          </button>
        )}
      </div>

      <div>
        <div className="mb-2 flex items-center justify-between gap-3">
          <h3 className="whitespace-nowrap font-body-md text-body-md font-semibold text-on-surface">
            dialer-proxy 片段
          </h3>
          <button
            type="button"
            onClick={() => void handleCopySnippet()}
            className="inline-flex shrink-0 items-center gap-1 rounded border border-outline-variant bg-surface-container-lowest px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant hover:bg-surface-container-low"
          >
            {copied ? (
              <span className="font-medium text-secondary">已复制 ✓</span>
            ) : (
              <>
                <span className="material-symbols-outlined text-[13px]">content_copy</span>
                <span>复制</span>
              </>
            )}
          </button>
        </div>
        <pre className="overflow-x-auto rounded-lg border border-outline-variant bg-surface-container-low/80 p-3 font-mono-sm text-mono-sm leading-relaxed">
          <code>
            {snippet.lines.map((line, idx) => {
              const pad = " ".repeat(line.indent ?? 0);
              return (
                <div key={`${idx}-${line.key ?? line.value}`}>
                  {pad}
                  {line.key ? (
                    <>
                      <span
                        className={
                          line.accent ? "font-medium text-secondary" : "text-on-surface-variant/80"
                        }
                      >
                        {line.key}:
                      </span>{" "}
                      <span
                        className={
                          line.accent ? "font-medium text-secondary" : "font-medium text-on-surface"
                        }
                      >
                        {line.value}
                      </span>
                    </>
                  ) : (
                    <span className="text-on-surface">{line.value}</span>
                  )}
                </div>
              );
            })}
          </code>
        </pre>
      </div>
    </section>
  );
}
