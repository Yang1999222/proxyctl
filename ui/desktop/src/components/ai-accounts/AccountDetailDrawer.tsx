import { useEffect } from "react";
import { Link } from "react-router-dom";
import type { AIAccountView } from "../../api";
import { StatusBadge } from "../StatusBadge";
import { CredentialCustodyNote } from "./CredentialCustodyNote";
import { launchLabel, loginStatusLabel, platformLabel, statusBadge } from "./labels";

function preflightLabel(account: AIAccountView): string {
  if (!account.profile_bound) return "未绑定环境";
  if (!account.last_gate) return "尚未预检";
  if (account.last_gate.allowed) {
    const country = account.last_gate.probe?.country;
    return country ? `预检通过 · ${country}` : "预检通过";
  }
  return account.last_gate.reason || "预检未通过";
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
}: {
  account: AIAccountView | null;
  busy: string;
  onClose: () => void;
  onEdit: () => void;
  onPreflight: () => void;
  onLaunch: () => void;
  onStop: () => void;
  onDelete: () => void;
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
          <h3 id="ai-account-drawer-title" className="font-title-lg text-title-lg text-on-surface">
            账号详情
          </h3>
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
          <div>
            <div className="font-title-lg text-title-lg text-on-surface">{account.name}</div>
            <div className="mt-0.5 font-label-sm text-label-sm text-outline">
              {platformLabel(account.platform)}
              {account.plan ? ` · ${account.plan}` : ""}
            </div>
            <div className="mt-2">
              <StatusBadge tone={badge.tone} label={badge.label} />
            </div>
          </div>

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={!!busy || !account.profile_bound}
              onClick={onPreflight}
              className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary disabled:opacity-50"
            >
              {busy === "preflight" ? "预检中…" : "检查网络与出口"}
            </button>
            <button
              type="button"
              onClick={onEdit}
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md"
            >
              编辑账号
            </button>
            {running ? (
              <button
                type="button"
                disabled={!!busy}
                onClick={onStop}
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md disabled:opacity-50"
              >
                {busy === "stop" ? "停止中…" : "停止"}
              </button>
            ) : account.launch_ready ? (
              <button
                type="button"
                disabled={!!busy}
                onClick={onLaunch}
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md disabled:opacity-50"
              >
                {busy === "launch" ? "启动中…" : "启动"}
              </button>
            ) : null}
          </div>

          <dl className="grid grid-cols-3 gap-2 rounded-xl border border-outline-variant px-3 py-3 text-center">
            <div>
              <dt className="font-label-sm text-label-sm text-outline">登录状态</dt>
              <dd className="mt-1 font-label-md text-label-md text-on-surface">{loginStatusLabel(account)}</dd>
            </div>
            <div>
              <dt className="font-label-sm text-label-sm text-outline">出口预检</dt>
              <dd className="mt-1 font-label-md text-label-md text-on-surface">{preflightLabel(account)}</dd>
            </div>
            <div>
              <dt className="font-label-sm text-label-sm text-outline">启动方式</dt>
              <dd className="mt-1 font-label-md text-label-md text-on-surface">{launchLabel(account.launch_method)}</dd>
            </div>
          </dl>

          <section>
            <h4 className="mb-2 font-label-md text-label-md text-on-surface">基本信息</h4>
            <dl className="space-y-2 font-body-sm text-body-sm">
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">登录状态</dt>
                <dd>{loginStatusLabel(account)}</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">订阅套餐</dt>
                <dd>{account.plan || "未填写"}</dd>
              </div>
            </dl>
          </section>

          <section>
            <div className="mb-2 flex items-center justify-between">
              <h4 className="font-label-md text-label-md text-on-surface">运行环境</h4>
              <Link to="/profiles" className="font-label-sm text-label-sm underline">
                更换环境
              </Link>
            </div>
            <dl className="space-y-2 font-body-sm text-body-sm">
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">环境名称</dt>
                <dd>{account.profile_bound ? account.profile_name || "已绑定" : "未绑定"}</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">绑定链路</dt>
                <dd>
                  {account.chain_name || (account.profile_bound ? "链路未解析" : "未绑定")}
                  {account.profile_bound && account.chain_valid === false ? " · 无效" : ""}
                </dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">出口预检</dt>
                <dd>{preflightLabel(account)}</dd>
              </div>
              <div className="flex justify-between gap-3">
                <dt className="text-on-surface-variant">启动方式</dt>
                <dd>{launchLabel(account.launch_method)}</dd>
              </div>
            </dl>
          </section>

          <p className="rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2 font-label-sm text-label-sm text-on-surface-variant">
            登录请在官方客户端或独立浏览器内确认。本页不收集密码、令牌或邮箱，也不展示本地环境路径。
          </p>

          <CredentialCustodyNote compact headingId="ai-account-drawer-custody-title" />

          {account.launch_method !== "browser" ? (
            <p className="rounded-lg border border-amber-400/40 bg-amber-500/10 px-3 py-2 font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
              Claude Desktop 与 Claude Code 仍拒绝按账号启动。可改用独立浏览器。
            </p>
          ) : null}

          <button
            type="button"
            onClick={onDelete}
            className="font-label-md text-label-md text-danger underline"
          >
            移除账号关联
          </button>
        </div>
      </aside>
    </div>
  );
}
