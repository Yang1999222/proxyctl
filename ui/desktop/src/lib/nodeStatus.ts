import type { NodeRow } from "../api";
import { delayTone, type StatusTone } from "../components/StatusBadge";

/** Five named node states used by badges and the nodes-page filter. */
export type NodeUiState = "current" | "pending" | "testing" | "timeout" | "untested";

/** Measured success that is not one of the five named states. */
export type NodeFilterState = NodeUiState | "ok";

export const NODE_STATE_FILTERS: { key: "ALL" | NodeUiState; label: string }[] = [
  { key: "ALL", label: "全部状态" },
  { key: "current", label: "当前使用" },
  { key: "pending", label: "待应用" },
  { key: "testing", label: "测试中" },
  { key: "timeout", label: "超时" },
  { key: "untested", label: "未测" },
];

export function nodeUiState(
  row: NodeRow,
  opts: { alive: boolean; latency?: string; testing?: boolean },
): { key: NodeFilterState; tone: StatusTone; label: string } {
  if (opts.testing) return { key: "testing", tone: "busy", label: "测试中…" };
  if (row.selected) {
    if (!opts.alive) return { key: "pending", tone: "warn", label: "已选 · 待应用" };
    return { key: "current", tone: "current", label: "当前使用（已生效）" };
  }
  const delay = delayTone(opts.latency, false);
  if (delay.label === "未测") return { key: "untested", ...delay };
  if (delay.label === "超时") return { key: "timeout", tone: "fail", label: "超时" };
  return { key: "ok", tone: "ok", label: "可用" };
}

export function nodeRowStatus(
  row: NodeRow,
  opts: { alive: boolean; latency?: string; testing?: boolean },
): { tone: StatusTone; label: string } {
  const st = nodeUiState(row, opts);
  return { tone: st.tone, label: st.label };
}

export function nodeMatchesStateFilter(
  row: NodeRow,
  filter: "ALL" | NodeUiState,
  opts: { alive: boolean; latency?: string; testing?: boolean },
): boolean {
  if (filter === "ALL") return true;
  return nodeUiState(row, opts).key === filter;
}
