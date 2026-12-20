export type StatusTone = "ok" | "warn" | "busy" | "fail" | "idle" | "current";

const TONE: Record<StatusTone, string> = {
  ok: "pc-chip pc-chip-ok",
  current: "pc-chip pc-chip-current",
  warn: "pc-chip pc-chip-warn",
  busy: "pc-chip pc-chip-busy",
  fail: "pc-chip pc-chip-fail",
  idle: "pc-chip pc-chip-idle",
};

const DOT: Record<StatusTone, string> = {
  ok: "bg-secondary",
  current: "bg-secondary",
  warn: "bg-warning",
  busy: "bg-outline",
  fail: "bg-danger",
  idle: "bg-outline",
};

export function StatusBadge({
  tone,
  label,
}: {
  tone: StatusTone;
  label: string;
}) {
  return (
    <span className={TONE[tone]}>
      <span className={`h-1.5 w-1.5 rounded-full ${DOT[tone]}`} />
      {label}
    </span>
  );
}

export function ProgressBar({
  value,
  max,
  label,
}: {
  value: number;
  max: number;
  label?: string;
}) {
  const pct = max > 0 ? Math.min(100, Math.round((value / max) * 100)) : 0;
  return (
    <div className="mb-4">
      {label ? (
        <p className="mb-1.5 font-body-sm text-body-sm text-on-surface-variant">
          {label} {value}/{max}
        </p>
      ) : null}
      <div className="h-1.5 overflow-hidden rounded-full bg-surface-container-high">
        <div
          className="h-full rounded-full bg-secondary transition-[width] duration-200"
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

/** Map a latency label to the five-state delay language. */
export function delayTone(latency?: string, testing?: boolean): { tone: StatusTone; label: string } {
  if (testing) return { tone: "busy", label: "测试中" };
  if (!latency || latency === "未测速" || latency === "未测") return { tone: "idle", label: "未测" };
  const lower = latency.toLowerCase();
  if (
    lower.includes("超时") ||
    lower.includes("失败") ||
    lower.includes("timeout") ||
    lower.includes("error") ||
    lower.includes("fail")
  ) {
    return { tone: "fail", label: "超时" };
  }
  return { tone: "ok", label: latency };
}
