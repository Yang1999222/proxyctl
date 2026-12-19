import type { BrowserProfileView, ChainView, ProfilePreset } from "../../api";

export type ProfileFormState = {
  preset: ProfilePreset;
  name: string;
  notes: string;
  chain_id: string;
  browser: string;
  port: string;
  exit_enabled: boolean;
  require_supported_area: boolean;
  allowed_countries: string;
  bound_ipv4: string;
  max_latency_ms: string;
  timeout_sec: string;
  lang: string;
  timezone: string;
  window_width: string;
  window_height: string;
  user_agent: string;
};

export type ConfirmAction =
  | { kind: "reset"; profile: BrowserProfileView }
  | { kind: "delete"; profile: BrowserProfileView }
  | { kind: "confirmAnchor"; profile: BrowserProfileView };

/** User-facing label for circuit-break violation codes (API values unchanged). */
export function formatCircuitViolation(violation?: string): string {
  switch ((violation ?? "").toLowerCase()) {
    case "country_drift":
      return "国家漂移";
    case "region_drift":
      return "地区漂移";
    case "city_drift":
      return "城市漂移";
    case "probe_unknown":
      return "连续探测失败";
    case "chain_dropped":
      return "链路丢失";
    case "wake_reverify_failed":
      return "唤醒重验失败";
    case "mainland_cn":
      return "中国大陆出口（CIDR 否决）";
    case "unsupported_region":
      return "不在支持地区清单";
    default:
      return violation?.trim() || "出口守卫熔断";
  }
}

export function defaultFormState(chains: ChainView[], activeChainId: string): ProfileFormState {
  const defaultChain =
    chains.find((c) => c.id === activeChainId)?.id ??
    chains.find((c) => c.active)?.id ??
    chains[0]?.id ??
    "";
  return {
    preset: "",
    name: "",
    notes: "",
    chain_id: defaultChain,
    browser: "auto",
    port: "",
    exit_enabled: true,
    require_supported_area: false,
    allowed_countries: "",
    bound_ipv4: "",
    max_latency_ms: "",
    timeout_sec: "10",
    lang: "en-US",
    timezone: "",
    window_width: "1366",
    window_height: "860",
    user_agent: "",
  };
}

export function formStateFromProfile(p: BrowserProfileView): ProfileFormState {
  return {
    preset: p.preset ?? "",
    name: p.name,
    notes: p.notes ?? "",
    chain_id: p.chain_id,
    browser: p.browser || "auto",
    port: p.port > 0 ? String(p.port) : "",
    exit_enabled: p.exit_policy?.enabled ?? true,
    require_supported_area: p.exit_policy?.require_supported_area ?? false,
    allowed_countries: (p.exit_policy?.allowed_countries ?? []).join(", "),
    bound_ipv4: p.exit_policy?.bound_ipv4 ?? "",
    max_latency_ms:
      p.exit_policy?.max_latency_ms && p.exit_policy.max_latency_ms > 0
        ? String(p.exit_policy.max_latency_ms)
        : "",
    timeout_sec: String(p.exit_policy?.timeout_sec || 10),
    lang: p.fingerprint?.lang || "en-US",
    timezone: p.fingerprint?.timezone ?? "",
    window_width: String(p.fingerprint?.window_width || 1366),
    window_height: String(p.fingerprint?.window_height || 860),
    user_agent: p.fingerprint?.user_agent ?? "",
  };
}

export function formatBrowserKind(kind?: string): string {
  switch ((kind ?? "").toLowerCase()) {
    case "chrome":
      return "Chrome";
    case "edge":
      return "Edge";
    case "auto":
    case "":
      return "自动检测";
    default:
      return kind ?? "自动检测";
  }
}

export function isValidIPv4(raw: string): boolean {
  const parts = raw.split(".");
  if (parts.length !== 4) return false;
  return parts.every((p) => {
    if (!/^\d{1,3}$/.test(p)) return false;
    const n = Number(p);
    return n >= 0 && n <= 255;
  });
}

export function parseCountries(raw: string): { list: string[]; error?: string } {
  const tokens = raw
    .split(/[\s,，;；]+/)
    .map((s) => s.trim().toUpperCase())
    .filter(Boolean);
  const seen = new Set<string>();
  const list: string[] = [];
  for (const code of tokens) {
    if (!/^[A-Z]{2}$/.test(code)) {
      return {
        list: [],
        error: `无效的国家代码「${code}」，请使用 2 位 ISO-3166 代码（如 US, JP, SG）`,
      };
    }
    if (!seen.has(code)) {
      seen.add(code);
      list.push(code);
    }
  }
  return { list };
}

export function formatShortTime(ts?: string): string {
  if (!ts) return "";
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}
