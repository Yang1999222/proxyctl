import type {
  AppliedHop,
  ChainView,
  DiagnosticsPrefs,
  NodeRow,
  ResidentialSlotsResponse,
  RouteHop,
  Status,
} from "../api";
import { regionForNodeName } from "./region";

export type EntryMode = "single" | "group";

export type EntryFilterState = {
  maxDelayMs: number;
  regions: string[];
  onlyAlive: boolean;
  onlyUnlocked: boolean;
  strategy: "url-test" | "fallback";
  sourceId: string;
};

export type ChainDraft = {
  id?: string;
  name: string;
  entryMode: EntryMode;
  entryNodeId: string;
  entrySourceId: string;
  entryStrategy: "url-test" | "fallback";
  landingNodeId: string;
  extraMiddleHops: RouteHop[];
  dirty: boolean;
};

export type NodeDelayMap = Record<
  string,
  { ok?: boolean; delay_ms?: number; error?: string }
>;

export type ChainHealth = "running" | "missing" | "failed" | "idle";

export type RuleRowView = {
  key: string;
  ruleSet: string;
  target: "fixed" | "direct" | "reject";
  targetLabel: string;
  kind: "preset" | "route_domain" | "direct_domain" | "default";
  domain?: string;
};

export type YamlSnippetLine = {
  key?: string;
  value: string;
  accent?: boolean;
  indent?: number;
};

const RELAY_TEST_URL = "http://www.gstatic.com/generate_204";
export const RELAY_INTERVAL_SEC = 300;
export const DEFAULT_MIXED_PORT = 17890;
const MAX_CHAIN_NAME_BYTES = 96;

