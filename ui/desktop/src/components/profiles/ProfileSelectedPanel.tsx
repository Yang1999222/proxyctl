import type { BrowserProfileView, ExitGateResult } from "../../api";
import { formatBrowserKind } from "./types";

const actionClass =
  "inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container hover:text-on-surface disabled:opacity-50";

/** Selected-environment actions that used to live on profile cards. */
export function ProfileSelectedPanel({
  profile,
  gate,
  busyAction,
  copied,
  blocked,
  onPreflight,
  onLaunch,
  onStop,
  onCopyProxyURL,
  onEdit,
  onReset,
  onDelete,
  onAudit,
  onConfirmAnchor,
}: {
  profile: BrowserProfileView;
  gate?: ExitGateResult;
  busyAction: string;
  copied: boolean;
  blocked: boolean;
  onPreflight: () => void;
  onLaunch: () => void;
  onStop: () => void;
  onCopyProxyURL: () => void;
  onEdit: () => void;
  onReset: () => void;
  onDelete: () => void;
  onAudit: () => void;
  onConfirmAnchor: () => void;
}) {
  const running = !!profile.runtime?.running;
  const busy = !!busyAction;
  const circuitBroken = !!profile.circuit_break?.active;
  const chainLabel = profile.chain_name || profile.chain_id || "未绑定链路";
  const countries = profile.exit_policy?.allowed_countries ?? [];
  const countryLabel = countries.length > 0 ? countries.join(", ") : "未限制";
  const boundIPLabel = profile.exit_policy?.bound_ipv4 ? "已设置固定 IPv4" : "未绑定固定 IPv4";
  const gateLabel = profile.exit_policy?.enabled === false ? "出口门禁关闭" : "出口门禁开启";

  return (
    <section
      aria-label={`环境 ${profile.name} 的操作`}
      className="mb-4 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3"
    >
      <div className="mb-3 flex flex-wrap items-start justify-between gap-2">
        <div>
          {!blocked && (
            <>
              <h2 className="font-title-lg text-title-lg text-on-surface">{profile.name}</h2>
              <p className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">
                绑定链路：{chainLabel}
                {profile.chain_valid ? "" : " · 失效 · REJECT"}
                {gate?.allowed ? " · 预检通过" : ""}
              </p>
            </>
          )}
          <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
            {gateLabel} · 出口国家 {countryLabel} · {boundIPLabel}
          </p>
        </div>
        <p className="font-label-sm text-label-sm text-on-surface-variant">
          {running ? "运行中" : "已停止"} · {formatBrowserKind(running ? profile.runtime?.browser : profile.browser)}
          {" · 端口 "}
          {profile.port}
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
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
        {!blocked &&
          (running ? (
            <button type="button" disabled={busy} onClick={onStop} className={actionClass}>
              {busyAction === "stop" ? "停止中…" : "停止"}
            </button>
          ) : (
            <button
              type="button"
              disabled={busy || circuitBroken}
              onClick={onLaunch}
              className={actionClass}
            >
              {busyAction === "launch" ? "启动中…" : "启动"}
            </button>
          ))}
        {!blocked && (
          <button type="button" disabled={busy} onClick={onPreflight} className={actionClass}>
            {busyAction === "preflight" ? "预检中…" : "预检"}
          </button>
        )}
        <button type="button" disabled={busy} onClick={onCopyProxyURL} className={actionClass}>
          {copied ? "已复制" : busyAction === "copy" ? "获取中…" : "复制代理地址"}
        </button>
        <button type="button" disabled={busy} onClick={onAudit} className={actionClass}>
          审计
        </button>
        <button type="button" disabled={busy} onClick={onEdit} className={actionClass}>
          编辑
        </button>
        <button
          type="button"
          disabled={busy || running}
          title={running ? "请先停止运行中的浏览器，再重置用户数据目录" : "清空该环境的浏览器 Cookie 与缓存"}
          onClick={onReset}
          className={actionClass}
        >
          重置
        </button>
        <button
          type="button"
          disabled={busy}
          onClick={onDelete}
          className="inline-flex items-center gap-1 rounded-lg border border-danger/30 bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-danger hover:bg-danger/10 disabled:opacity-50"
        >
          删除
        </button>
      </div>
    </section>
  );
}
