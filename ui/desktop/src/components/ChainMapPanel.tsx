import type { ChainMapResponse } from "../api";

export function ChainMapPanel({ data }: { data: ChainMapResponse | null }) {
  if (!data || data.hop_count === 0) {
    return (
      <p className="font-body-sm text-body-sm text-on-surface-variant">
        当前无活跃 route；请在节点或链路页选定出口后 apply。
      </p>
    );
  }
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        {data.hops.map((h, i) => (
          <MotionHop key={h.node_id} hop={h} showArrow={i < data.hops.length - 1} />
        ))}
      </div>
      {data.active_chain_name && (
        <p className="font-body-sm text-body-sm text-on-surface-variant">
          命名链：{data.active_chain_name}
          {data.live_connections != null && ` · 活动连接 ${data.live_connections} 条`}
        </p>
      )}
      {data.connection_chain_samples && data.connection_chain_samples.length > 0 && (
        <ul className="space-y-1 font-mono-sm text-mono-sm text-on-surface-variant">
          {data.connection_chain_samples.map((s) => (
            <li key={s.chain.join("|")}>
              {(s.labeled ?? [])
                .map((l) => (l.kind === "node" && l.name ? l.name : l.mihomo))
                .join(" → ")}{" "}
              <span className="text-on-surface">×{s.count}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function MotionHop({
  hop,
  showArrow,
}: {
  hop: ChainMapResponse["hops"][0];
  showArrow: boolean;
}) {
  return (
    <>
      <div className="min-w-[120px] rounded-xl border border-outline-variant bg-surface-container-low px-3 py-2">
        <div className="font-label-md text-label-md text-on-surface-variant">{hop.role}</div>
        <div className="font-body-md text-body-md">{hop.name}</div>
        <div className="truncate font-mono-sm text-mono-sm text-on-surface-variant">{hop.mihomo_name}</div>
        <div className="font-body-sm text-body-sm text-on-surface-variant">
          {hop.source_name} · {hop.type}
        </div>
      </div>
      {showArrow && (
        <span className="material-symbols-outlined text-on-surface-variant" aria-hidden>
          arrow_forward
        </span>
      )}
    </>
  );
}