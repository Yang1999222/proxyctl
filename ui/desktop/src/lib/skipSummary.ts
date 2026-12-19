import type { NodeIssue, SkipSummary } from "../api";

function issueKind(issue: NodeIssue): NonNullable<NodeIssue["kind"]> {
  if (issue.kind) return issue.kind;
  if (issue.reason.includes("重复")) return "duplicate";
  if (issue.reason.includes("协议暂不支持")) return "unsupported";
  return "invalid";
}

export type SkipDetailGroup = {
  key: "duplicate" | "invalid" | "reason";
  title: string;
  items: NodeIssue[];
};

/** Expand skipped nodes into 重复 / 参数 / 原因 groups for the sources page. */
export function groupSkipDetails(issues?: NodeIssue[] | null): SkipDetailGroup[] {
  const duplicates: NodeIssue[] = [];
  const invalid: NodeIssue[] = [];
  const reasons: NodeIssue[] = [];
  for (const issue of issues ?? []) {
    const kind = issueKind(issue);
    if (kind === "duplicate") duplicates.push(issue);
    else if (kind === "invalid") invalid.push(issue);
    else reasons.push(issue);
  }
  const groups: SkipDetailGroup[] = [];
  if (duplicates.length) groups.push({ key: "duplicate", title: "重复", items: duplicates });
  if (invalid.length) groups.push({ key: "invalid", title: "参数", items: invalid });
  if (reasons.length) groups.push({ key: "reason", title: "原因", items: reasons });
  return groups;
}

export function summarizeIssues(issues?: NodeIssue[] | null): SkipSummary | null {
  if (!issues?.length) return null;
  const out: SkipSummary = { duplicate: 0, unsupported: 0, invalid: 0 };
  for (const issue of issues) {
    const kind = issueKind(issue);
    if (kind === "unsupported") {
      out.unsupported++;
      const t = issue.type?.trim() || "unknown";
      out.unsupported_types = { ...out.unsupported_types, [t]: (out.unsupported_types?.[t] ?? 0) + 1 };
    } else if (kind === "duplicate") {
      out.duplicate++;
    } else {
      out.invalid++;
    }
  }
  return out;
}

/** e.g. ["6 个重复节点", "2 个协议不支持（snell×1、wireguard×1）"]. */
export function skipSummaryParts(s?: SkipSummary | null): string[] {
  if (!s) return [];
  const parts: string[] = [];
  if (s.duplicate > 0) parts.push(`${s.duplicate} 个重复节点`);
  if (s.unsupported > 0) {
    const types = Object.entries(s.unsupported_types ?? {})
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([t, n]) => `${t}×${n}`)
      .join("、");
    parts.push(`${s.unsupported} 个协议不支持${types ? `（${types}）` : ""}`);
  }
  if (s.invalid > 0) parts.push(`${s.invalid} 个无效节点`);
  return parts;
}

export function formatSkipSummary(s?: SkipSummary | null): string {
  const parts = skipSummaryParts(s);
  return parts.length ? `已跳过 ${parts.join("；")}` : "";
}

export function formatImportResult(r: { source: { nodes: unknown[] }; skip?: SkipSummary | null }): string {
  const skipped = formatSkipSummary(r.skip);
  return `导入完成：${r.source.nodes.length} 个节点${skipped ? `，${skipped}` : ""}`;
}
