import { useEffect } from "react";
import { Link } from "react-router-dom";
import type { AIAccountView } from "../../api";
import { StatusBadge } from "../StatusBadge";
import { buttonClass } from "../Button";
import { CredentialCustodyNote } from "./CredentialCustodyNote";
import { launchLabel, loginStatusLabel, platformLabel, primaryAction, statusBadge } from "./labels";

function preflightLabel(account: AIAccountView): string {
  if (!account.profile_bound) return "未绑定环境";
  if (!account.last_gate) return "尚未预检";
  if (account.last_gate.allowed) {
    const country = account.last_gate.probe?.country;
    return country ? `预检通过 · ${country}` : "预检通过";
  }
  return account.last_gate.reason || "预检未通过";
}

function DetailRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-start justify-between gap-4 border-b border-outline-variant py-3">
      <dt className="font-body-sm text-body-sm text-on-surface-variant">{label}</dt>
      <dd className="max-w-[60%] text-right font-body-sm text-body-sm text-on-surface break-words">{value}</dd>
    </div>
  );
}

export function AccountDetailDrawer({
  account,
  busy,
  onClose,
  onEdit,
  onPreflight,
  onLaunch,
  onStop,
  onDelete,
  onNext,
}: {
  account: AIAccountView | null;
  busy: string;
  onClose: () => void;
  onEdit: () => void;
  onPreflight: () => void;
  onLaunch: () => void;
  onStop: () => void;
  onDelete: () => void;
  onNext: () => void;
}) {
  useEffect(() => {
    if (!account) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [account, onClose]);

  if (!account) return null;
  const badge = statusBadge(account);
  const running = account.status === "running";
  const next = primaryAction(account);

  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-on-surface/20" onClick={onClose}>
      <aside
        className="flex h-full w-full max-w-md flex-col border-l border-outline-variant bg-surface-container-lowest shadow-lg"
        role="dialog"
        aria-modal="true"
        aria-labelledby="ai-account-drawer-title"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant px-5 py-4">
          <div>
            <h3 id="ai-account-drawer-title" className="font-title-lg text-title-lg text-on-surface">
              {account.name}
            </h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">账号详情</p>
          </div>
          <button
            type="button"
            aria-label="关闭详情"
            onClick={onClose}
            className="rounded-lg p-1 text-on-surface-variant hover:bg-surface-container-low"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge tone={badge.tone} label={badge.label} />
            <span className="font-label-sm text-label-sm text-on-surface-variant">
              {platformLabel(account.platform)}
              {account.plan ? ` · ${account.plan}` : ""}
            </span>
          </div>

          <dl>
            <DetailRow label="平台" value={platformLabel(account.platform)} />
            <DetailRow label="订阅 · 手动记录" value={account.plan || "未填写"} />
            <DetailRow label="运行环境" value={account.profile_bound ? account.profile_name || "已绑定" : "未绑定"} />
            <DetailRow
              label="绑定链路"
              value={`${account.chain_name || (account.profile_bound ? "链路未解析" : "—")}${
                account.profile_bound && account.chain_valid === false ? " · 无效" : ""
              }`}
            />
            <DetailRow label="启动偏好" value={launchLabel(account.launch_method)} />
            <DetailRow label="当前状态" value={badge.label} />
            <DetailRow label="登录身份" value={loginStatusLabel(account)} />
            <DetailRow label="出口预检" value={preflightLabel(account)} />
          </dl>

          <p className="rounded-lg bg-surface-container-low px-3 py-2 font-label-sm text-label-sm text-on-surface-variant">
            会话由官方应用或浏览器目录保管。更换环境不会迁移 Cookie。本页不收集密码、令牌或邮箱，也不展示本地环境路径。
          </p>

          <CredentialCustodyNote compact headingId="ai-account-drawer-custody-title" />

          {account.launch_method !== "browser" ? (
            <p className="rounded-lg border border-amber-400/40 bg-amber-500/10 px-3 py-2 font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
              Claude Desktop 与 Claude Code 仍拒绝按账号启动。可改用独立浏览器。
            </p>
          ) : null}

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={!!busy || !account.profile_bound}
              onClick={onPreflight}
              className={buttonClass("secondary")}
            >
              {busy === "preflight" ? "预检中…" : "检查网络与出口"}
            </button>
            <button type="button" onClick={onEdit} className={buttonClass("secondary")}>
              编辑资料
            </button>
            <Link to="/profiles" className={buttonClass("secondary")}>
              更换环境
            </Link>
            {running ? (
              <button type="button" disabled={!!busy} onClick={onStop} className={buttonClass("secondary")}>
                {busy === "stop" ? "停止中…" : "停止"}
              </button>
            ) : account.launch_ready ? (
              <button type="button" disabled={!!busy} onClick={onLaunch} className={buttonClass("secondary")}>
                {busy === "launch" ? "启动中…" : "启动"}
              </button>
            ) : null}
          </div>

          <button type="button" onClick={onDelete} className="font-label-md text-label-md text-danger underline">
            移除账号关联
          </button>
        </div>
        <div className="border-t border-outline-variant px-5 py-3">
          <button type="button" disabled={!!busy} onClick={onNext} className={buttonClass("primary", "w-full")}>
            {next.label}
          </button>
        </div>
      </aside>
    </div>
  );
}
