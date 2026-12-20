import { Link } from "react-router-dom";
import type { BrowserProfileView } from "../../api";
import type { ProfileStartBlock } from "./types";
import { formatCircuitViolation } from "./types";

export function ProfileBlockedPanel({
  profile,
  block,
  busy,
  onPreflight,
  onConfirmAnchor,
}: {
  profile: BrowserProfileView;
  block: ProfileStartBlock;
  busy: boolean;
  onPreflight: () => void;
  onConfirmAnchor: () => void;
}) {
  const circuitBroken = !!profile.circuit_break?.active;
  const cb = profile.circuit_break;
  const chainLabel = profile.chain_name || profile.chain_id || "未绑定链路";

  return (
    <section
      id={`profile-block-${profile.id}`}
      aria-labelledby={`profile-block-title-${profile.id}`}
      className="mb-4 rounded-xl border border-outline-variant bg-surface-container-lowest p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2
              id={`profile-block-title-${profile.id}`}
              className="font-title-lg text-title-lg text-on-surface"
            >
              {profile.name}
            </h2>
            <span className="inline-flex items-center gap-1 rounded-full border border-danger/30 bg-danger/10 px-2 py-0.5 font-label-sm text-label-sm text-danger">
              <span className="material-symbols-outlined text-[14px]">block</span>
              启动受阻
            </span>
          </div>
        </div>
        <p className="font-label-md text-label-md text-on-surface-variant">
          绑定链路：{chainLabel}
        </p>
      </div>

      <h3 className="mt-4 font-label-md text-label-md text-on-surface">绑定链路与出口预检详情</h3>

      <div className="mt-2 rounded-lg border border-danger/25 bg-danger/5 px-3.5 py-3">
        <p className="flex items-start gap-2 break-words font-body-sm text-body-sm text-on-surface">
          <span className="material-symbols-outlined mt-0.5 shrink-0 text-[16px] text-danger">
            gpp_bad
          </span>
          <span>
            {block.reason}
            {!/REJECT/.test(block.reason)
              ? " 链路处于 REJECT 状态，为防止真实 IP 泄露已阻止浏览器启动。"
              : ""}
          </span>
        </p>
        {circuitBroken && cb && (
          <p className="mt-2 font-label-sm text-label-sm text-on-surface-variant">
            熔断 · 监听器 REJECT。桥接已锁定，请确认当前出口可信后手动解除熔断
            {cb.violation ? `（${formatCircuitViolation(cb.violation)}）` : ""}。
          </p>
        )}
        <div className="mt-3 flex flex-wrap items-center gap-2">
          {block.goRoutes && (
            <Link
              to="/routes"
              className="inline-flex items-center gap-1 rounded-lg bg-primary-container px-2.5 py-1 font-label-md text-label-md text-on-primary hover:bg-primary"
            >
              前往链路修复
            </Link>
          )}
          {circuitBroken && (
            <button
              type="button"
              disabled={busy}
              onClick={onConfirmAnchor}
              className="inline-flex items-center gap-1 rounded-lg border border-secondary/40 bg-secondary-container/35 px-2.5 py-1 font-label-md text-label-md text-secondary hover:bg-secondary-container/55 disabled:opacity-50"
            >
              确认出口锚点
            </button>
          )}
          <button
            type="button"
            disabled={busy}
            onClick={onPreflight}
            className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface hover:bg-surface-container disabled:opacity-50"
          >
            重新预检
          </button>
        </div>
      </div>
    </section>
  );
}
