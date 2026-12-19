import { formatCoreVersion } from "../lib/format";

export function PowerCard({
  alive,
  busy,
  version,
  revision,
  onStart,
  onStop,
}: {
  alive: boolean;
  busy: boolean;
  version?: string;
  revision?: number;
  onStart: () => void;
  onStop: () => void;
}) {
  const ver = formatCoreVersion(version);
  return (
    <section className="mb-8 rounded-xl border border-outline-variant bg-surface-container-low p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="font-label-md text-label-md text-on-surface-variant">系统状态</p>
          <p className="mt-1 flex items-center gap-2 font-headline-md text-headline-md text-on-surface">
            <span
              className={`h-2.5 w-2.5 rounded-full ${alive ? "bg-secondary" : "bg-outline"}`}
            />
            {alive ? "核心运行中" : "核心已停止"}
          </p>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
            {ver ? `版本 ${ver}` : "—"}
            {revision != null && ` · revision ${revision}`}
          </p>
        </div>
        <button
          type="button"
          disabled={busy}
          onClick={() => (alive ? onStop() : onStart())}
          className={[
            "min-w-[120px] rounded-lg px-4 py-2.5 font-label-md text-label-md transition-colors disabled:opacity-40",
            alive
              ? "border border-outline-variant bg-surface text-on-surface hover:bg-surface-container"
              : "bg-primary-container text-on-primary hover:bg-primary",
          ].join(" ")}
        >
          {alive ? "停止核心" : "启动核心"}
        </button>
      </div>
    </section>
  );
}