/** Mask IPv4/IPv6 and strip any credentials or URI schemes from a server string. */
function maskServerHost(raw: unknown): string {
  if (typeof raw !== "string") return "—";
  let s = raw.trim();
  if (!s) return "—";

  const schemeIdx = s.indexOf("://");
  if (schemeIdx >= 0) {
    s = s.slice(schemeIdx + 3);
  }
  const atIdx = s.lastIndexOf("@");
  if (atIdx >= 0) {
    s = s.slice(atIdx + 1);
  }
  s = s.split(/[/?#]/)[0]?.trim() ?? "";
  if (!s) return "—";

  let host = s;
  if (host.startsWith("[")) {
    const closeIdx = host.indexOf("]");
    if (closeIdx > 0) {
      host = host.slice(1, closeIdx);
    }
  } else {
    const firstColon = host.indexOf(":");
    const lastColon = host.lastIndexOf(":");
    if (firstColon > 0 && firstColon === lastColon) {
      host = host.slice(0, firstColon);
    }
  }
  host = host.trim();
  if (!host) return "—";

  const ipv4Match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (ipv4Match) {
    return `${ipv4Match[1]}.${ipv4Match[2]}.xx.xx`;
  }

  if (host.includes(":")) {
    const parts = host.split(":").filter((p) => p.length > 0);
    if (parts.length >= 2) {
      return `${parts[0]}:${parts[1]}:xx::xx`;
    }
    return "xxxx::xx";
  }

  return host;
}

function safePort(raw: unknown): number | undefined {
  if (typeof raw === "number" && Number.isInteger(raw) && raw >= 1 && raw <= 65535) {
    return raw;
  }
  if (typeof raw === "string") {
    const n = Number.parseInt(raw.trim(), 10);
    if (Number.isInteger(n) && n >= 1 && n <= 65535 && String(n) === raw.trim()) {
      return n;
    }
  }
  return undefined;
}

function yamlScalar(raw: string): string {
  const cleaned = raw.replace(/[\r\n\t]+/g, " ").trim();
  if (!cleaned) return '""';
  const needsQuote =
    cleaned.includes(": ") ||
    cleaned.endsWith(":") ||
    cleaned.includes(" #") ||
    cleaned.startsWith("#") ||
    /^[-&*!|>'"%@`[\]{},?]/.test(cleaned) ||
    cleaned === "true" ||
    cleaned === "false" ||
    cleaned === "null" ||
    cleaned === "~";
  if (!needsQuote) return cleaned;
  return `"${cleaned.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
}

function truncateUtf8(text: string, maxBytes: number): string {
  const encoder = new TextEncoder();
  if (encoder.encode(text).length <= maxBytes) return text;
  let out = "";
  for (const ch of text) {
    const next = out + ch;
    if (encoder.encode(next).length > maxBytes) break;
    out = next;
  }
  return out.trim() || "自动住宅链";
}

export type NodeIndex = {
  byId: Map<string, NodeRow>;
  sourceIds: Set<string>;
  sourceNames: Set<string>;
  sourceDisplayNames: Map<string, string>;
};

const nodeIndexCache = new WeakMap<NodeRow[], NodeIndex>();

/** Build lookup maps and sets for a nodes array so repeated chain/UI queries stay O(1). */
export function buildNodeIndex(nodes: NodeRow[]): NodeIndex {
  const byId = new Map<string, NodeRow>();
  const sourceIds = new Set<string>();
  const sourceNames = new Set<string>();
  const sourceDisplayNames = new Map<string, string>();

  for (let i = 0; i < nodes.length; i += 1) {
    const row = nodes[i];
    byId.set(row.node.id, row);
    sourceIds.add(row.source_id);
    sourceNames.add(row.source_name);
    if (!sourceDisplayNames.has(row.source_id)) {
      sourceDisplayNames.set(row.source_id, row.source_name);
    }
    if (!sourceDisplayNames.has(row.source_name)) {
      sourceDisplayNames.set(row.source_name, row.source_name);
    }
  }

  return { byId, sourceIds, sourceNames, sourceDisplayNames };
}

function getNodeIndex(nodes: NodeRow[]): NodeIndex {
  let cached = nodeIndexCache.get(nodes);
  if (!cached) {
    cached = buildNodeIndex(nodes);
    nodeIndexCache.set(nodes, cached);
  }
  return cached;
}

function hasAnyUnlockedService(row: NodeRow): boolean {
  const unlock = row.node.meta?.unlock;
  if (!unlock) return false;
  return Object.values(unlock).some((entry) => entry.status === "unlocked");
}

function entryGroupLabel(strategy: "url-test" | "fallback"): string {
  return strategy === "fallback" ? "入口-故障转移" : "入口-自动选择";
}

export function createEmptyDraft(nodes: NodeRow[], defaultSourceId: string): ChainDraft {
  const resolvedSourceId = defaultSourceId || nodes[0]?.source_id || "";
  return {
    name: "新建链路",
    entryMode: resolvedSourceId ? "group" : "single",
    entryNodeId: "",
    entrySourceId: resolvedSourceId,
    entryStrategy: "url-test",
    landingNodeId: "",
    extraMiddleHops: [],
    dirty: false,
  };
}

export function chainToDraft(
  chain: ChainView,
  nodes: NodeRow[],
  defaultSourceId: string,
): ChainDraft {
  const fallbackSourceId = defaultSourceId || nodes[0]?.source_id || "";
  const hops = chain.hops ?? [];

  if (hops.length === 0) {
    return {
      id: chain.id,
      name: chain.name,
      entryMode: fallbackSourceId ? "group" : "single",
      entryNodeId: "",
      entrySourceId: fallbackSourceId,
      entryStrategy: "url-test",
      landingNodeId: "",
      extraMiddleHops: [],
      dirty: false,
    };
  }

  if (hops.length === 1) {
    const only = hops[0];
    return {
      id: chain.id,
      name: chain.name,
      entryMode: "single",
      entryNodeId: "",
      entrySourceId: fallbackSourceId,
      entryStrategy: "url-test",
      landingNodeId: only.node_id ?? "",
      extraMiddleHops: [],
      dirty: false,
    };
  }

  const first = hops[0];
  const last = hops[hops.length - 1];
  const middle = hops.slice(1, -1);

  let entryMode: EntryMode = "single";
  let entryNodeId = "";
  let entrySourceId = fallbackSourceId;
  let entryStrategy: "url-test" | "fallback" = "url-test";

  if (first.relay) {
    entryMode = "group";
    entryStrategy = first.relay.strategy === "fallback" ? "fallback" : "url-test";
    if (first.relay.source_id) {
      entrySourceId = first.relay.source_id;
    } else if (first.relay.node_ids?.length) {
      const firstMember = nodes.find((r) => r.node.id === first.relay?.node_ids?.[0]);
      entrySourceId = firstMember?.source_id ?? fallbackSourceId;
      entryNodeId = first.relay.node_ids[0];
    }
  } else if (first.filter) {
    entryMode = "group";
    entrySourceId = first.filter.source_id ?? fallbackSourceId;
  } else if (first.node_id) {
    entryMode = "single";
    entryNodeId = first.node_id;
    const row = nodes.find((r) => r.node.id === first.node_id);
    if (row) entrySourceId = row.source_id;
  }

  let landingNodeId = last.node_id ?? "";
  if (!landingNodeId && chain.last_resolved_ids?.length) {
    landingNodeId = chain.last_resolved_ids[chain.last_resolved_ids.length - 1] ?? "";
  }

  return {
    id: chain.id,
    name: chain.name,
    entryMode,
    entryNodeId,
    entrySourceId,
    entryStrategy,
    landingNodeId,
    extraMiddleHops: middle,
    dirty: false,
  };
}

export function draftToRouteHops(draft: ChainDraft): RouteHop[] {
  const hops: RouteHop[] = [];
  const landingId = draft.landingNodeId.trim();

  if (draft.entryMode === "group") {
    const sourceId = draft.entrySourceId.trim();
    if (sourceId) {
      hops.push({
        relay: {
          strategy: draft.entryStrategy,
          source_id: sourceId,
        },
      });
    }
  } else {
    const entryId = draft.entryNodeId.trim();
    if (entryId && (entryId !== landingId || draft.extraMiddleHops.length > 0)) {
      hops.push({ node_id: entryId });
    }
  }

  for (const mid of draft.extraMiddleHops) {
    hops.push(mid);
  }

  if (landingId) {
    hops.push({ node_id: landingId });
  }

  return hops;
}

export function classifyChainHealth(
  chain: ChainView,
  nodes: NodeRow[],
  activeChainId: string,
  coreAlive: boolean,
  index?: NodeIndex,
  delayFailed?: boolean,
): {
  status: ChainHealth;
  missingReason?: string;
  miniPath: string;
  landingHost: string;
} {
  const hops = chain.hops ?? [];
  const idx = index ?? getNodeIndex(nodes);
  const nodeMap = idx.byId;

  let missingReason: string | undefined;
  const pathParts: string[] = [];

  if (hops.length === 0) {
    missingReason = "链路未配置节点";
  }

  for (let i = 0; i < hops.length; i += 1) {
    const hop = hops[i];
    const isLast = i === hops.length - 1;

    if (hop.relay) {
      const srcId = hop.relay.source_id;
      const srcName = srcId
        ? (idx.sourceDisplayNames.get(srcId) ?? srcId)
        : "策略组";
      const hasSourceNodes = srcId
        ? idx.sourceIds.has(srcId) || idx.sourceNames.has(srcId)
        : false;
      const hasExplicitMembers = (hop.relay.node_ids ?? []).some((id) =>
        nodeMap.has(id),
      );
      if (isLast && !missingReason) {
        missingReason = "末跳不能为策略组";
      } else if (!hasSourceNodes && !hasExplicitMembers && !missingReason) {
        missingReason = "入口订阅来源无可用节点";
      }
      const modeTag = hop.relay.strategy === "fallback" ? "备选" : "自动";
      pathParts.push(`${srcName} ${modeTag}`);
      continue;
    }

    if (hop.filter) {
      const reg = hop.filter.region?.trim();
      pathParts.push(reg ? `${reg} 自动` : "条件筛选");
      continue;
    }

    if (hop.node_id) {
      const row = nodeMap.get(hop.node_id);
      if (!row) {
        if (!missingReason) {
          missingReason = isLast
            ? "落地节点缺失"
            : i === 0
              ? "入口节点缺失"
              : `第 ${i + 1} 跳节点缺失`;
        }
        pathParts.push("缺失");
      } else {
        const srv = row.node.config?.server;
        if ((typeof srv !== "string" || !srv.trim()) && !missingReason) {
          missingReason = isLast ? "落地节点地址缺失" : "节点地址缺失";
        }
        pathParts.push(row.node.name);
      }
      continue;
    }

    if (!missingReason) {
      missingReason = isLast ? "落地节点缺失" : `第 ${i + 1} 跳无效`;
    }
    pathParts.push("缺失");
  }

  const lastHop = hops[hops.length - 1];
  const landingRow = lastHop?.node_id ? nodeMap.get(lastHop.node_id) : undefined;
  const landingHost = maskServerHost(landingRow?.node.config?.server);
  const miniPath = pathParts.length > 0 ? pathParts.join(" → ") : "—";

  if (missingReason) {
    return { status: "missing", missingReason, miniPath, landingHost };
  }

  if (delayFailed) {
    return {
      status: "failed",
      missingReason: "链路测速失败",
      miniPath,
      landingHost,
    };
  }

  const isSelectedActive = chain.id === activeChainId || chain.active;
  const status: ChainHealth = isSelectedActive && coreAlive ? "running" : "idle";
  return { status, miniPath, landingHost };
}

export function isFailedChainHealth(status: ChainHealth): boolean {
  return status === "missing" || status === "failed";
}

/** Last applied hop names, joined for the chains-page running label. */
export function appliedHopDisplayName(hops: AppliedHop[] | undefined): string {
  if (!hops?.length) return "";
  return hops
    .map((h) => (h.name || "").trim())
    .filter(Boolean)
    .join(" → ");
}

/**
 * Chains page "当前运行" follows the last applied runtime hops.
 * Named-chain identity is optional: Nodes-page 使用 writes a route and clears
 * active_chain_id, so an empty chain list is not the same as MATCH,REJECT.
 * Empty applied hops stay fail-closed.
 */
export function runningAppliedRouteLabel(
  appliedHops: AppliedHop[] | undefined,
  namedChainName?: string,
): string {
  if (!appliedHops?.length) return "";
  const named = (namedChainName || "").trim();
  if (named) return named;
  return appliedHopDisplayName(appliedHops);
}

export function filterEntryCandidates(
  nodes: NodeRow[],
  delays: NodeDelayMap,
  filter: EntryFilterState,
): NodeRow[] {
  const sourceFilter = filter.sourceId.trim();
  const scoped = nodes.filter(
    (row) => !sourceFilter || sourceFilter === "all" || row.source_id === sourceFilter,
  );
  const anyProbedInScope = scoped.some((row) => delays[row.node.id] !== undefined);
  const wantedRegions = new Set(
    filter.regions.map((r) => r.trim().toUpperCase()).filter(Boolean),
  );

  const filtered = scoped.filter((row) => {
    if (wantedRegions.size > 0) {
      const reg = regionForNodeName(row.node.name).key.toUpperCase();
      if (!wantedRegions.has(reg)) return false;
    }

    if (filter.onlyUnlocked && !hasAnyUnlockedService(row)) {
      return false;
    }

    const delayEntry = delays[row.node.id];
    if (filter.onlyAlive && anyProbedInScope) {
      if (!delayEntry || delayEntry.ok !== true) return false;
    } else if (delayEntry && delayEntry.ok === false && filter.onlyAlive) {
      return false;
    }

    if (
      filter.maxDelayMs > 0 &&
      delayEntry &&
      typeof delayEntry.delay_ms === "number" &&
      delayEntry.delay_ms > 0 &&
      delayEntry.delay_ms > filter.maxDelayMs
    ) {
      return false;
    }

    return true;
  });

  return filtered
    .map((row, idx) => ({ row, idx }))
    .sort((a, b) => {
      const da = delays[a.row.node.id];
      const db = delays[b.row.node.id];
      const msA =
        da?.ok === true && typeof da.delay_ms === "number" && da.delay_ms > 0
          ? da.delay_ms
          : Number.POSITIVE_INFINITY;
      const msB =
        db?.ok === true && typeof db.delay_ms === "number" && db.delay_ms > 0
          ? db.delay_ms
          : Number.POSITIVE_INFINITY;
      if (msA !== msB) return msA - msB;
      return a.idx - b.idx;
    })
    .map((item) => item.row);
}

function resolveDialerTargetName(
  draft: ChainDraft,
  nodeMap: Map<string, NodeRow>,
): string | null {
  if (draft.extraMiddleHops.length > 0) {
    const prev = draft.extraMiddleHops[draft.extraMiddleHops.length - 1];
    if (prev.relay) {
      return prev.relay.strategy === "fallback" ? "中转-故障转移" : "中转-自动选择";
    }
    if (prev.node_id) {
      const row = nodeMap.get(prev.node_id);
      return row?.node.name ?? prev.node_id;
    }
  }

  if (draft.entryMode === "group") {
    if (!draft.entrySourceId.trim()) return null;
    return entryGroupLabel(draft.entryStrategy);
  }

  const entryId = draft.entryNodeId.trim();
  if (!entryId || entryId === draft.landingNodeId.trim()) return null;
  const entryRow = nodeMap.get(entryId);
  return entryRow?.node.name ?? entryId;
}

export function buildDialerProxySnippet(
  draft: ChainDraft,
  nodes: NodeRow[],
): { lines: YamlSnippetLine[]; raw: string } {
  const nodeMap = getNodeIndex(nodes).byId;
  const landingRow = nodeMap.get(draft.landingNodeId);
  const landingName = landingRow?.node.name ?? (draft.name.trim() || "未选择落地节点");
  const landingType = landingRow?.node.type ?? "socks5";
  const dialerTarget = resolveDialerTargetName(draft, nodeMap);

  const lines: YamlSnippetLine[] = [
    { key: "- name", value: yamlScalar(landingName), indent: 0 },
    { key: "type", value: landingType, indent: 2 },
  ];

  if (dialerTarget) {
    lines.push({
      key: "dialer-proxy",
      value: yamlScalar(dialerTarget),
      accent: true,
      indent: 2,
    });
  }

  const raw = lines
    .map((line) => {
      const pad = " ".repeat(line.indent ?? 0);
      return line.key ? `${pad}${line.key}: ${line.value}` : `${pad}${line.value}`;
    })
    .join("\n");

  return { lines, raw };
}

function formatRedactedProxyLines(
  row: NodeRow,
  dialerProxy?: string,
): string[] {
  const lines: string[] = [
    `  - name: ${yamlScalar(row.node.name)}`,
    `    type: ${yamlScalar(row.node.type || "socks5")}`,
    `    server: ${yamlScalar(maskServerHost(row.node.config?.server))}`,
  ];
  const port = safePort(row.node.config?.port);
  if (port !== undefined) {
    lines.push(`    port: ${port}`);
  }
  if (dialerProxy) {
    lines.push(`    dialer-proxy: ${yamlScalar(dialerProxy)}`);
  }
  return lines;
}

export function buildFullYamlPreview(
  draft: ChainDraft,
  nodes: NodeRow[],
  filteredEntryCandidates: NodeRow[],
  diagnostics: DiagnosticsPrefs | null,
  status: Status | null,
  allowDirect = false,
): string {
  const nodeMap = getNodeIndex(nodes).byId;

  const landingRow = draft.landingNodeId ? nodeMap.get(draft.landingNodeId) : undefined;
  const hasLanding = !!landingRow;
  const port = status?.port && status.port > 0 ? status.port : DEFAULT_MIXED_PORT;

  const lines: string[] = [
    "# proxyctl 运行配置预览（敏感凭证已脱敏）",
    `mixed-port: ${port}`,
    "bind-address: 127.0.0.1",
    "allow-lan: false",
    hasLanding && diagnostics?.rule_mode === "global" ? "mode: global" : "mode: rule",
  ];

  const dnsPolicy = diagnostics?.dns_policy ?? "off";
  if (dnsPolicy !== "off") {
    const nameserver =
      dnsPolicy === "google"
        ? "8.8.8.8"
        : dnsPolicy === "system"
          ? "system"
          : "1.1.1.1";
    lines.push(
      "",
      "dns:",
      "  enable: true",
      "  enhanced-mode: fake-ip",
      "  nameserver:",
      `    - ${nameserver}`,
    );
  }

  // Determine proxies and groups in hop order without ever reading secret keys.
  const proxyBlocks: string[] = [];
  const emittedIds = new Set<string>();
  const dialerTarget = resolveDialerTargetName(draft, nodeMap);

  if (landingRow) {
    emittedIds.add(landingRow.node.id);
    proxyBlocks.push(...formatRedactedProxyLines(landingRow, dialerTarget ?? undefined));
  }

  // Middle hops (if any)
  let prevDialer: string | undefined;
  if (draft.entryMode === "group" && draft.entrySourceId.trim()) {
    prevDialer = entryGroupLabel(draft.entryStrategy);
  } else if (draft.entryMode === "single" && draft.entryNodeId.trim()) {
    const entryRow = nodeMap.get(draft.entryNodeId.trim());
    prevDialer = entryRow?.node.name ?? draft.entryNodeId.trim();
  }

  const middleGroupBlocks: string[] = [];
  draft.extraMiddleHops.forEach((hop, idx) => {
    if (hop.node_id) {
      const midRow = nodeMap.get(hop.node_id);
      if (midRow && !emittedIds.has(midRow.node.id)) {
        emittedIds.add(midRow.node.id);
        proxyBlocks.push(...formatRedactedProxyLines(midRow, prevDialer));
      }
      prevDialer = midRow?.node.name ?? hop.node_id;
    } else if (hop.relay) {
      const gName = `pc_relay_${idx + 1}`;
      const members = nodes
        .filter((r) => !hop.relay?.source_id || r.source_id === hop.relay.source_id)
        .slice(0, 12);
      for (const m of members) {
        if (!emittedIds.has(m.node.id)) {
          emittedIds.add(m.node.id);
          proxyBlocks.push(...formatRedactedProxyLines(m, prevDialer));
        }
      }
      middleGroupBlocks.push(
        `  - name: ${yamlScalar(gName)}`,
        `    type: ${hop.relay.strategy === "fallback" ? "fallback" : "url-test"}`,
        "    proxies:",
        ...(members.length > 0
          ? members.map((m) => `      - ${yamlScalar(m.node.name)}`)
          : ["      - # 无匹配候选节点"]),
      );
      if (prevDialer) {
        middleGroupBlocks.push(`    dialer-proxy: ${yamlScalar(prevDialer)}`);
      }
      prevDialer = gName;
    }
  });

  // Entry candidates
  const entryGroupMembers =
    filteredEntryCandidates.length > 0
      ? filteredEntryCandidates.slice(0, 20)
      : nodes
          .filter(
            (r) =>
              draft.entrySourceId &&
              r.source_id === draft.entrySourceId &&
              r.node.id !== draft.landingNodeId,
          )
          .slice(0, 20);

  if (draft.entryMode === "group" && draft.entrySourceId.trim()) {
    for (const cand of entryGroupMembers) {
      if (!emittedIds.has(cand.node.id)) {
        emittedIds.add(cand.node.id);
        proxyBlocks.push(...formatRedactedProxyLines(cand));
      }
    }
  } else if (draft.entryMode === "single" && draft.entryNodeId.trim()) {
    const entryRow = nodeMap.get(draft.entryNodeId.trim());
    if (entryRow && !emittedIds.has(entryRow.node.id)) {
      emittedIds.add(entryRow.node.id);
      proxyBlocks.push(...formatRedactedProxyLines(entryRow));
    }
  }

  lines.push("", "proxies:");
  if (proxyBlocks.length > 0) {
    lines.push(...proxyBlocks);
  } else {
    lines.push("  []");
  }

  const groupBlocks: string[] = [];
  if (draft.entryMode === "group" && draft.entrySourceId.trim()) {
    const gName = entryGroupLabel(draft.entryStrategy);
    groupBlocks.push(
      `  - name: ${yamlScalar(gName)}`,
      `    type: ${draft.entryStrategy}`,
      "    proxies:",
      ...(entryGroupMembers.length > 0
        ? entryGroupMembers.map((m) => `      - ${yamlScalar(m.node.name)}`)
        : ["      - # 当前筛选下暂无候选节点"]),
    );
    if (draft.entryStrategy === "url-test") {
      groupBlocks.push(`    url: ${RELAY_TEST_URL}`, `    interval: ${RELAY_INTERVAL_SEC}`);
    }
  }

  groupBlocks.push(...middleGroupBlocks);

  if (landingRow) {
    groupBlocks.push(
      "  - name: ROUTE",
      "    type: select",
      "    proxies:",
      `      - ${yamlScalar(landingRow.node.name)}`,
    );
  }

  lines.push("", "proxy-groups:");
  if (groupBlocks.length > 0) {
    lines.push(...groupBlocks);
  } else {
    lines.push("  []");
  }

  // Rules (never allow MATCH,DIRECT!)
  const ruleRows = buildRuleRows(diagnostics, draft.name, hasLanding);
  const ruleLines: string[] = [];
  const globalMode = hasLanding && diagnostics?.rule_mode === "global";

  if (hasLanding && !globalMode) {
    if (diagnostics?.rule_presets?.google) {
      ruleLines.push("  - DOMAIN-SUFFIX,google.com,RESIDENTIAL");
      ruleLines.push("  - DOMAIN-SUFFIX,googleapis.com,RESIDENTIAL");
    }
    if (diagnostics?.rule_presets?.stripe) {
      ruleLines.push("  - DOMAIN-SUFFIX,stripe.com,RESIDENTIAL");
    }
    if (diagnostics?.rule_presets?.claude) {
      ruleLines.push("  - DOMAIN-SUFFIX,claude.ai,RESIDENTIAL");
      ruleLines.push("  - DOMAIN-SUFFIX,anthropic.com,RESIDENTIAL");
    }
  }

  if (!globalMode) {
    for (const r of ruleRows) {
      if (r.kind === "route_domain" && r.domain && hasLanding) {
        ruleLines.push(`  - DOMAIN-SUFFIX,${r.domain},RESIDENTIAL`);
      } else if (allowDirect && r.kind === "direct_domain" && r.domain) {
        ruleLines.push(`  - DOMAIN-SUFFIX,${r.domain},DIRECT`);
      }
    }
  }

  // Security invariant: fail-closed MATCH,REJECT when no landing node; never MATCH,DIRECT.
  ruleLines.push(hasLanding ? "  - MATCH,ROUTE" : "  - MATCH,REJECT");

  lines.push("", "rules:", ...ruleLines);

  return lines.join("\n");
}

function splitDomains(items?: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of items ?? []) {
    for (const part of raw.split(/[\n,;]+/)) {
      const cleaned = part.trim().toLowerCase().replace(/^\*\./, "");
      if (!cleaned || seen.has(cleaned)) continue;
      seen.add(cleaned);
      out.push(cleaned);
    }
  }
  return out;
}

export function buildRuleRows(
  diagnostics: DiagnosticsPrefs | null,
  chainName: string,
  hasChain: boolean,
): RuleRowView[] {
  const rows: RuleRowView[] = [];
  const fixedLabel = hasChain ? "当前链路" : "REJECT";
  const fixedTarget: "fixed" | "reject" = hasChain ? "fixed" : "reject";
  void chainName;

  if (diagnostics?.rule_presets?.claude) {
    rows.push({
      key: "preset:claude",
      ruleSet: "geosite:claude",
      target: fixedTarget,
      targetLabel: fixedLabel,
      kind: "preset",
    });
  }
  if (diagnostics?.rule_presets?.google) {
    rows.push({
      key: "preset:google",
      ruleSet: "geosite:google",
      target: fixedTarget,
      targetLabel: fixedLabel,
      kind: "preset",
    });
  }
  if (diagnostics?.rule_presets?.stripe) {
    rows.push({
      key: "preset:stripe",
      ruleSet: "geosite:stripe",
      target: fixedTarget,
      targetLabel: fixedLabel,
      kind: "preset",
    });
  }

  for (const domain of splitDomains(diagnostics?.route_domains)) {
    rows.push({
      key: `route:${domain}`,
      ruleSet: domain,
      target: fixedTarget,
      targetLabel: fixedLabel,
      kind: "route_domain",
      domain,
    });
  }

  for (const domain of splitDomains(diagnostics?.direct_domains)) {
    rows.push({
      key: `direct:${domain}`,
      ruleSet: domain,
      target: "direct",
      targetLabel: "DIRECT",
      kind: "direct_domain",
      domain,
    });
  }

  rows.push({
    key: "default:match",
    ruleSet: "MATCH",
    target: hasChain ? "fixed" : "reject",
    targetLabel: hasChain ? "当前链路" : "REJECT",
    kind: "default",
  });

  return rows;
}

function isResidentialLikeNode(row: NodeRow): boolean {
  const hay = `${row.node.name} ${row.source_name}`.toLowerCase();
  const type = row.node.type.toLowerCase();
  return (
    type === "socks5" ||
    type === "http" ||
    /住宅|家宽|静态|isp|residential|static|slot/.test(hay)
  );
}

function scoreLandingNode(
  row: NodeRow,
  delays: NodeDelayMap,
  activeCountryUpper: string,
  wantCountry: string,
  activeLabel: string,
): number {
  let score = 0;
  if (isResidentialLikeNode(row)) score += 100;
  if (row.node.type.toLowerCase() === "socks5") score += 40;
  if (hasAnyUnlockedService(row)) score += 30;
  if (row.transit) score -= 50;

  if (activeCountryUpper) {
    const reg = regionForNodeName(row.node.name).key.toUpperCase();
    if (reg === wantCountry || row.node.name.toUpperCase().includes(activeCountryUpper)) {
      score += 50;
    }
  }
  if (activeLabel && row.node.name.includes(activeLabel)) {
    score += 40;
  }

  const d = delays[row.node.id];
  if (d?.ok === true) {
    score += 20;
    if (typeof d.delay_ms === "number" && d.delay_ms > 0) {
      score -= Math.min(15, Math.floor(d.delay_ms / 50));
    }
  } else if (d?.ok === false) {
    score -= 40;
  }

  return score;
}

export function pickAutoResidentialDraft(
  nodes: NodeRow[],
  delays: NodeDelayMap,
  residential: ResidentialSlotsResponse | null,
): ChainDraft | null {
  if (nodes.length === 0) return null;

  const activeSlot = residential?.slots.find(
    (s) => s.index === residential.active_slot,
  );
  const configuredSlot =
    activeSlot?.uri_configured
      ? activeSlot
      : residential?.slots.find((s) => s.uri_configured);

  const activeCountry = configuredSlot?.country ?? "";
  const activeCountryUpper = activeCountry.toUpperCase();
  const wantCountry = activeCountryUpper === "UK" ? "GB" : activeCountryUpper;
  const activeLabel = configuredSlot?.label ?? "";

  // Single O(N) linear pass to pick best landing node (strict > preserves first-seen tie-breaking).
  let landing = nodes[0];
  let bestLandingScore = scoreLandingNode(
    landing,
    delays,
    activeCountryUpper,
    wantCountry,
    activeLabel,
  );
  for (let i = 1; i < nodes.length; i += 1) {
    const candidate = nodes[i];
    const score = scoreLandingNode(
      candidate,
      delays,
      activeCountryUpper,
      wantCountry,
      activeLabel,
    );
    if (score > bestLandingScore) {
      bestLandingScore = score;
      landing = candidate;
    }
  }

  // Single O(N) pass to group entry candidates by source and track fastest member per source.
  const statsBySource = new Map<
    string,
    { count: number; fastest: NodeRow; fastestMs: number }
  >();
  let entryCount = 0;

  for (let i = 0; i < nodes.length; i += 1) {
    const row = nodes[i];
    if (row.node.id === landing.node.id) continue;
    entryCount += 1;

    const d = delays[row.node.id];
    const ms =
      d?.ok === true && typeof d.delay_ms === "number" && d.delay_ms > 0
        ? d.delay_ms
        : Number.POSITIVE_INFINITY;

    const existing = statsBySource.get(row.source_id);
    if (!existing) {
      statsBySource.set(row.source_id, { count: 1, fastest: row, fastestMs: ms });
    } else {
      existing.count += 1;
      if (ms < existing.fastestMs) {
        existing.fastestMs = ms;
        existing.fastest = row;
      }
    }
  }

  if (entryCount === 0) {
    return {
      name: truncateUtf8(`${landing.node.name} · 自动链`, MAX_CHAIN_NAME_BYTES),
      entryMode: "single",
      entryNodeId: "",
      entrySourceId: landing.source_id,
      entryStrategy: "url-test",
      landingNodeId: landing.node.id,
      extraMiddleHops: [],
      dirty: true,
    };
  }

  // Prefer sources other than landing's source if available.
  const hasNonLandingSource =
    statsBySource.size > (statsBySource.has(landing.source_id) ? 1 : 0);

  let bestSourceId = "";
  let bestSourceScore = Number.NEGATIVE_INFINITY;
  let bestEntryNode = landing;
  let bestSourceCount = 0;

  for (const [srcId, stats] of statsBySource.entries()) {
    if (hasNonLandingSource && srcId === landing.source_id) continue;

    const fd = delays[stats.fastest.node.id];
    let score = stats.count >= 2 ? 20 : 0;
    if (fd?.ok === true && typeof fd.delay_ms === "number" && fd.delay_ms > 0) {
      score += Math.max(0, 1000 - fd.delay_ms);
    } else if (fd?.ok === false) {
      score -= 100;
    }

    if (score > bestSourceScore) {
      bestSourceScore = score;
      bestSourceId = srcId;
      bestEntryNode = stats.fastest;
      bestSourceCount = stats.count;
    }
  }

  const useGroup = bestSourceCount >= 2;

  const reg = regionForNodeName(landing.node.name);
  const baseName =
    reg.key !== "OTHER"
      ? `${reg.label}住宅 · 自动链`
      : `${landing.node.name} · 自动链`;

  return {
    name: truncateUtf8(baseName, MAX_CHAIN_NAME_BYTES),
    entryMode: useGroup ? "group" : "single",
    entryNodeId: bestEntryNode.node.id,
    entrySourceId: bestSourceId,
    entryStrategy: "url-test",
    landingNodeId: landing.node.id,
    extraMiddleHops: [],
    dirty: true,
  };
}
