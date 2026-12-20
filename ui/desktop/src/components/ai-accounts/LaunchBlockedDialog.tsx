import type { AIAccountLaunchStep } from "../../api";

function stepTone(status: string): string {
  if (status === "ok") return "text-secondary";
  if (status === "blocked") return "text-danger";
  return "text-outline";
}

function stepMark(status: string): string {
  if (status === "ok") return "check_circle";
  if (status === "blocked") return "cancel";
  return "radio_button_unchecked";
}

export function LaunchBlockedDialog({
  title,
  subtitle,
  steps,
  reason,
  onClose,
  onCheckEnv,
}: {
  title: string;
  subtitle: string;
  steps: AIAccountLaunchStep[];
  reason: string;
  onClose: () => void;
  onCheckEnv: () => void;
}) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4" role="dialog" aria-modal="true">
      <div className="w-full max-w-lg rounded-xl border border-outline-variant bg-surface-container-lowest shadow-lg">
        <div className="flex items-start justify-between gap-3 border-b border-outline-variant px-5 py-4">
          <div>
            <h3 className="font-title-lg text-title-lg text-on-surface">{title}</h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">{subtitle}</p>
          </div>
          <button type="button" aria-label="关闭拦截结果" onClick={onClose} className="rounded-lg p-1 text-on-surface-variant">
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <ol className="space-y-2 px-5 py-4">
          {steps.map((step) => (
            <li key={step.id} className="flex items-start justify-between gap-3">
              <div className="flex items-start gap-2">
                <span className={`material-symbols-outlined text-[18px] ${stepTone(step.status)}`}>{stepMark(step.status)}</span>
                <span className="font-body-sm text-body-sm text-on-surface">{step.label}</span>
              </div>
              <span className={`max-w-[14rem] text-right font-label-sm text-label-sm ${stepTone(step.status)}`}>
                {step.detail || (step.status === "ok" ? "通过" : step.status === "blocked" ? "未通过" : "尚未执行")}
              </span>
            </li>
          ))}
        </ol>
        <div className="mx-5 mb-4 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">
          {reason || "启动已阻止。系统不会自动重连，也不会回退直连。"}
        </div>
        <div className="flex justify-end gap-2 border-t border-outline-variant px-5 py-3">
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md"
          >
            关闭
          </button>
          <button
            type="button"
            onClick={onCheckEnv}
            className="rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary"
          >
            检查运行环境
          </button>
        </div>
      </div>
    </div>
  );
}

export function stepsFromErrorData(data: Record<string, unknown> | undefined): AIAccountLaunchStep[] {
  const raw = data?.steps;
  if (!Array.isArray(raw)) return [];
  return raw.filter((item): item is AIAccountLaunchStep => {
    return !!item && typeof item === "object" && typeof (item as AIAccountLaunchStep).id === "string";
  });
}

export function fallbackLaunchSteps(reason: string): AIAccountLaunchStep[] {
  return [
    { id: "browser", label: "浏览器", status: "skipped", detail: "尚未确认" },
    { id: "core", label: "代理核心", status: "skipped", detail: "尚未确认" },
    { id: "chain", label: "绑定链路", status: "skipped", detail: "尚未确认" },
    { id: "exit", label: "出口校验", status: "blocked", detail: reason || "未通过" },
    { id: "process", label: "浏览器进程", status: "skipped", detail: "尚未启动" },
  ];
}
