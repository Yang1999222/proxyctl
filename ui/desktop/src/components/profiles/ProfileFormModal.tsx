import { type FormEvent, useEffect } from "react";
import { Link } from "react-router-dom";
import type { BrowserProfileView, ChainView } from "../../api";
import type { ProfileFormState } from "./types";
export function ProfileFormModal({
  open,
  editing,
  form,
  chains,
  error,
  saving,
  onChange,
  onSubmit,
  onClose,
}: {
  open: boolean;
  editing: BrowserProfileView | null;
  form: ProfileFormState;
  chains: ChainView[];
  error: string;
  saving: boolean;
  onChange: (next: ProfileFormState) => void;
  onSubmit: (e: FormEvent) => void;
  onClose: () => void;
}) {
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  function patch(partial: Partial<ProfileFormState>) {
    onChange({ ...form, ...partial });
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="profile-modal-title"
      onClick={onClose}
    >
      <div
        className="flex max-h-[88vh] w-full max-w-xl flex-col rounded-xl border border-outline-variant bg-surface-container-lowest shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant px-5 py-4">
          <div>
            <h3 id="profile-modal-title" className="font-title-lg text-title-lg text-on-surface">
              {editing ? `编辑环境 · ${editing.name}` : "新建隔离浏览器环境"}
            </h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
              凭证与本地监听仅绑定 127.0.0.1；浏览器代理密码通过临时本地桥接注入，不落盘命令行参数。
            </p>
          </div>
          <button
            type="button"
            aria-label="关闭弹窗"
            onClick={onClose}
            className="rounded-lg p-1 text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-on-surface"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>

        <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
          <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
            {error && (
              <p className="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">
                {error}
              </p>
            )}

            {/* Section 1: Basic & Chain Binding */}
            <fieldset className="space-y-3">
              <legend className="font-label-md text-label-md font-semibold text-on-surface">
                基本信息与链路绑定
              </legend>

              <label className="block font-label-md text-label-md text-on-surface-variant">
                环境预设
                <select
                  value={form.preset}
                  disabled={!!editing}
                  onChange={(e) => {
                    const preset = e.target.value === "ai" ? "ai" : "";
                    patch({
                      preset,
                      require_supported_area: preset === "ai",
                      exit_enabled: preset === "ai" ? true : form.exit_enabled,
                    });
                  }}
                  className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface disabled:opacity-60"
                >
                  <option value="">通用</option>
                  <option value="ai">AI（Claude 等，默认校验支持地区）</option>
                </select>
                {editing && (
                  <span className="mt-0.5 block font-label-sm text-label-sm text-outline">
                    预设仅在创建时指定，之后不可更改。
                  </span>
                )}
              </label>

              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  环境名称 *
                  <input
                    required
                    maxLength={100}
                    placeholder="例如：美区主账号-01"
                    value={form.name}
                    onChange={(e) => patch({ name: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  绑定命名链路
                  <select
                    value={form.chain_id}
                    onChange={(e) => patch({ chain_id: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface"
                  >
                    <option value="">不绑定（编译为 REJECT）</option>
                    {chains.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name}
                        {c.active ? "（当前全局活跃）" : ""}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              {chains.length === 0 && (
                <p className="font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
                  当前还没有命名链路，未绑定链路的环境将自动阻断（REJECT）。可先前往{" "}
                  <Link to="/routes" onClick={onClose} className="underline">
                    链路页
                  </Link>{" "}
                  创建。
                </p>
              )}

              <label className="block font-label-md text-label-md text-on-surface-variant">
                备注（可选）
                <input
                  maxLength={500}
                  placeholder="账号用途、绑定平台或到期提醒"
                  value={form.notes}
                  onChange={(e) => patch({ notes: e.target.value })}
                  className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface"
                />
              </label>

              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  浏览器内核
                  <select
                    value={form.browser}
                    onChange={(e) => patch({ browser: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface"
                  >
                    <option value="auto">自动检测（Chrome / Edge）</option>
                    <option value="chrome">Google Chrome</option>
                    <option value="edge">Microsoft Edge</option>
                  </select>
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  本地监听端口（可选）
                  <input
                    type="number"
                    min={1024}
                    max={65535}
                    placeholder="留空自动分配（1024–65535）"
                    value={form.port}
                    onChange={(e) => patch({ port: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>
              </div>
            </fieldset>

            {/* Section 2: Fail-Closed Exit Gate */}
            <fieldset className="space-y-3 border-t border-outline-variant/60 pt-4">
              <legend className="font-label-md text-label-md font-semibold text-on-surface">
                出口门禁（Fail-Closed）
              </legend>

              <label className="flex cursor-pointer items-start gap-2.5 rounded-lg border border-outline-variant bg-surface-container-low p-3">
                <input
                  type="checkbox"
                  checked={form.exit_enabled}
                  onChange={(e) => patch({ exit_enabled: e.target.checked })}
                  className="mt-0.5 h-4 w-4 rounded border-outline-variant text-primary-container"
                />
                <span className="block">
                  <span className="block font-body-sm text-body-sm font-medium text-on-surface">
                    启动前强制校验真实出口 IP / 国家（默认开启）
                  </span>
                  <span className="mt-0.5 block font-label-sm text-label-sm text-on-surface-variant">
                    若探活失败、核心未运行、国家不匹配、固定 IP 变化或超过延迟上限，将直接拒绝启动浏览器（HTTP 403）。
                  </span>
                </span>
              </label>

              <label className="flex cursor-pointer items-start gap-2.5 rounded-lg border border-outline-variant bg-surface-container-low p-3">
                <input
                  type="checkbox"
                  checked={form.require_supported_area}
                  onChange={(e) => patch({ require_supported_area: e.target.checked })}
                  className="mt-0.5 h-4 w-4 rounded border-outline-variant text-primary-container"
                />
                <span className="block">
                  <span className="block font-body-sm text-body-sm font-medium text-on-surface">
                    仅允许 Anthropic 支持地区出口{form.preset === "ai" ? "（AI 预设默认开启）" : ""}
                  </span>
                  <span className="mt-0.5 block font-label-sm text-label-sm text-on-surface-variant">
                    出口国家/地区不在支持清单、或无法判定国家时拒绝启动；运行中由出口守卫持续校验。
                  </span>
                </span>
              </label>

              {form.preset === "ai" && !form.require_supported_area && (
                <p className="font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
                  已关闭支持地区校验：出口位于不支持地区时浏览器仍会启动，可能导致 AI 账号被限制。
                </p>
              )}
              {form.require_supported_area && !form.exit_enabled && (
                <p className="font-label-sm text-label-sm text-amber-700 dark:text-amber-300">
                  支持地区校验依赖出口门禁，请同时开启上方的强制校验。
                </p>
              )}

              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  允许出口国家（ISO-2，逗号分隔）
                  <input
                    placeholder="例如：US, JP"
                    value={form.allowed_countries}
                    onChange={(e) => patch({ allowed_countries: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm uppercase text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  绑定固定 IPv4（可选）
                  <input
                    placeholder="例如：203.0.113.10"
                    value={form.bound_ipv4}
                    onChange={(e) => patch({ bound_ipv4: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  最大允许延迟 ms（可选）
                  <input
                    type="number"
                    min={0}
                    placeholder="留空不限制"
                    value={form.max_latency_ms}
                    onChange={(e) => patch({ max_latency_ms: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  探活超时秒数（3–30s）
                  <input
                    type="number"
                    min={3}
                    max={30}
                    value={form.timeout_sec}
                    onChange={(e) => patch({ timeout_sec: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>
              </div>
            </fieldset>

            {/* Section 3: Fingerprint */}
            <fieldset className="space-y-3 border-t border-outline-variant/60 pt-4">
              <legend className="font-label-md text-label-md font-semibold text-on-surface">
                浏览器指纹与窗口参数
              </legend>

              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  界面语言（--lang）
                  <input
                    placeholder="en-US"
                    value={form.lang}
                    onChange={(e) => patch({ lang: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  时区 IANA（TZ，可选）
                  <input
                    placeholder="例如：America/New_York"
                    value={form.timezone}
                    onChange={(e) => patch({ timezone: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  窗口宽度（640–3840）
                  <input
                    type="number"
                    min={640}
                    max={3840}
                    value={form.window_width}
                    onChange={(e) => patch({ window_width: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>

                <label className="block font-label-md text-label-md text-on-surface-variant">
                  窗口高度（480–2160）
                  <input
                    type="number"
                    min={480}
                    max={2160}
                    value={form.window_height}
                    onChange={(e) => patch({ window_height: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                  />
                </label>
              </div>

              <label className="block font-label-md text-label-md text-on-surface-variant">
                自定义 User-Agent（可选，≤ 512 字节）
                <input
                  maxLength={512}
                  placeholder="留空使用浏览器默认 User-Agent"
                  value={form.user_agent}
                  onChange={(e) => patch({ user_agent: e.target.value })}
                  className="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2.5 py-1.5 font-mono-sm text-mono-sm text-on-surface"
                />
              </label>
            </fieldset>
          </div>

          <div className="flex items-center justify-end gap-2 border-t border-outline-variant px-5 py-3.5">
            <button
              type="button"
              disabled={saving}
              onClick={onClose}
              className="rounded-lg border border-outline-variant px-3.5 py-1.5 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container disabled:opacity-50"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={saving}
              className="rounded-lg bg-primary-container px-4 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
            >
              {saving ? "保存中…" : editing ? "保存修改" : "创建环境"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

