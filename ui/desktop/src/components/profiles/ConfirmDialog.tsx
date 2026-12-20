import { useEffect } from "react";
import type { ConfirmAction } from "./types";
import { formatCircuitViolation } from "./types";
export function ConfirmDialog({
  action,
  busy,
  onCancel,
  onConfirm,
}: {
  action: ConfirmAction | null;
  busy: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  useEffect(() => {
    if (!action) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onCancel();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [action, onCancel]);

  if (!action) return null;

  const isDelete = action.kind === "delete";
  const isConfirmAnchor = action.kind === "confirmAnchor";
  const cb = isConfirmAnchor ? action.profile.circuit_break : undefined;
  const staticAnchor =
    isConfirmAnchor &&
    (action.profile.exit_policy?.anchor_mode ?? "").toLowerCase() === "static" &&
    !!cb?.observed_exit;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="profile-confirm-title"
      onClick={onCancel}
    >
      <div
        className="w-full max-w-md rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <h3 id="profile-confirm-title" className="font-title-lg text-title-lg text-on-surface">
          {isConfirmAnchor
            ? `解除「${action.profile.name}」的出口熔断？`
            : isDelete
              ? `删除环境「${action.profile.name}」？`
              : `重置「${action.profile.name}」的数据目录？`}
        </h3>
        <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
          {isConfirmAnchor ? (
            <>
              漂移或连续探测失败触发的熔断仅可手动确认解除：将清除熔断状态、解锁认证桥接，并重新编译监听器（不再强制
              REJECT）。
              {cb?.violation && (
                <span className="mt-2 block">
                  原因：{formatCircuitViolation(cb.violation)}
                  {cb.reason ? `（${cb.reason}）` : ""}
                </span>
              )}
              {staticAnchor && (
                <span className="mt-2 block">
                  当前为 static 锚定模式，将同时把观测到的出口写入新锚点（含 IP）。
                </span>
              )}
            </>
          ) : isDelete ? (
            "将永久移除该隔离环境目录及全部本地数据，不可恢复。"
          ) : (
            "将清空该环境的本地 Cookie、缓存与会话存储，但保留环境配置与链路绑定。"
          )}
        </p>
        <div className="mt-5 flex items-center justify-end gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={onCancel}
            className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container disabled:opacity-50"
          >
            取消
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={onConfirm}
            className={[
              "rounded-lg px-3.5 py-1.5 font-label-md text-label-md disabled:opacity-50",
              isConfirmAnchor
                ? "border border-secondary/40 bg-secondary-container/40 text-secondary hover:bg-secondary-container/60"
                : "border border-danger/40 bg-danger/15 text-danger hover:bg-danger/25",
            ].join(" ")}
          >
            {busy
              ? "处理中…"
              : isConfirmAnchor
                ? "确认并解除熔断"
                : isDelete
                  ? "确认删除"
                  : "确认重置"}
          </button>
        </div>
      </div>
    </div>
  );
}

