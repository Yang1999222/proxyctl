import type { NodeMeta, UnlockEntry as UnlockEntryMeta } from "./lib/unlockMeta";

export type UnlockEntry = UnlockEntryMeta;

export type DelayResult = {
  node_id?: string;
  name?: string;
  ok?: boolean;
  delay_ms?: number;
  delay_body?: string;
  method?: "mihomo" | "tcp";
  error?: string;
  fetch_status?: number;
  fetch_body?: string;
  fetch_error?: string;
  egress_ip?: string;
  ip_rule_warning?: string;
};

export type CoreStatus = {
  controller_alive: boolean;
  version?: string;
  pid?: number;
  message: string;
};

export type Status = {
  core: CoreStatus;
  selected: string;
  port: number;
  revision: number;
  sources: number;
  route_hops?: RouteHop[];
  active_chain_id?: string;
  selected_node?: { id: string; name: string; type: string; config: Record<string, unknown> };
  transit_node?: { id: string; name: string; type: string; config: Record<string, unknown> };
  diagnostics?: DiagnosticsPrefs;
  pending_apply?: boolean;
  applied_selected?: string;
  applied_hops?: AppliedHop[];
  masked_socks_url?: string;
  masked_http_url?: string;
  /** RFC3339 UTC time of the last successful apply; omitted when never applied. */
  applied_at?: string;
};

export type AppliedHop = {
  id?: string;
  name: string;
  type?: string;
  source_name?: string;
  role?: string;
};

export type HopFilter = {
  source_id?: string;
  tags?: string[];
  types?: string[];
  region?: string;
  max_delay_ms?: number;
};

export type RelayGroup = {
  strategy: string;
  source_id?: string;
  node_ids?: string[];
};

export type RouteHop = { node_id?: string; filter?: HopFilter; relay?: RelayGroup };

export type ChainView = {
  id: string;
  name: string;
  hops: RouteHop[];
  hop_nodes?: { id: string; name: string; type: string }[];
  active: boolean;
  route_matching: boolean;
  last_resolved_ids?: string[];
};

export type RulePresetsPrefs = {
  google?: boolean;
  stripe?: boolean;
  claude?: boolean;
};

export type DiagnosticsPrefs = {
  static_ip: boolean;
  bound_ipv4?: string;
  dns_policy?: string;
  flush_connections_after_reload?: boolean;
  direct_domains?: string[];
  route_domains?: string[];
  rule_presets?: RulePresetsPrefs;
  rule_mode?: "rule" | "global" | string;
  tun_enabled?: boolean;
  tun_stack?: string;
  tun_disable_auto_route?: boolean;
  system_proxy_hint?: boolean;
  unlock_probe_enabled?: boolean;
  unlock_probe_targets?: { key: string; url: string }[];
};

export type TunCapabilities = {
  os: string;
  dev_net_tun: boolean;
  likely_ready: boolean;
  notes?: string;
};

export type DesktopSession = {
  restore_core_on_launch: boolean;
  update_reminders?: boolean;
  /** Advanced switch from the intent store. Missing or unreadable values are off. */
  advanced_features?: boolean;
  last_desired?: string;
};

export type DesktopAppInfo = {
  app_version: string;
  goos: string;
  goarch: string;
  manifest_default_url: string;
  core_compat?: string;
};

export type DesktopShortcut = {
  windows: boolean;
  present?: boolean;
  owned?: boolean;
  conflict?: boolean;
};

export type DesktopUpdateAsset = {
  name: string;
  url: string;
  kind: string;
  sha256?: string;
};

export type DesktopUpdateCheck = {
  current_version: string;
  latest_version: string;
  update_available: boolean;
  release_page?: string;
  release_notes?: string;
  assets?: DesktopUpdateAsset[];
  checked_at: string;
  manifest_url: string;
  manual_install_only: boolean;
};

const serveToken =
  (import.meta.env.VITE_PROXYCTL_SERVE_TOKEN as string | undefined)?.trim() || "";

