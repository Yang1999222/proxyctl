import type { NodeRow } from "../api";
import { delayTone } from "../components/StatusBadge";
import { regionForNodeName } from "./region";

export type NodeSortKey = "region" | "delay" | "name" | "source";

export const NODE_SORT_OPTIONS: { key: NodeSortKey; label: string }[] = [
  { key: "delay", label: "延迟从低到高" },
  { key: "region", label: "默认（人工地区）" },
  { key: "name", label: "名称" },
  { key: "source", label: "来源" },
];

const FAIL_DELAY_RANK = 1_000_000_000;
const UNTESTED_DELAY_RANK = 1_000_000_001;

/** Parse a displayed latency label into milliseconds. Null if untested or failed. */
export function parseDelayMs(latency?: string): number | null {
  if (!latency) return null;
  const trimmed = latency.trim();
  if (!trimmed || trimmed === "未测速" || trimmed === "未测") return null;
  if (delayTone(trimmed, false).tone === "fail") return null;
  const m = /^(\d+(?:\.\d+)?)\s*ms$/i.exec(trimmed);
  if (m) return Number(m[1]);
  const n = Number(trimmed);
  if (Number.isFinite(n) && n > 0) return n;
  return null;
}

function delayRank(latency?: string): number {
  const ms = parseDelayMs(latency);
  if (ms != null) return ms;
  if (latency && delayTone(latency, false).tone === "fail") return FAIL_DELAY_RANK;
  return UNTESTED_DELAY_RANK;
}

export function sortNodeRows(
  rows: NodeRow[],
  sort: NodeSortKey,
  latencies: Record<string, string>,
): NodeRow[] {
  const copy = [...rows];
  copy.sort((a, b) => {
    if (sort === "region") {
      const byRegion = regionForNodeName(a.node.name).label.localeCompare(
        regionForNodeName(b.node.name).label,
        "zh",
      );
      return byRegion !== 0 ? byRegion : a.node.name.localeCompare(b.node.name, "zh");
    }
    if (sort === "name") {
      return a.node.name.localeCompare(b.node.name, "zh");
    }
    if (sort === "source") {
      const bySource = a.source_name.localeCompare(b.source_name, "zh");
      return bySource !== 0 ? bySource : a.node.name.localeCompare(b.node.name, "zh");
    }
    const byDelay = delayRank(latencies[a.node.id]) - delayRank(latencies[b.node.id]);
    return byDelay !== 0 ? byDelay : a.node.name.localeCompare(b.node.name, "zh");
  });
  return copy;
}
