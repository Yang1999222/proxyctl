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

  return (
    <section
      id={`profile-block-${profile.id}`}
      aria-labelledby={`profile-block-title-${profile.id}`}
      className="mb-4 rounded-xl border border-danger/40 bg-danger/5 p-4"
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h2
            id={`profile-block-title-${profile.id}`}
            className="font-title-lg text-title-lg text-on-surface"
          >
            {profile.name}
          </h2>
          <p className="mt-1 inline-flex items-center gap-1 font-label-md text-label-md text-danger">
            <span className="material-symbols-outlined text-[16px]">block</span>
            启动受阻
          </p>
        </div>
        {circuitBroken && (
          <span className="rounded-full border border-danger/40 bg-danger/10 px-2 py-0.5 font-label-sm text-label-sm text-danger">
            熔断 · 监听器 REJECT
          </span>
        )}
      </div>

      <p className="mt-3 break-words font-body-sm text-body-sm text-on-surface">{block.reason}</p>

      {circuitBroken && cb && (
        <p className="mt-1 font-label-sm text-label-sm text-on-surface-variant">
          桥接已锁定。请确认当前出口可信后手动解除熔断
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
            <span className="material-symbols-outlined text-[15px]">arrow_forward</span>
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
    </section>
  );
}