export class ApiError extends Error {
  status: number;
  data: Record<string, unknown>;
  constructor(message: string, status: number, data: Record<string, unknown>) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.data = data;
  }
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    credentials: "same-origin",
    headers: {
      "Content-Type": "application/json",
      ...(serveToken ? { Authorization: `Bearer ${serveToken}` } : {}),
      ...(init?.headers ?? {}),
    },
  });
  const raw = await res.json().catch(() => ({}));
  const data = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
  if (!res.ok) {
    const msg = typeof data.error === "string" && data.error ? data.error : res.statusText;
    throw new ApiError(msg, res.status, data);
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return raw as T;
}

export const api = {
  desktopSetup: () =>
    req<{ windows: boolean; needs_init?: boolean; core?: "verified" | "missing" | "invalid" }>("/api/desktop/setup"),
  desktopShortcut: () => req<DesktopShortcut>("/api/desktop/shortcut"),
  createDesktopShortcut: () =>
    req<DesktopShortcut>("/api/desktop/shortcut", { method: "POST", body: "{}" }),
  removeDesktopShortcut: () =>
    req<DesktopShortcut>("/api/desktop/shortcut", { method: "DELETE" }),
  init: (auto_port?: boolean) =>
    req<{ port?: number; auto_port?: boolean }>("/api/init", {
      method: "POST",
      body: JSON.stringify({ auto_port: !!auto_port }),
    }),
  status: (signal?: AbortSignal) => req<Status>("/api/status", signal ? { signal } : undefined),
  desktopApp: () => req<DesktopAppInfo>("/api/desktop/app"),
  desktopSession: () => req<DesktopSession>("/api/desktop/session"),
  // PATCH remains the UI write path; the backend persists advanced_features on the store.
  patchDesktopSession: (body: {
    restore_core_on_launch?: boolean;
    update_reminders?: boolean;
    advanced_features?: boolean;
  }) =>
    req<DesktopSession>("/api/desktop/session", { method: "PATCH", body: JSON.stringify(body) }),
  desktopUpdateCheck: () =>
    req<DesktopUpdateCheck>("/api/desktop/update-check", { method: "POST", body: "{}" }),
  sources: () =>
    req<{ sources: Source[] }>("/api/sources").then((r) => r.sources),
  addSource: (body: {
    name: string;
    url: string;
    direct?: boolean;
    insecure_http?: boolean;
    interval?: number;
  }) =>
    req<ImportResult>("/api/sources", { method: "POST", body: JSON.stringify(body) }),
  setSourceInterval: (id: string, interval: number) =>
    req(`/api/sources/${encodeURIComponent(id)}/interval`, {
      method: "POST",
      body: JSON.stringify({ interval }),
    }),
  updateSource: (id: string, body: { direct?: boolean }) =>
    req<ImportResult>(`/api/sources/${encodeURIComponent(id)}/update`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  refreshAllSources: () =>
    req<{ count: number; refreshed: { id: string; name: string; ok: boolean; error?: string }[] }>(
      "/api/sources/refresh-all",
      { method: "POST", body: "{}" },
    ),
  editSource: (
    id: string,
    body: { name?: string; url?: string; direct?: boolean; insecure_http?: boolean },
  ) =>
    req<ImportResult>(`/api/sources/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  removeSource: (id: string) =>
    req(`/api/sources/${encodeURIComponent(id)}`, { method: "DELETE" }),
  nodes: (source?: string) =>
    req<{ nodes: NodeRow[] | null }>(
      `/api/nodes${source ? `?source=${encodeURIComponent(source)}` : ""}`,
    ).then((r) => (Array.isArray(r.nodes) ? r.nodes : [])),
  select: (node_id: string) =>
    req("/api/select", { method: "POST", body: JSON.stringify({ node_id }) }),
  route: (exit_id: string, transit_id?: string) =>
    req("/api/route", {
      method: "POST",
      body: JSON.stringify({ exit_id, transit_id: transit_id ?? "" }),
    }),
  routeHops: (hop_ids: string[]) =>
    req("/api/route", { method: "POST", body: JSON.stringify({ hop_ids }) }),
  routeHopsDetailed: (hops: RouteHop[]) =>
    req("/api/route", { method: "POST", body: JSON.stringify({ hops }) }),
  chains: () =>
    req<{ chains: ChainView[]; active_chain_id: string }>("/api/chains"),
  upsertChain: (name: string, hop_ids: string[]) =>
    req("/api/chains", { method: "POST", body: JSON.stringify({ name, hop_ids }) }),
  upsertChainHops: (name: string, hops: RouteHop[]) =>
    req("/api/chains", { method: "POST", body: JSON.stringify({ name, hops }) }),
  chainsResolve: (hops: RouteHop[]) =>
    req<{ resolved_ids: string[]; delays: Record<string, number> }>("/api/chains/resolve", {
      method: "POST",
      body: JSON.stringify({ hops }),
    }),
  deleteChain: (id: string) =>
    req(`/api/chains/${encodeURIComponent(id)}`, { method: "DELETE" }),
  activateChain: (id: string) =>
    req(`/api/chains/${encodeURIComponent(id)}/activate`, {
      method: "POST",
      body: "{}",
    }),
  chainDelay: (id: string) =>
    req<DelayResult & { chain_id?: string; hop_count?: number }>(
      `/api/chains/${encodeURIComponent(id)}/delay`,
      { method: "POST", body: "{}" },
    ),
  apply: () => req("/api/apply", { method: "POST", body: "{}" }),
  start: () => req("/api/start", { method: "POST", body: "{}" }),
  stop: () => req("/api/stop", { method: "POST", body: "{}" }),
  proxyURL: () =>
    req<{ proxy_url: string; http_proxy_url?: string }>("/api/proxy-url", { method: "POST", body: "{}" }).then(
      (r) => r.proxy_url,
    ),
  proxyURLs: () =>
    req<{ proxy_url: string; http_proxy_url: string }>("/api/proxy-url", { method: "POST", body: "{}" }),
  check: (url?: string, signal?: AbortSignal) =>
    req<DelayResult>(
      `/api/check${url ? `?url=${encodeURIComponent(url)}` : ""}`,
      { method: "POST", ...(signal ? { signal } : {}) },
    ),
  nodeDelay: (node_id: string, signal?: AbortSignal) =>
    req<DelayResult>(`/api/nodes/${encodeURIComponent(node_id)}/delay`, {
      method: "POST",
      body: "{}",
      signal,
    }),
  nodesDelayBatch: (node_ids: string[], concurrency?: number, signal?: AbortSignal) =>
    req<{ count: number; results: DelayResult[] }>("/api/nodes/delay-batch", {
      method: "POST",
      body: JSON.stringify({ node_ids, concurrency }),
      signal,
    }),
  nodeBandwidth: (node_id: string, signal?: AbortSignal) =>
    req<{
      node_id: string;
      name?: string;
      ok?: boolean;
      speed_mb_s?: number;
      error?: string;
      route_changed_temporarily?: boolean;
      route_restored?: boolean;
    }>(`/api/nodes/${encodeURIComponent(node_id)}/bandwidth`, {
      method: "POST",
      body: "{}",
      signal,
    }),
  nodeUnlockSet: (node_id: string, unlock: Record<string, UnlockEntry>) =>
    req<{ node_id: string; revision: number; unlock?: Record<string, UnlockEntry> }>(
      `/api/nodes/${encodeURIComponent(node_id)}/unlock`,
      { method: "PUT", body: JSON.stringify({ unlock }) },
    ),
  nodesUnlockProbe: (body: {
    node_ids: string[];
    targets?: string[];
    persist?: boolean;
    overwrite_manual?: boolean;
    timeout_ms?: number;
  }) =>
    req<{
      enabled: boolean;
      count: number;
      results: {
        node_id: string;
        name?: string;
        ok: boolean;
        error?: string;
        route_mode?: string;
        persisted?: boolean;
        targets?: Record<string, { status: string; region?: string; latency_ms?: number; detail?: string }>;
      }[];
    }>("/api/nodes/unlock-probe", { method: "POST", body: JSON.stringify(body) }),
  nodesRank: (opts?: { source_id?: string; limit?: number }) => {
    const q = new URLSearchParams();
    if (opts?.source_id) q.set("source", opts.source_id);
    if (opts?.limit != null) q.set("limit", String(opts.limit));
    const qs = q.toString();
    return req<{
      results: {
        rank: number;
        node_id: string;
        name: string;
        type: string;
        source_id: string;
        source_name: string;
        delay_ms?: number;
        ok: boolean;
        method: string;
        error?: string;
      }[];
      probed: number;
      method: string;
    }>(`/api/nodes/rank${qs ? `?${qs}` : ""}`);
  },
  importCandidates: () =>
    req<{ candidates: ImportCandidate[] | null }>("/api/import/candidates").then(
      (r) => r.candidates ?? [],
    ),
  importLocal: (path: string) =>
    req<ImportResult>("/api/import/local", { method: "POST", body: JSON.stringify({ path }) }),
  importYAML: (name: string, content: string) =>
    req<ImportResult>("/api/import/yaml", { method: "POST", body: JSON.stringify({ name, content }) }),
  importURI: (name: string, uri: string) =>
    req<ImportResult>("/api/import/uri", { method: "POST", body: JSON.stringify({ name, uri }) }),
  tunCapabilities: () => req<TunCapabilities>("/api/tun/capabilities"),
  diagnostics: (signal?: AbortSignal) =>
    req<DiagnosticsPrefs>("/api/diagnostics", signal ? { signal } : undefined),
  saveDiagnostics: (body: DiagnosticsPrefs) =>
    req<DiagnosticsPrefs>("/api/diagnostics", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  diagnosticPresets: () =>
    req<{
      presets: { id: string; title: string; description: string }[];
    }>("/api/diagnostics/presets"),
  runDiagnosticPreset: (id: string) =>
    req<{
      preset: { id: string; title: string };
      steps: { id: string; title: string; ok: boolean; detail: string }[];
      summary: string;
    }>(`/api/diagnostics/presets/${encodeURIComponent(id)}/run`, {
      method: "POST",
      body: "{}",
    }),
  chainMap: () => req<ChainMapResponse>("/api/chain-map"),
  connections: () => req<ConnectionsSnapshot>("/api/connections"),
  closeConnection: (id: string) =>
    req<void>(`/api/connections/${encodeURIComponent(id)}`, { method: "DELETE" }),
  closeAllConnections: () =>
    req<{ connections_closed: number }>("/api/connections", { method: "DELETE" }),
  residentialSlots: () => req<ResidentialSlotsResponse>("/api/residential/slots"),
  saveResidentialSlots: (body: { active_slot: number; slots: ResidentialSlotPut[] }) =>
    req<ResidentialSlotsResponse>("/api/residential/slots", {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  rotateResidentialSlot: (n: 1 | 2 | 3) =>
    req<ResidentialSlotsResponse>(`/api/residential/slots/${n}/rotate`, {
      method: "POST",
      body: "{}",
    }),
  benchmarkSwitchRelay: (body: {
    node_id: string;
    source_id?: string;
    residential_hop?: number;
    apply?: boolean;
  }) =>
    req<{
      ok: boolean;
      selected: string;
      route_hops?: RouteHop[];
      reloaded?: boolean;
    }>("/api/benchmark/switch-relay", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  benchmarkRelays: (body?: {
    scope?: string;
    source_id?: string;
    residential_hop?: number;
    max_per_source?: number;
    limit?: number;
    top_bandwidth_n?: number;
  }) =>
    req<{
      results: {
        node_id: string;
        name: string;
        source_name?: string;
        direct_delay_ms?: number;
        direct_ok?: boolean;
        res_ok?: boolean;
        speed_mb_s?: number | null;
        method?: string;
        error?: string;
      }[];
      probed?: number;
      method?: string;
      bandwidth_todo?: boolean;
      bandwidth_note?: string;
      top_bandwidth_n?: number;
      bandwidth_sampled?: number;
      bandwidth_reload_count?: number;
      duration_ms?: number;
    }>("/api/benchmark/relays", {
      method: "POST",
      body: JSON.stringify(body ?? {}),
    }),
  applyRulesFast: (body: {
    dns_policy?: string;
    flush_connections_after_reload?: boolean;
    direct_domains?: string[];
    route_domains?: string[];
    rule_presets?: RulePresetsPrefs;
    rule_mode?: string;
    apply?: boolean;
  }) =>
    req<{
      diagnostics: DiagnosticsPrefs;
      revision: number;
      reloaded: boolean;
      reload_ms: number;
      connections_closed?: number;
      route_domains_expanded?: string[];
    }>("/api/diagnostics/rules/apply", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  profiles: () => req<ProfilesListResponse>("/api/profiles"),
  createProfile: (body: BrowserProfileInput) =>
    req<ProfileMutationResponse>("/api/profiles", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  updateProfile: (id: string, body: BrowserProfileInput) =>
    req<ProfileMutationResponse>(`/api/profiles/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  deleteProfile: (id: string) =>
    req<{ deleted?: string; reloaded?: boolean }>(`/api/profiles/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  profileProxyURL: (id: string) =>
    req<ProfileProxyURLResponse>(`/api/profiles/${encodeURIComponent(id)}/proxy-url`, {
      method: "POST",
      body: "{}",
    }),
  preflightProfile: (id: string) =>
    req<ProfilePreflightResponse>(`/api/profiles/${encodeURIComponent(id)}/preflight`, {
      method: "POST",
      body: "{}",
    }),
  launchProfile: (id: string) =>
    req<ProfileLaunchResponse>(`/api/profiles/${encodeURIComponent(id)}/launch`, {
      method: "POST",
      body: "{}",
    }),
  stopProfile: (id: string) =>
    req<ProfileStopResponse>(`/api/profiles/${encodeURIComponent(id)}/stop`, {
      method: "POST",
      body: "{}",
    }),
  resetProfile: (id: string) =>
    req<ProfileResetResponse>(`/api/profiles/${encodeURIComponent(id)}/reset`, {
      method: "POST",
      body: "{}",
    }),
  confirmProfileAnchor: (id: string, body: { anchor?: ExitAnchor } = {}) =>
    req<ProfileMutationResponse>(
      `/api/profiles/${encodeURIComponent(id)}/confirm-anchor`,
      {
        method: "POST",
        body: JSON.stringify(body),
      },
    ),
  runProfileNegativeProbes: (id: string) =>
    req<ProfileNegativeProbesResponse>(
      `/api/profiles/${encodeURIComponent(id)}/negative-probes`,
      { method: "POST", body: "{}" },
    ),
  profileAuditReport: (id: string) =>
    req<ProfileAuditReportResponse>(
      `/api/profiles/${encodeURIComponent(id)}/audit-report`,
      { method: "POST", body: "{}" },
    ),
  aiAccounts: () => req<AIAccountsListResponse>("/api/ai-accounts"),
  aiClients: () => req<AIClientsScanResponse>("/api/ai-accounts/clients"),
  scanAIClients: () =>
    req<AIClientsScanResponse>("/api/ai-accounts/clients/scan", {
      method: "POST",
      body: "{}",
    }),
  aiAccountWorkbench: () => req<AIWorkbenchResponse>("/api/ai-accounts/workbench"),
  createAIAccount: (body: AIAccountInput) =>
    req<AIAccountMutationResponse>("/api/ai-accounts", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  updateAIAccount: (id: string, body: AIAccountInput) =>
    req<AIAccountMutationResponse>(`/api/ai-accounts/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  deleteAIAccount: (id: string) =>
    req<{ deleted?: string }>(`/api/ai-accounts/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  preflightAIAccount: (id: string) =>
    req<AIAccountPreflightResponse>(`/api/ai-accounts/${encodeURIComponent(id)}/preflight`, {
      method: "POST",
      body: "{}",
    }),
  launchAIAccount: (id: string) =>
    req<AIAccountLaunchResponse>(`/api/ai-accounts/${encodeURIComponent(id)}/launch`, {
      method: "POST",
      body: "{}",
    }),
  stopAIAccount: (id: string) =>
    req<AIAccountStopResponse>(`/api/ai-accounts/${encodeURIComponent(id)}/stop`, {
      method: "POST",
      body: "{}",
    }),
};

export type NegativeProbeStatus = "blocked" | "exposed" | "unknown";

export type NegativeProbeResult = {
  id: string;
  status: NegativeProbeStatus;
  detail?: string;
  checked_at: string;
};

export type ProfileNegativeProbesResponse = {
  profile_id: string;
  results: NegativeProbeResult[];
};

export type ProfileAuditReportResponse = {
  profile_id: string;
  generated_at: string;
  score: number;
  filename: string;
  markdown: string;
};

export type ExitAnchor = {
  ip?: string;
  country_code?: string;
  region?: string;
  city?: string;
  org?: string;
  asn?: string;
  bound_at?: string;
};

export type ExitPolicy = {
  enabled: boolean;
  allowed_countries?: string[];
  bound_ipv4?: string;
  max_latency_ms?: number;
  timeout_sec?: number;
  anchor_mode?: string;
  require_supported_area?: boolean;
  monitor_interval_sec?: number;
  close_browser_on_break?: boolean;
  strict_ip_collision?: boolean;
  anchor?: ExitAnchor;
};

export type ProfilePreset = "" | "ai";

export type CircuitBreakState = {
  active: boolean;
  triggered_at?: string;
  violation?: string;
  reason?: string;
  observed_exit?: ExitAnchor;
};

export type FingerprintSpec = {
  lang?: string;
  timezone?: string;
  window_width?: number;
  window_height?: number;
  user_agent?: string;
};

export type ExitProbeResult = {
  ok: boolean;
  egress_ip?: string;
  country?: string;
  latency_ms?: number;
  endpoint?: string;
  error?: string;
  checked_at: string;
};

export type ExitGateResult = {
  allowed: boolean;
  reason?: string;
  enforced: boolean;
  probe: ExitProbeResult;
  checked_at: string;
};

export type BrowserRuntimeStatus = {
  profile_id: string;
  running: boolean;
  pid?: number;
  browser?: string;
  bridge_addr?: string;
  started_at?: string;
  last_error?: string;
};

export type BrowserBinaryInfo = {
  kind: string;
  path: string;
};

export type BrowserProfileView = {
  id: string;
  name: string;
  notes?: string;
  preset?: ProfilePreset;
  chain_id: string;
  chain_name?: string;
  chain_valid: boolean;
  browser: string;
  listen: string;
  port: number;
  exit_policy: ExitPolicy;
  fingerprint: FingerprintSpec;
  created_at: string;
  updated_at: string;
  runtime?: BrowserRuntimeStatus;
  last_gate?: ExitGateResult;
  circuit_break?: CircuitBreakState;
};

export type BrowserProfileInput = {
  name: string;
  notes?: string;
  preset?: ProfilePreset;
  chain_id: string;
  browser?: string;
  port?: number;
  exit_policy?: ExitPolicy;
  fingerprint?: FingerprintSpec;
  apply?: boolean;
};

export type ProfilesListResponse = {
  profiles: BrowserProfileView[];
  browsers: BrowserBinaryInfo[];
  core_alive?: boolean;
};

export type ProfileMutationResponse = {
  profile: BrowserProfileView;
  reloaded?: boolean;
  reload_error?: string;
};

export type ProfileProxyURLResponse = {
  proxy_url: string;
  http_proxy_url?: string;
};

export type ProfilePreflightResponse = {
  profile_id?: string;
  gate: ExitGateResult;
};

export type ProfileLaunchResponse = {
  profile_id?: string;
  runtime: BrowserRuntimeStatus;
  gate?: ExitGateResult;
};

export type ProfileStopResponse = {
  profile_id?: string;
  runtime?: BrowserRuntimeStatus;
};

export type ProfileResetResponse = {
  profile_id?: string;
  reset?: boolean;
};

export type AIAccountPlatform = "claude" | "chatgpt" | "gemini" | "cursor" | "other";
export type AIAccountLaunchMethod = "browser" | "claude_desktop" | "claude_code";
export type AIAccountStatus =
  | "idle"
  | "unbound"
  | "pending_client"
  | "precheck_ok"
  | "running"
  | "blocked";

export type AIAccountView = {
  id: string;
  name: string;
  platform: AIAccountPlatform | string;
  plan?: string;
  notes?: string;
  profile_id?: string;
  profile_name?: string;
  profile_bound: boolean;
  chain_id?: string;
  chain_name?: string;
  chain_valid?: boolean;
  launch_method: AIAccountLaunchMethod | string;
  launch_ready: boolean;
  login_status?: string;
  created_at: string;
  updated_at: string;
  runtime?: BrowserRuntimeStatus;
  last_gate?: ExitGateResult;
  status: AIAccountStatus | string;
  reason?: string;
};

export type AIAccountInput = {
  name: string;
  platform: string;
  plan?: string;
  notes?: string;
  profile_id?: string;
  launch_method?: string;
};

export type AIAccountsListResponse = {
  accounts: AIAccountView[];
  core_alive?: boolean;
};

export type AIAccountMutationResponse = {
  account: AIAccountView;
};

export type AIAccountLaunchStep = {
  id: string;
  label: string;
  status: "ok" | "blocked" | "skipped" | string;
  detail?: string;
};

export type AIAccountPreflightResponse = {
  account_id?: string;
  profile_id?: string;
  gate: ExitGateResult;
  steps?: AIAccountLaunchStep[];
  scope?: string;
};

export type AIAccountLaunchResponse = {
  account_id?: string;
  profile_id?: string;
  runtime: BrowserRuntimeStatus;
  gate?: ExitGateResult;
  steps?: AIAccountLaunchStep[];
  scope?: string;
};

export type AIAccountStopResponse = {
  account_id?: string;
  profile_id?: string;
  runtime?: BrowserRuntimeStatus;
};

export type AIClientCapability = {
  id: string;
  label: string;
  value: string;
  value_label: string;
};

export type AIClientView = {
  id: string;
  name: string;
  summary: string;
  detected: boolean;
  status: string;
  status_label: string;
  launch_allowed: boolean;
  reason?: string;
  capabilities?: AIClientCapability[];
  linked_accounts?: string[];
};

export type AIClientsScanResponse = {
  clients: AIClientView[];
};

export type AIRunRecord = {
  id: string;
  kind: "preflight" | "blocked_launch" | "start" | string;
  status: "ok" | "blocked" | string;
  title: string;
  reason?: string;
  account_id?: string;
  account_name?: string;
  profile_name?: string;
  chain_name?: string;
  created_at: string;
};

export type AIWorkbenchFrequentAccount = {
  id: string;
  name: string;
  platform?: string;
  event_count: number;
};

export type AIWorkbenchResponse = {
  account_count: number;
  running_count: number;
  attention_count: number;
  bound_count: number;
  profile_count: number;
  core_alive?: boolean;
  frequent_accounts: AIWorkbenchFrequentAccount[];
  recent_records: AIRunRecord[];
  records: AIRunRecord[];
};

export type ResidentialSlotPublic = {
  index: 1 | 2 | 3;
  label: string;
  endpoint_summary: string;
  uri_configured: boolean;
  is_dynamic: boolean;
  session_mode: "sticky" | "rotating";
  country: string;
  rotated_session_id?: string;
};

export type ResidentialSlotsResponse = {
  active_slot: 1 | 2 | 3;
  slots: ResidentialSlotPublic[];
  revision?: number;
};

export type ResidentialSlotPut = {
  index: 1 | 2 | 3;
  label: string;
  uri?: string;
  is_dynamic: boolean;
  session_mode: "sticky" | "rotating";
  country: string;
};

export type ChainMapHop = {
  index: number;
  node_id: string;
  name: string;
  type: string;
  source_id: string;
  source_name: string;
  mihomo_name: string;
  role: string;
};

export type ChainMapResponse = {
  hops: ChainMapHop[];
  egress_mihomo_name: string;
  hop_count: number;
  active_chain_id?: string;
  active_chain_name?: string;
  live_connections?: number;
  connection_chain_samples?: {
    chain: string[];
    labeled?: { mihomo: string; kind?: string; node_id?: string; name?: string }[];
    count: number;
  }[];
};

export type ConnectionsSnapshot = {
  downloadTotal: number;
  uploadTotal: number;
  memory?: number;
  connections: ConnectionRow[];
};

export type ConnectionRow = {
  id: string;
  upload: number;
  download: number;
  start?: string;
  chains?: string[];
  rule?: string;
  rulePayload?: string;
  metadata?: {
    network?: string;
    type?: string;
    host?: string;
    destinationPort?: string;
  };
};

const DNS_LABEL: Record<string, string> = {
  off: "关闭 (P0)",
  system: "系统默认",
  cloudflare: "1.1.1.1 (Cloudflare)",
  google: "8.8.8.8 (Google)",
};

const DNS_KEY: Record<string, string> = Object.fromEntries(
  Object.entries(DNS_LABEL).map(([k, v]) => [v, k]),
);

export function dnsLabel(policy?: string) {
  return DNS_LABEL[policy ?? "off"] ?? DNS_LABEL.off;
}

export function dnsKey(label: string) {
  return DNS_KEY[label] ?? "off";
}

export function directDomainsFromText(text: string): string[] {
  return text
    .split(/[\n,;]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function directDomainsToText(domains?: string[]): string {
  return (domains ?? []).join("\n");
}

export function diagnosticsFromUI(
  staticIp: boolean,
  boundIp: string,
  dnsLabel: string,
  flushAfterReload?: boolean,
  directDomainsText?: string,
  tun?: {
    enabled: boolean;
    stack: string;
    disableAutoRoute: boolean;
    systemProxyHint: boolean;
    unlockProbeEnabled?: boolean;
    unlockProbeTargets?: { key: string; url: string }[];
    routeDomains?: string[];
    rulePresets?: RulePresetsPrefs;
    ruleMode?: string;
  },
): DiagnosticsPrefs {
  return {
    static_ip: staticIp,
    bound_ipv4: boundIp.trim(),
    dns_policy: dnsKey(dnsLabel),
    flush_connections_after_reload: !!flushAfterReload,
    direct_domains: directDomainsFromText(directDomainsText ?? ""),
    tun_enabled: tun?.enabled,
    tun_stack: tun?.stack || "system",
    tun_disable_auto_route: tun?.disableAutoRoute,
    system_proxy_hint: tun?.systemProxyHint,
    unlock_probe_enabled: tun?.unlockProbeEnabled,
    unlock_probe_targets: tun?.unlockProbeTargets,
    route_domains: tun?.routeDomains,
    rule_presets: tun?.rulePresets,
    rule_mode: tun?.ruleMode,
  };
}

export type ImportCandidate = {
  id: string;
  label: string;
  name: string;
  path: string;
  node_count: number;
  skipped_count?: number;
  skip?: SkipSummary;
  location: string;
  supported: boolean;
  unavailable_reason?: string;
};

export type NodeIssue = {
  index?: number;
  name?: string;
  type?: string;
  kind?: "duplicate" | "unsupported" | "invalid";
  reason: string;
};

export type SkipSummary = {
  duplicate: number;
  unsupported: number;
  unsupported_types?: Record<string, number>;
  invalid: number;
};

export type ImportResult = {
  source: Source;
  warnings?: string[] | null;
  skip?: SkipSummary | null;
};

export type Source = {
  interval?: number;
  id: string;
  name: string;
  kind: string;
  url?: string;
  fetch_via?: string;
  error?: string;
  updated_at?: string;
  skipped?: NodeIssue[];
  nodes: { id: string; name: string; type: string; config: Record<string, unknown> }[];
};

export type NodeRow = {
  source_id: string;
  source_name: string;
  selected: boolean;
  transit?: boolean;
  node: {
    id: string;
    name: string;
    type: string;
    config: Record<string, unknown>;
    meta?: NodeMeta;
  };
};