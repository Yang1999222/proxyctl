export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return "—";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KiB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MiB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GiB`;
}

/** Parse mihomo controller version (plain or JSON from -v / API). */
export function formatCoreVersion(raw: string | undefined): string {
  if (!raw?.trim()) return "";
  const t = raw.trim();
  if (t.startsWith("{")) {
    try {
      const o = JSON.parse(t) as { version?: string; meta?: boolean };
      if (o.version) return o.meta ? `mihomo ${o.version} (meta)` : o.version;
    } catch {
      /* fall through */
    }
  }
  return t;
}

/** Format last-applied RFC3339 time for the routes page. */
export function formatAppliedAt(iso?: string): string {
  if (!iso?.trim()) return "尚未应用";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "尚未应用";
  const pad = (n: number) => String(n).padStart(2, "0");
  const clock = `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  const now = new Date();
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();
  if (sameDay) return `今天 ${clock}`;
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${clock}`;
}

/** Human-readable latency from check / node-delay API payloads. */
export function formatDelayLabel(
  payload: { delay_ms?: number; delay_body?: string } | null | undefined,
): string {
  if (!payload) return "未测速";
  if (typeof payload.delay_ms === "number" && payload.delay_ms > 0) {
    return `${payload.delay_ms} ms`;
  }
  const raw = payload.delay_body?.trim();
  if (!raw) return "未测速";
  if (raw.startsWith("{")) {
    try {
      const o = JSON.parse(raw) as { delay?: number };
      if (typeof o.delay === "number" && o.delay > 0) return `${o.delay} ms`;
    } catch {
      /* fall through */
    }
  }
  return raw.length > 24 ? `${raw.slice(0, 24)}…` : raw;
}