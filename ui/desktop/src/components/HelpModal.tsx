import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../api";

const STEPS = [
  {
    id: "core",
    title: "1. 安装 core",
    body: "首次使用在概览启动 Mihomo 子进程，确认控制器存活与 mixed 端口。",
  },
  {
    id: "sources",
    title: "2. 加订阅",
    body: "在来源页添加订阅 URL 或粘贴住宅 socks5h URI；自动刷新可选。",
    href: "/sources",
  },
  {
    id: "chain",
    title: "3. 建链 / 住宅槽",
    body: "住宅三槽写入本地 store（P5.1 mock）；链路页激活命名链，dialer-proxy 将跟随跳板。",
    href: "/residential",
  },
  {
    id: "mixed",
    title: "4. 开 mixed",
    body: "在概览复制 mixed 代理 URL，写入浏览器或系统代理（Linux 需手动）。",
    href: "/overview",
  },
  {
    id: "verify",
    title: "5. 验证",
    body: "运行下方检查清单或诊断页症状预设，确认出口与 DNS 偏好。",
    href: "/diagnostics",
  },
];

type CheckState = "idle" | "busy" | "ok" | "fail";

export function HelpModal({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const [tab, setTab] = useState(0);
  const [coreCheck, setCoreCheck] = useState<CheckState>("idle");
  const [egressCheck, setEgressCheck] = useState<CheckState>("idle");
  const [checkDetail, setCheckDetail] = useState("");

  const runChecks = useCallback(async () => {
    setCoreCheck("busy");
    setEgressCheck("idle");
    setCheckDetail("");
    try {
      const s = await api.status();
      setCoreCheck(s.core.controller_alive ? "ok" : "fail");
      if (!s.core.controller_alive) {
        setCheckDetail(s.core.message || "核心未运行");
        return;
      }
      setEgressCheck("busy");
      const r = await api.check("https://api.ipify.org?format=json");
      if (r.egress_ip || (typeof r.delay_ms === "number" && r.delay_ms > 0)) {
        setEgressCheck("ok");
        setCheckDetail(r.egress_ip ? `出口 IP：${r.egress_ip}` : "连通正常");
      } else {
        setEgressCheck("fail");
        setCheckDetail(r.error ?? r.fetch_error ?? "检测失败");
      }
    } catch (e) {
      setCoreCheck("fail");
      setCheckDetail(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  const step = STEPS[tab];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-primary/40 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="help-modal-title"
      onClick={onClose}
    >
      <div
        className="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-outline-variant bg-surface shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-4 border-b border-outline-variant px-5 py-4">
          <div>
            <h2 id="help-modal-title" className="font-headline-sm text-headline-sm">
              小白向导
            </h2>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              按 <kbd className="rounded border border-outline-variant px-1 font-mono-sm">?</kbd>{" "}
              随时打开 · 不含订阅密钥
            </p>
          </div>
          <button
            type="button"
            className="rounded-lg p-1.5 text-on-surface-variant hover:bg-surface-container"
            aria-label="关闭"
            onClick={onClose}
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>

        <div className="flex flex-wrap gap-1 border-b border-outline-variant px-5 py-2">
          {STEPS.map((s, i) => (
            <button
              key={s.id}
              type="button"
              className={[
                "rounded-lg px-2.5 py-1 font-label-md text-label-md",
                tab === i
                  ? "bg-secondary-container font-medium text-secondary"
                  : "text-on-surface-variant hover:bg-surface-container",
              ].join(" ")}
              onClick={() => setTab(i)}
            >
              {i + 1}
            </button>
          ))}
        </div>

        <div className="space-y-3 px-5 py-4">
          <h3 className="font-body-md text-body-md font-medium">{step.title}</h3>
          <p className="font-body-sm text-body-sm text-on-surface-variant">{step.body}</p>
          {step.href && (
            <Link
              to={step.href}
              className="inline-flex items-center gap-1 font-label-md text-label-md text-secondary underline"
              onClick={onClose}
            >
              前往页面
              <span className="material-symbols-outlined text-[14px]">arrow_forward</span>
            </Link>
          )}
        </div>

        <div className="border-t border-outline-variant px-5 py-4">
          <h3 className="mb-2 font-body-md text-body-md font-medium">检查清单</h3>
          <ul className="mb-3 space-y-1.5 font-body-sm text-body-sm">
            <li className="flex items-center gap-2">
              <CheckIcon state={coreCheck} />
              核心控制器存活（/api/status）
            </li>
            <li className="flex items-center gap-2">
              <CheckIcon state={egressCheck} />
              经 mixed 出口探测（POST /api/check）
            </li>
          </ul>
          {checkDetail && (
            <p className="mb-3 font-body-sm text-body-sm text-on-surface-variant">{checkDetail}</p>
          )}
          <button
            type="button"
            disabled={coreCheck === "busy" || egressCheck === "busy"}
            className="rounded-lg bg-secondary px-3.5 py-1.5 font-label-md text-label-md text-on-secondary hover:opacity-90 disabled:opacity-40"
            onClick={() => void runChecks()}
          >
            运行检查
          </button>
        </div>
      </div>
    </div>
  );
}

function CheckIcon({ state }: { state: CheckState }) {
  if (state === "ok") {
    return <span className="material-symbols-outlined text-[18px] text-accent">check_circle</span>;
  }
  if (state === "fail") {
    return <span className="material-symbols-outlined text-[18px] text-danger">cancel</span>;
  }
  if (state === "busy") {
    return <span className="material-symbols-outlined animate-pulse text-[18px] text-outline">progress_activity</span>;
  }
  return <span className="material-symbols-outlined text-[18px] text-outline">radio_button_unchecked</span>;
}

/** Global ? shortcut — mount once in AppShell. */
export function useHelpHotkey(onOpen: () => void) {
  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key !== "?" && ev.key !== "？") return;
      const t = ev.target;
      if (t instanceof HTMLElement) {
        const tag = t.tagName;
        if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || t.isContentEditable) return;
      }
      ev.preventDefault();
      onOpen();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onOpen]);
}