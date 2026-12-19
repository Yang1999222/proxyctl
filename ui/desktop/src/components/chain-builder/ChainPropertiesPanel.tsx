import { FormEvent, useState } from "react";
import type {
  ChainDraft,
  EntryFilterState,
  RuleRowView,
  YamlSnippetLine,
} from "../../lib/chainBuilder";

const REGION_CHIPS = ["HK", "JP", "SG", "US", "TW"] as const;

type ChainPropertiesPanelProps = {
  filter: EntryFilterState;
  draft: ChainDraft;
  ruleRows: RuleRowView[];
  snippet: { lines: YamlSnippetLine[]; raw: string };
  probeBusy: boolean;
  rulesBusy: boolean;
  onChangeFilter: (updater: (prev: EntryFilterState) => EntryFilterState) => void;
  onProbeEntry: () => void;
  onAddRule: (domain: string, target: "fixed" | "direct") => Promise<void>;
  onDeleteRule: (row: RuleRowView) => Promise<void>;
  /** 直连白名单属于高级功能；关闭时不可新增/删除 DIRECT 规则（已保存的仍显示并生效）。 */
  allowDirect: boolean;
};

export function ChainPropertiesPanel({
  filter,
  draft,
  ruleRows,
  snippet,
  probeBusy,
  rulesBusy,
  onChangeFilter,
  onProbeEntry,
  onAddRule,
  onDeleteRule,
  allowDirect,
}: ChainPropertiesPanelProps) {
  const [addingRule, setAddingRule] = useState(false);
  const [newDomain, setNewDomain] = useState("");
  const [newTarget, setNewTarget] = useState<"fixed" | "direct">("fixed");
  const [copied, setCopied] = useState(false);

  const isSingleMode = draft.entryMode === "single";

  function toggleRegion(code: string) {
    onChangeFilter((prev) => {
      const exists = prev.regions.includes(code);
      return {
        ...prev,
        regions: exists
          ? prev.regions.filter((r) => r !== code)
          : [...prev.regions, code],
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
    <section className="flex min-h-0 w-[304px] shrink-0 flex-col gap-5 overflow-y-auto bg-surface-container-lowest p-5 pb-16">
      {/* Entry Filter Conditions */}
      <div>
        <div className="mb-3 flex items-center justify-between gap-2">
          <h2 className="font-body-md text-body-md font-semibold text-on-surface">
            入口筛选条件
          </h2>
          <button
            type="button"
            disabled={probeBusy}
            onClick={onProbeEntry}
            className="inline-flex items-center gap-1 rounded border border-outline-variant bg-surface-container-lowest px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant shadow-xs transition-colors hover:bg-surface-container-low hover:text-secondary disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[13px]">speed</span>
            <span>{probeBusy ? "测活中…" : "测活"}</span>
          </button>
        </div>

        <div className="space-y-3">
          {/* Max Latency Slider */}
          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="font-body-sm text-body-sm text-on-surface-variant">最大延迟</span>
              <span className="font-mono-sm text-mono-sm text-on-surface">
                &lt; {filter.maxDelayMs}ms
              </span>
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

          {/* Region Multi-select Chips */}
          <div>
            <span className="mb-1.5 block font-body-sm text-body-sm text-on-surface-variant">
              地区筛选
            </span>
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

          {/* Checkboxes */}
          <div className="space-y-2 pt-1">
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

          {isSingleMode && (
            <p className="font-label-sm text-label-sm text-on-surface-variant/80">
              当前为指定节点模式；切换为「策略组」或预览 YAML 时将应用以上筛选条件。
            </p>
          )}
        </div>
      </div>

      <hr className="border-outline-variant" />

      {/* Routing Rules */}
      <div>
        <h2 className="mb-2.5 font-body-md text-body-md font-semibold text-on-surface">
          分流规则指向
        </h2>
        <div className="overflow-x-auto rounded-lg border border-outline-variant shadow-xs">
          <table className="w-full border-collapse text-left">
            <thead>
              <tr className="border-b border-outline-variant bg-surface-container-low font-label-sm text-label-sm text-on-surface-variant">
                <th className="px-2 py-1.5 font-medium whitespace-nowrap">规则集</th>
                <th className="px-2 py-1.5 text-right font-medium whitespace-nowrap">出口</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-outline-variant font-mono text-[11px] leading-[16px]">
              {ruleRows.map((row) => {
                const isCustom =
                  row.kind === "route_domain" || (allowDirect && row.kind === "direct_domain");
                return (
                  <tr
                    key={row.key}
                    className={row.kind === "default" ? "bg-surface-container-low/50" : ""}
                  >
                    <td className="px-2 py-1.5 whitespace-nowrap text-on-surface">
                      {row.ruleSet}
                    </td>
                    <td className="px-2 py-1.5 text-right whitespace-nowrap">
                      <span className="inline-flex items-center justify-end gap-1">
                        <span
                          className={[
                            "inline-block max-w-[76px] truncate whitespace-nowrap rounded-full px-1.5 py-0.5 font-label-sm text-label-sm",
                            row.target === "fixed"
                              ? "bg-secondary-container/45 text-secondary"
                              : row.target === "reject"
                                ? "bg-danger/15 text-danger"
                                : "bg-surface-container text-on-surface-variant",
                          ].join(" ")}
                          title={row.targetLabel}
                        >
                          {row.targetLabel}
                        </span>
                        {isCustom && (
                          <button
                            type="button"
                            disabled={rulesBusy}
                            onClick={() => void onDeleteRule(row)}
                            title="删除规则"
                            aria-label={`删除规则 ${row.ruleSet}`}
                            className="rounded p-0.5 text-on-surface-variant/70 transition-colors hover:bg-surface-container hover:text-danger disabled:opacity-40"
                          >
                            <span className="material-symbols-outlined text-[13px]">close</span>
                          </button>
                        )}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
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
                onChange={(e) =>
                  setNewTarget(e.target.value === "direct" ? "direct" : "fixed")
                }
                aria-label="规则出口"
                className="min-w-0 flex-1 rounded border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-sm text-label-sm text-on-surface focus:border-secondary focus:outline-none"
              >
                <option value="fixed">固定 IP 出口</option>
                {allowDirect && <option value="direct">DIRECT 直连</option>}
              </select>
              <button
                type="submit"
                disabled={rulesBusy}
                className="shrink-0 rounded bg-primary-container px-2.5 py-1 font-label-sm text-label-sm text-on-primary transition-colors hover:bg-primary disabled:opacity-50"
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
            className="mt-2.5 w-full rounded-lg border border-outline-variant bg-surface-container-lowest py-1.5 font-label-md text-label-md text-on-surface shadow-xs transition-colors duration-150 hover:bg-surface-container-low"
          >
            + 添加规则
          </button>
        )}

        <div className="mt-2 flex items-center gap-1.5 rounded-lg bg-secondary-container/30 px-2.5 py-1.5 font-label-sm text-label-sm text-secondary">
          <span className="material-symbols-outlined text-[14px]">info</span>
          <span>大部分国外网站已指向固定 IP 出口</span>
        </div>
      </div>

      <hr className="border-outline-variant" />

      {/* Generated dialer-proxy YAML Snippet */}
      <div>
        <div className="mb-2 flex items-center justify-between gap-3">
          <h2 className="whitespace-nowrap font-body-md text-body-md font-semibold text-on-surface">
            dialer-proxy 片段
          </h2>
          <button
            type="button"
            onClick={() => void handleCopySnippet()}
            className="inline-flex shrink-0 items-center gap-1 rounded border border-outline-variant bg-surface-container-lowest px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant shadow-xs transition-colors hover:bg-surface-container-low hover:text-on-surface"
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
                          line.accent
                            ? "font-medium text-secondary"
                            : "text-on-surface-variant/80"
                        }
                      >
                        {line.key}:
                      </span>{" "}
                      <span
                        className={
                          line.accent
                            ? "font-medium text-secondary"
                            : "font-medium text-on-surface"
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
