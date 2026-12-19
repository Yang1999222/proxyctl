import type { NodeRow } from "../api";
import { delayTone, type StatusTone } from "../components/StatusBadge";

export function nodeRowStatus(
  row: NodeRow,
  opts: { alive: boolean; latency?: string; testing?: boolean },
): { tone: StatusTone; label: string } {
  if (opts.testing) return { tone: "busy", label: "测试中" };
  if (row.selected) {
    if (!opts.alive) return { tone: "warn", label: "待应用" };
    return { tone: "current", label: "当前使用" };
  }
  return delayTone(opts.latency, false);
}
