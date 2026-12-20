import type { ConnectionRow } from "../api";

const IPV4 = /^(?:\d{1,3}\.){3}\d{1,3}$/;

export function looksLikeIP(raw: string): boolean {
  const t = raw.trim().replace(/^\[|\]$/g, "");
  if (!t) return false;
  if (IPV4.test(t)) return true;
  return t.includes(":") && /^[0-9a-fA-F:.]+$/.test(t);
}

/** Mask a host when it is a full IP. Hostnames stay unchanged. */
export function maskHostIfIP(raw: string): string {
  const t = raw.trim();
  if (!t || !looksLikeIP(t)) return t;
  const bare = t.replace(/^\[|\]$/g, "");
  if (bare.includes(":")) {
    const parts = bare.split(":");
    return `${parts.slice(0, 3).join(":")}::/48`;
  }
  const oct = bare.split(".");
  if (oct.length !== 4) return "[redacted-ip]";
  return `${oct[0]}.${oct[1]}.${oct[2]}.0/24`;
}

export function connectionDestination(c: ConnectionRow): string {
  const host = maskHostIfIP(c.metadata?.host?.trim() || "");
  const port = c.metadata?.destinationPort?.trim();
  if (!host) return "—";
  return port ? `${host}:${port}` : host;
}

export function connectionTransport(c: ConnectionRow): string {
  const net = (c.metadata?.network || c.metadata?.type || "").trim();
  return net ? net.toUpperCase() : "—";
}

export function connectionRuleLabel(c: ConnectionRow): string {
  const rule = (c.rule ?? "").trim();
  const payload = (c.rulePayload ?? "").trim();
  if (rule && payload) return `${rule}:${payload}`.toLowerCase();
  if (rule) return rule.toLowerCase();
  if (payload) return payload.toLowerCase();
  return "";
}

export function connectionExitLabel(c: ConnectionRow): string {
  const chain = (c.chains ?? []).filter(Boolean);
  return chain.length > 0 ? chain[chain.length - 1] : "";
}

export function connectionExitIsReject(c: ConnectionRow): boolean {
  return connectionExitLabel(c).toUpperCase() === "REJECT";
}

export function connectionRuleExit(c: ConnectionRow): string {
  const rule = connectionRuleLabel(c);
  const exit = connectionExitLabel(c);
  if (rule && exit) return `${rule} → ${exit}`;
  return rule || exit || "—";
}

export function connectionChainLabel(c: ConnectionRow): string {
  return (c.chains ?? []).filter(Boolean).join(" → ") || "—";
}

export function formatDuration(start?: string, now = Date.now()): string {
  if (!start) return "—";
  const t = Date.parse(start);
  if (Number.isNaN(t)) return "—";
  let sec = Math.max(0, Math.floor((now - t) / 1000));
  const h = Math.floor(sec / 3600);
  sec %= 3600;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(h)}:${pad(m)}:${pad(s)}`;
}

export function formatStartTime(start?: string): string {
  if (!start) return "—";
  const d = new Date(start);
  if (Number.isNaN(d.getTime())) return "—";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function connectionMatchesQuery(c: ConnectionRow, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  const hay = [
    connectionDestination(c),
    connectionRuleExit(c),
    connectionChainLabel(c),
    connectionTransport(c),
    c.rule,
    c.rulePayload,
    c.id,
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
  return hay.includes(q);
}
