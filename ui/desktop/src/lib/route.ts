import type { NodeRow, RouteHop } from "../api";

export function formatRouteHopLabel(h: RouteHop, nodeRows: NodeRow[]): string {
  if (h.relay) {
    const src = nodeRows.find((r) => r.source_id === h.relay?.source_id);
    const name = src?.source_name ?? h.relay.source_id ?? "?";
    return `${h.relay.strategy} · ${name}`;
  }
  if (h.filter) {
    const p = [
      h.filter.tags?.join("|"),
      h.filter.region,
      h.filter.max_delay_ms ? `≤${h.filter.max_delay_ms}ms` : "",
    ].filter(Boolean);
    return `条件(${p.join(", ")})`;
  }
  if (h.node_id) {
    const row = nodeRows.find((r) => r.node.id === h.node_id);
    return row?.node.name ?? h.node_id;
  }
  return "—";
}

export function routeHasRelay(hops: RouteHop[] | undefined): boolean {
  return (hops ?? []).some((h) => !!h.relay);
}