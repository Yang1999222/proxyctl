import { type FormEvent, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import type { BrowserProfileView } from "../../api";
import { launchLabel, platformLabel, type AccountForm } from "./labels";

const STEPS = ["平台", "资料", "绑定环境", "启动方式"] as const;

const PLATFORMS = [
  ["claude", "Claude"],
  ["chatgpt", "ChatGPT"],
  ["gemini", "Gemini"],
  ["cursor", "Cursor"],
  ["other", "其他"],
] as const;

export function AddAccountWizard({
  open,
  editingName,
  form,
  profiles,
  formErr,
  saving,
  onChange,
  onClose,
  onSubmit,
}: {
  open: boolean;
  editingName: string | null;
  form: AccountForm;
  profiles: BrowserProfileView[];
  formErr: string;
  saving: boolean;
  onChange: (next: AccountForm) => void;
  onClose: () => void;
  onSubmit: (e: FormEvent) => void;
}) {
  const [step, setStep] = useState(0);
  useEffect(() => {
    if (open) setStep(0);
  }, [open, editingName]);
  if (!open) return null;

  const last = step === STEPS.length - 1;

  function goNext() {
    if (step === 1 && !form.name.trim()) return;
    setStep((s) => Math.min(s + 1, STEPS.length - 1));
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="ai-account-modal-title"
      onClick={() => !saving && onClose()}
    >
      <div
        className="flex max-h-[88vh] w-full max-w-lg flex-col rounded-xl border border-outline-variant bg-surface-container-lowest shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant px-5 py-4">
          <div>
            <h3 id="ai-account-modal-title" className="font-title-lg text-title-lg text-on-surface">
              {editingName ? `编辑账号 · ${editingName}` : "添加账号"}
            </h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
              分步选择平台、资料、绑定环境和启动方式。请勿输入密码、令牌或邮箱。
            </p>
          </div>
          <button
            type="button"
            aria-label="关闭弹窗"
            onClick={() => !saving && onClose()}
            className="rounded-lg p-1 text-on-surface-variant hover:bg-surface-container-low"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <ol className="flex gap-2 border-b border-outline-variant px-5 py-3">
          {STEPS.map((label, idx) => (
            <li
              key={label}
              className={[
                "flex-1 rounded-lg px-2 py-1 text-center font-label-sm text-label-sm",
                idx === step
                  ? "bg-primary-container text-on-primary"
                  : idx < step
                    ? "bg-secondary-container/40 text-secondary"
                    : "bg-surface-container-low text-on-surface-variant",
              ].join(" ")}
            >
              {idx + 1}. {label}
            </li>
          ))}
        </ol>
        <form
          onSubmit={(e) => {
            if (!last) {
              e.preventDefault();
              goNext();
              return;
            }
            onSubmit(e);
          }}
          className="flex min-h-0 flex-1 flex-col"
        >
          <div className="flex-1 space-y-3 overflow-y-auto px-5 py-4">
            {formErr ? (
              <p className="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">
                {formErr}
              </p>
            ) : null}

            {step === 0 ? (
              <fieldset className="space-y-2">
                <legend className="font-label-md text-label-md text-on-surface-variant">选择平台</legend>
                <div className="grid grid-cols-2 gap-2">
                  {PLATFORMS.map(([value, label]) => (
                    <button
                      key={value}
                      type="button"
                      onClick={() => onChange({ ...form, platform: value })}
                      className={[
                        "rounded-lg border px-3 py-2 text-left font-body-sm text-body-sm",
                        form.platform === value
                          ? "border-primary bg-primary-container/15 text-on-surface"
                          : "border-outline-variant hover:bg-surface-container",
                      ].join(" ")}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </fieldset>
            ) : null}

            {step === 1 ? (
              <>
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  账号名称
                  <input
                    value={form.name}
                    onChange={(e) => onChange({ ...form, name: e.target.value })}
                    autoComplete="off"
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-body-sm text-body-sm text-on-surface"
                  />
                </label>
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  订阅套餐（选填）
                  <input
                    value={form.plan}
                    onChange={(e) => onChange({ ...form, plan: e.target.value })}
                    autoComplete="off"
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-body-sm text-body-sm text-on-surface"
                  />
                </label>
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  备注（选填）
                  <textarea
                    value={form.notes}
                    onChange={(e) => onChange({ ...form, notes: e.target.value })}
                    rows={3}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-body-sm text-body-sm text-on-surface"
                  />
                </label>
                <p className="font-label-sm text-label-sm text-outline">
                  这里只保存本地识别名称。登录请在官方客户端或独立浏览器内完成。
                </p>
              </>
            ) : null}

            {step === 2 ? (
              <>
                <label className="block font-label-md text-label-md text-on-surface-variant">
                  绑定环境
                  <select
                    value={form.profile_id}
                    onChange={(e) => onChange({ ...form, profile_id: e.target.value })}
                    className="mt-1 w-full rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-body-sm text-body-sm"
                  >
                    <option value="">稍后绑定</option>
                    {profiles.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                        {p.chain_name ? ` · ${p.chain_name}` : ""}
                      </option>
                    ))}
                  </select>
                </label>
                {profiles.length === 0 ? (
                  <p className="font-label-sm text-label-sm text-outline">
                    还没有隔离环境。可先保存账号，再到{" "}
                    <Link to="/profiles" className="underline">
                      环境
                    </Link>{" "}
                    页创建后回来绑定。
                  </p>
                ) : (
                  <p className="font-label-sm text-label-sm text-outline">
                    启动时会走该环境绑定的链路做网络与出口预检，失败不会改用直连。
                  </p>
                )}
              </>
            ) : null}

            {step === 3 ? (
              <>
                <fieldset className="space-y-2">
                  <legend className="font-label-md text-label-md text-on-surface-variant">启动方式</legend>
                  {(
                    [
                      ["browser", "独立浏览器", "可用。启动前自动做网络与出口预检。"],
                      ["claude_desktop", "Claude Desktop", "待验证。保存后仍拒绝按账号启动。"],
                      ["claude_code", "Claude Code", "待适配。保存后仍拒绝按账号启动。"],
                    ] as const
                  ).map(([value, label, hint]) => (
                    <button
                      key={value}
                      type="button"
                      onClick={() => onChange({ ...form, launch_method: value })}
                      className={[
                        "w-full rounded-lg border px-3 py-2 text-left",
                        form.launch_method === value
                          ? "border-primary bg-primary-container/15"
                          : "border-outline-variant hover:bg-surface-container",
                      ].join(" ")}
                    >
                      <div className="font-body-sm text-body-sm text-on-surface">{label}</div>
                      <div className="font-label-sm text-label-sm text-outline">{hint}</div>
                    </button>
                  ))}
                </fieldset>
                <div className="rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2 font-label-sm text-label-sm text-on-surface-variant">
                  {platformLabel(form.platform)}
                  {form.plan ? ` · ${form.plan}` : ""} · {form.name || "未命名"} ·{" "}
                  {profiles.find((p) => p.id === form.profile_id)?.name || "未绑定"} · {launchLabel(form.launch_method)}
                </div>
              </>
            ) : null}
          </div>
          <div className="flex justify-between gap-2 border-t border-outline-variant px-5 py-3">
            <button
              type="button"
              disabled={saving}
              onClick={() => (step === 0 ? onClose() : setStep((s) => s - 1))}
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md"
            >
              {step === 0 ? "取消" : "上一步"}
            </button>
            {last ? (
              <button
                type="submit"
                disabled={saving || !form.name.trim()}
                className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary disabled:opacity-50"
              >
                {saving ? "保存中…" : "保存"}
              </button>
            ) : (
              <button
                type="submit"
                disabled={step === 1 && !form.name.trim()}
                className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary disabled:opacity-50"
              >
                下一步
              </button>
            )}
          </div>
        </form>
      </div>
    </div>
  );
}
