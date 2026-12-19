import type { BrowserProfileView, ExitGateResult } from "../../api";
import { formatBrowserKind, formatCircuitViolation, formatShortTime } from "./types";
export function ProfileCard({
  profile,
  gate,
  busyAction,
  copied,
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
  const fp = profile.fingerprint ?? {};
  const ep = profile.exit_policy ?? { enabled: true };
  const listenHost = profile.listen || "127.0.0.1";
  const circuitBroken = !!profile.circuit_break?.active;
  const cb = profile.circuit_break;

  return (
    <article
      className={[
        "flex flex-col rounded-xl border p-4 transition-colors",
        circuitBroken
          ? "border-danger/50 bg-danger/5"
          : running
            ? "border-secondary bg-surface-container-low shadow-sm"
            : "border-outline-variant bg-surface-container-lowest",
      ].join(" ")}
    >
      {/* Header: Name + Running State */}
      <div className="flex items-start justify-between gap-2.5">
        <div className="min-w-0 flex-1">
          <h2 className="truncate font-title-lg text-title-lg text-on-surface" title={profile.name}>
            {profile.name}
          </h2>
          {(profile.preset === "ai" || profile.exit_policy?.require_supported_area) && (
            <div className="mt-1 flex flex-wrap gap-1.5 font-label-sm text-label-sm">
              {profile.preset === "ai" && (
                <span className="rounded-full border border-outline-variant bg-surface-container px-2 py-0.5 text-on-surface-variant">
                  AI 预设
                </span>
              )}
              {profile.exit_policy?.require_supported_area ? (
                <span className="rounded-full border border-secondary/30 bg-secondary-container/40 px-2 py-0.5 text-secondary">
                  支持地区校验
                </span>
              ) : (
                <span className="rounded-full border border-amber-400/40 bg-amber-500/10 px-2 py-0.5 text-amber-700 dark:text-amber-300">
                  支持地区校验已关闭
                </span>
              )}
            </div>
          )}
          {profile.notes && (
            <p
              className="mt-0.5 line-clamp-2 font-body-sm text-body-sm text-on-surface-variant"
              title={profile.notes}
            >
              {profile.notes}
            </p>
          )}
        </div>

        <span
          className={[
            "inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-label-sm text-label-sm",
            running
              ? "border-secondary/30 bg-secondary-container/40 text-secondary"
              : "border-outline-variant bg-surface-container text-outline",
          ].join(" ")}
        >
          <span
            className={[
              "h-1.5 w-1.5 rounded-full",
              running ? "bg-secondary shadow-[0_0_6px_var(--pc-secondary)]" : "bg-outline",
            ].join(" ")}
          />
          {running ? (
            <span>
              运行中
              {profile.runtime?.browser ? ` · ${formatBrowserKind(profile.runtime.browser)}` : ""}
              {profile.runtime?.pid ? ` · PID ${profile.runtime.pid}` : ""}
            </span>
          ) : (
            <span>已停止 · {formatBrowserKind(profile.browser)}</span>
          )}
        </span>
      </div>

      {circuitBroken && cb && (
        <div className="mt-3 rounded-lg border border-danger/45 bg-danger/10 px-2.5 py-2 font-label-sm text-label-sm text-danger">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <span className="inline-flex items-center gap-1 font-medium">
              <span className="material-symbols-outlined text-[15px]">warning</span>
              出口熔断 · 监听器 REJECT
            </span>
            {cb.triggered_at && (
              <span className="font-mono-sm text-mono-sm opacity-80">
                {formatShortTime(cb.triggered_at)}
              </span>
            )}
          </div>
          <p className="mt-1 break-words">
            {formatCircuitViolation(cb.violation)}
            {cb.reason ? ` · ${cb.reason}` : ""}
          </p>
          {cb.observed_exit?.country_code && (
            <p className="mt-0.5 font-mono-sm text-mono-sm opacity-90">
              观测出口：{cb.observed_exit.country_code}
              {cb.observed_exit.region ? ` · ${cb.observed_exit.region}` : ""}
              {cb.observed_exit.city ? ` · ${cb.observed_exit.city}` : ""}
            </p>
          )}
          <p className="mt-1 text-on-surface-variant">
            桥接已锁定（503）。请确认当前出口可信后手动解除熔断。
          </p>
        </div>
      )}

      {/* Info Rows */}
      <div className="mt-3.5 flex-1 space-y-2 border-t border-outline-variant/60 pb-3.5 pt-3">
        {/* Bound Chain + Validity */}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-1.5 font-body-sm text-body-sm text-on-surface">
            <span className="material-symbols-outlined shrink-0 text-[15px] text-on-surface-variant">
              route
            </span>
            <span className="truncate font-medium">
              {profile.chain_name || (profile.chain_id ? profile.chain_id : "未绑定链路")}
            </span>
          </div>
          {profile.chain_valid ? (
            <span className="inline-flex shrink-0 items-center gap-1 rounded-md border border-secondary/25 bg-secondary-container/25 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
              <span className="material-symbols-outlined text-[13px]">verified</span>
              链路有效
            </span>
          ) : (
            <span
              title="链路缺失或节点失效，Mihomo 已编译为 REJECT（绝不回退直连）"
              className="inline-flex shrink-0 items-center gap-1 rounded-md border border-danger/40 bg-danger/10 px-1.5 py-0.5 font-label-sm text-label-sm text-danger"
            >
              <span className="material-symbols-outlined text-[13px]">gpp_bad</span>
              失效 · REJECT 阻断
            </span>
          )}
        </div>

        {/* Loopback Endpoint + Username (never password) */}
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-surface-container-low/80 px-2.5 py-1.5">
          <div className="flex items-center gap-1.5 font-mono-sm text-mono-sm text-on-surface">
            <span className="material-symbols-outlined text-[15px] text-outline">lan</span>
            <span>
              {listenHost}:{profile.port}
            </span>
          </div>
          <span className="truncate font-mono-sm text-mono-sm text-on-surface-variant">
            用户: {profile.username}
          </span>
        </div>

        {/* Exit Gate Policy + Last Preflight Result */}
        <div className="space-y-1.5 rounded-lg border border-outline-variant/60 bg-surface p-2.5">
          <div className="flex flex-wrap items-center justify-between gap-1.5">
            <span className="inline-flex items-center gap-1 font-label-md text-label-md text-on-surface">
              <span className="material-symbols-outlined text-[14px] text-on-surface-variant">
                shield_lock
              </span>
              出口门禁
            </span>
            {ep.enabled ? (
              <span className="rounded bg-secondary-container/30 px-1.5 py-0.5 font-label-sm text-label-sm text-secondary">
                Fail-Closed 开启
              </span>
            ) : (
              <span className="rounded bg-surface-container px-1.5 py-0.5 font-label-sm text-label-sm text-outline">
                门禁关闭
              </span>
            )}
          </div>

          <div className="flex flex-wrap gap-1.5 font-label-sm text-label-sm text-on-surface-variant">
            {ep.allowed_countries && ep.allowed_countries.length > 0 ? (
              <span className="rounded border border-outline-variant bg-surface-container-lowest px-1.5 py-0.5 font-mono-sm text-mono-sm">
                国家: {ep.allowed_countries.join(", ")}
              </span>
            ) : (
              <span className="rounded border border-outline-variant bg-surface-container-lowest px-1.5 py-0.5">
                国家: 不限
              </span>
            )}
            {ep.bound_ipv4 && (
              <span className="rounded border border-outline-variant bg-surface-container-lowest px-1.5 py-0.5 font-mono-sm text-mono-sm">
                IP: {ep.bound_ipv4}
              </span>
            )}
            {ep.max_latency_ms && ep.max_latency_ms > 0 ? (
              <span className="rounded border border-outline-variant bg-surface-container-lowest px-1.5 py-0.5 font-mono-sm text-mono-sm">
                ≤ {ep.max_latency_ms}ms
              </span>
            ) : null}
            <span className="rounded border border-outline-variant bg-surface-container-lowest px-1.5 py-0.5 font-mono-sm text-mono-sm">
              超时 {ep.timeout_sec || 10}s
            </span>
          </div>

          {/* Last Preflight / Gate Result Badge */}
          {gate ? (
            <div
              className={[
                "mt-1 rounded-md border px-2 py-1.5 font-label-sm text-label-sm",
                gate.allowed
                  ? "border-secondary/30 bg-secondary-container/25 text-secondary"
                  : "border-danger/40 bg-danger/10 text-danger",
              ].join(" ")}
            >
              <div className="flex flex-wrap items-center justify-between gap-1.5">
                <span className="inline-flex items-center gap-1 font-medium">
                  <span className="material-symbols-outlined text-[14px]">
                    {gate.allowed ? "check_circle" : "block"}
                  </span>
                  {gate.allowed ? "预检放行" : "门禁拦截"}
                </span>
                {gate.checked_at && (
                  <span className="font-mono-sm text-mono-sm opacity-80">
                    {formatShortTime(gate.checked_at)}
                  </span>
                )}
              </div>
              {(gate.probe.egress_ip || gate.probe.country || gate.probe.latency_ms) && (
                <p className="mt-0.5 font-mono-sm text-mono-sm">
                  {gate.probe.egress_ip || "—"}
                  {gate.probe.country ? ` · ${gate.probe.country}` : ""}
                  {gate.probe.latency_ms ? ` · ${gate.probe.latency_ms}ms` : ""}
                </p>
              )}
              {!gate.allowed && (gate.reason || gate.probe.error) && (
                <p className="mt-0.5 break-words opacity-95">
                  {gate.reason || gate.probe.error}
                </p>
              )}
            </div>
          ) : (
            <p className="font-label-sm text-label-sm text-outline">尚未执行出口预检</p>
          )}
        </div>

        {/* Fingerprint Summary */}
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 font-label-sm text-label-sm text-on-surface-variant">
          <span className="inline-flex items-center gap-1 text-outline">
            <span className="material-symbols-outlined text-[14px]">fingerprint</span>
            指纹:
          </span>
          <span className="font-mono-sm text-mono-sm">{fp.lang || "en-US"}</span>
          <span className="text-outline">·</span>
          <span className="font-mono-sm text-mono-sm">
            {fp.window_width || 1366}×{fp.window_height || 860}
          </span>
          {fp.timezone && (
            <>
              <span className="text-outline">·</span>
              <span className="font-mono-sm text-mono-sm">{fp.timezone}</span>
            </>
          )}
          {fp.user_agent && (
            <>
              <span className="text-outline">·</span>
              <span>自定义 UA</span>
            </>
          )}
        </div>

        {/* Runtime Last Error */}
        {!running && profile.runtime?.last_error && (
          <p className="rounded-md border border-danger/30 bg-danger/10 px-2 py-1 font-label-sm text-label-sm text-danger">
            上次运行异常：{profile.runtime.last_error}
          </p>
        )}
      </div>

      {/* Action Buttons */}
      <div className="mt-auto flex flex-wrap items-center gap-1.5 border-t border-outline-variant/60 pt-3">
        {circuitBroken && (
          <button
            type="button"
            disabled={busy}
            onClick={onConfirmAnchor}
            className="inline-flex items-center gap-1 rounded-lg border border-secondary/40 bg-secondary-container/35 px-2.5 py-1 font-label-md text-label-md text-secondary transition-colors hover:bg-secondary-container/55 disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[15px]">verified_user</span>
            <span>{busyAction === "confirmAnchor" ? "解除中…" : "确认出口锚点"}</span>
          </button>
        )}
        {running ? (
          <button
            type="button"
            disabled={busy}
            onClick={onStop}
            className="inline-flex items-center gap-1 rounded-lg border border-danger/40 bg-danger/10 px-2.5 py-1 font-label-md text-label-md text-danger transition-colors hover:bg-danger/20 disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[15px]">stop_circle</span>
            <span>{busyAction === "stop" ? "停止中…" : "停止"}</span>
          </button>
        ) : (
          <button
            type="button"
            disabled={busy || circuitBroken}
            title={
              circuitBroken
                ? "出口熔断中：请先确认出口锚点解除熔断后再启动"
                : undefined
            }
            onClick={onLaunch}
            className="inline-flex items-center gap-1 rounded-lg bg-primary-container px-2.5 py-1 font-label-md text-label-md text-on-primary transition-colors hover:bg-primary disabled:opacity-50"
          >
            <span className="material-symbols-outlined text-[15px]">play_arrow</span>
            <span>{busyAction === "launch" ? "启动中…" : "启动"}</span>
          </button>
        )}

        <button
          type="button"
          disabled={busy}
          onClick={onPreflight}
          className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface transition-colors hover:bg-surface-container disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[15px]">fact_check</span>
          <span>{busyAction === "preflight" ? "预检中…" : "预检"}</span>
        </button>

        <button
          type="button"
          disabled={busy}
          onClick={onCopyProxyURL}
          className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface transition-colors hover:bg-surface-container disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[15px]">
            {copied ? "check" : "content_copy"}
          </span>
          <span>{copied ? "已复制" : busyAction === "copy" ? "获取中…" : "复制代理地址"}</span>
        </button>

        <button
          type="button"
          disabled={busy}
          onClick={onAudit}
          className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container hover:text-on-surface disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[15px]">policy</span>
          <span>审计</span>
        </button>

        <button
          type="button"
          disabled={busy}
          onClick={onEdit}
          className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container hover:text-on-surface disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[15px]">edit</span>
          <span>编辑</span>
        </button>

        <button
          type="button"
          disabled={busy || running}
          title={running ? "请先停止运行中的浏览器，再重置用户数据目录" : "清空该环境的浏览器 Cookie 与缓存"}
          onClick={onReset}
          className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container hover:text-on-surface disabled:opacity-40"
        >
          <span className="material-symbols-outlined text-[15px]">restart_alt</span>
          <span>重置数据</span>
        </button>

        <button
          type="button"
          disabled={busy}
          onClick={onDelete}
          className="inline-flex items-center gap-1 rounded-lg border border-danger/30 bg-surface-container-lowest px-2 py-1 font-label-md text-label-md text-danger transition-colors hover:bg-danger/10 disabled:opacity-50"
        >
          <span className="material-symbols-outlined text-[15px]">delete</span>
          <span>删除</span>
        </button>
      </div>
    </article>
  );
}

