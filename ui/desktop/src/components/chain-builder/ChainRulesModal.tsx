import { FormEvent, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import type { RuleRowView } from "../../lib/chainBuilder";

type ChainRulesModalProps = {
  open: boolean;
  ruleRows: RuleRowView[];
  dnsLabel: string;
  rulesBusy: boolean;
  onAddRule: (domain: string, target: "fixed" | "reject") => Promise<void>;
  onDeleteRule: (row: RuleRowView) => Promise<void>;
  onClose: () => void;
};

export function ChainRulesModal({
  open,
  ruleRows,
  dnsLabel,
  rulesBusy,
  onAddRule,
  onDeleteRule,
  onClose,
}: ChainRulesModalProps) {
  const [domain, setDomain] = useState("");
  const [target, setTarget] = useState<"fixed" | "reject">("fixed");

  useEffect(() => {
    if (!open) return;
    setDomain("");
    setTarget("fixed");
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  const visibleRules = ruleRows.filter((row) => row.kind !== "direct_domain" && row.kind !== "default");

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const cleaned = domain.trim();
    if (!cleaned) return;
    await onAddRule(cleaned, target);
    setDomain("");
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="chain-rules-title"
      onClick={onClose}
    >
      <div
        className="flex max-h-[85vh] w-full max-w-lg flex-col rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-3 flex items-center justify-between gap-3">
          <h3 id="chain-rules-title" className="font-title-lg text-title-lg text-on-surface">
            规则与 DNS
          </h3>
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭规则与 DNS"
            className="rounded-lg p-1 text-on-surface-variant hover:bg-surface-container-low hover:text-on-surface"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <p className="mb-3 font-body-sm text-body-sm text-on-surface-variant">
          DNS 保护：{dnsLabel}。未匹配或落地不可用时阻断连接，不回退直连。
        </p>
        <div className="mb-3 divide-y divide-outline-variant/70 rounded-xl border border-outline-variant">
          {visibleRules.map((row) => (
            <div key={row.key} className="flex items-center justify-between gap-2 p-2.5">
              <span className="truncate font-mono-sm text-mono-sm text-on-surface">{row.ruleSet}</span>
              <span className="inline-flex items-center gap-1">
                <span className="rounded bg-secondary-container/40 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
                  {row.targetLabel === "REJECT" ? "REJECT" : "固定落地"}
                </span>
                {row.kind === "route_domain" ? (
                  <button
                    type="button"
                    disabled={rulesBusy}
                    onClick={() => void onDeleteRule(row)}
                    aria-label={`删除规则 ${row.ruleSet}`}
                    className="rounded p-0.5 text-on-surface-variant/70 hover:text-danger disabled:opacity-40"
                  >
                    <span className="material-symbols-outlined text-[13px]">close</span>
                  </button>
                ) : null}
              </span>
            </div>
          ))}
          <div className="flex items-center justify-between gap-2 p-2.5">
            <span className="font-mono-sm text-mono-sm text-on-surface">MATCH</span>
            <span className="rounded bg-danger/15 px-1.5 py-0.5 font-mono-sm text-mono-sm text-danger">
              REJECT
            </span>
          </div>
        </div>
        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-2">
          <label className="block font-label-sm text-label-sm text-on-surface-variant" htmlFor="chain-rule-domain">
            域名后缀
          </label>
          <input
            id="chain-rule-domain"
            type="text"
            value={domain}
            onChange={(e) => setDomain(e.target.value)}
            placeholder="example.com"
            className="w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface placeholder:text-on-surface-variant/70 focus:border-secondary focus:outline-none"
          />
          <div className="flex items-center gap-2">
            <select
              value={target}
              onChange={(e) => setTarget(e.target.value === "reject" ? "reject" : "fixed")}
              aria-label="规则出口"
              className="min-w-0 flex-1 rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-label-sm text-label-sm text-on-surface focus:border-secondary focus:outline-none"
            >
              <option value="fixed">固定落地</option>
              <option value="reject">REJECT</option>
            </select>
            <button
              type="submit"
              disabled={rulesBusy}
              className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
            >
              {rulesBusy ? "保存中" : "添加规则"}
            </button>
          </div>
        </form>
        <p className="mt-3 font-label-sm text-label-sm text-on-surface-variant">
          未匹配流量保持 MATCH,REJECT。完整规则与 DNS 设置见{" "}
          <Link className="text-secondary underline" to="/rules-dns" onClick={onClose}>
            规则与 DNS
          </Link>
          。
        </p>
      </div>
    </div>
  );
}
