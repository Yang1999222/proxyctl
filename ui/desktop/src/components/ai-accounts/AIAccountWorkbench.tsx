import { useCallback, useEffect, useMemo, useState } from "react";
import { StatusBadge } from "../StatusBadge";
import { api, type AIAccountView, type AIRunRecord, type AIWorkbenchResponse } from "../../api";
import { accountTitle, launchLabel, primaryAction, statusBadge } from "./labels";

const POLL_INTERVAL_MS = 5000;

type RecordFilter = "all" | "preflight" | "blocked_launch" | "start";

function kindLabel(kind: string): string {
  switch (kind) {
    case "preflight":
      return "预检";
    case "blocked_launch":
      return "拦截";
    case "start":
      return "启动";
    default:
      return "记录";
  }
}

function resultLabel(record: AIRunRecord): string {
  if (record.kind === "blocked_launch" || record.status === "blocked") {
    if (record.kind === "blocked_launch") return "启动已拦截 (REJECT)";
    return record.title || "已拦截";
  }
  if (record.kind === "preflight" && record.status === "ok") return "预检通过";
  if (record.kind === "start") return "独立浏览器已启动";
  return record.title || kindLabel(record.kind);
}

function kindTone(record: AIRunRecord): "ok" | "fail" | "warn" | "idle" {
  if (record.kind === "blocked_launch" || record.status === "blocked") return "fail";
  if (record.kind === "preflight" && record.status === "ok") return "ok";
  if (record.kind === "start") return "ok";
  return "idle";
}

function eventIcon(record: AIRunRecord): string {
  if (record.kind === "blocked_launch" || record.status === "blocked") return "schedule";
  if (record.kind === "start") return "play_circle";
  return "check_circle";
}

function relativeTime(iso: string): string {
  const at = Date.parse(iso);
  if (Number.isNaN(at)) return "—";
  const delta = Math.max(0, Date.now() - at);
  const minutes = Math.floor(delta / 60000);
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days === 1) {
    const d = new Date(at);
    return `昨天 ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  }
  return `${days} 天前`;
}

function envLabel(record: AIRunRecord, account?: AIAccountView): string {
  const profile = record.profile_name || account?.profile_name || "未绑定";
  const method = account ? launchLabel(account.launch_method) : "";
  return method ? `${profile} · ${method}` : profile;
}

export type WorkbenchActions = {
  accounts: AIAccountView[];
  busyById: Record<string, string>;
  onView: (account: AIAccountView) => void;
  onLaunch: (account: AIAccountView) => void;
  onCheckCompat: () => void;
  onBind: (account: AIAccountView) => void;
  onBlocked: (account: AIAccountView) => void;
};

export function AIAccountWorkbench({
  mode,
  actions,
}: {
  mode: "workbench" | "records";
  actions: WorkbenchActions;
}) {
  const [filter, setFilter] = useState<RecordFilter>("all");
  const [data, setData] = useState<AIWorkbenchResponse | null>(null);
  const [err, setErr] = useState("");
  const [detail, setDetail] = useState<AIRunRecord | null>(null);

  const fetchWorkbench = useCallback(async () => {
    try {
      const res = await api.aiAccountWorkbench();
      setData(res);
      setErr("");
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    }
  }, []);

  useEffect(() => {
    let active = true;
    void fetchWorkbench();
    const timer = window.setInterval(() => {
      if (active) void fetchWorkbench();
    }, POLL_INTERVAL_MS);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [fetchWorkbench]);

  useEffect(() => {
    if (!detail) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setDetail(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [detail]);

  const records = data?.records ?? [];
  const filtered = useMemo(() => {
    if (filter === "all") return records;
    return records.filter((item) => item.kind === filter);
  }, [records, filter]);

  const accountById = useMemo(() => {
    const map = new Map<string, AIAccountView>();
    for (const account of actions.accounts) map.set(account.id, account);
    return map;
  }, [actions.accounts]);

  const cards = useMemo(() => {
    const frequent = data?.frequent_accounts ?? [];
    if (frequent.length > 0) {
      return frequent
        .map((item) => accountById.get(item.id))
        .filter((item): item is AIAccountView => !!item)
        .slice(0, 3);
    }
    return actions.accounts.slice(0, 3);
  }, [accountById, actions.accounts, data?.frequent_accounts]);

  return (
    <section aria-labelledby={mode === "workbench" ? "ai-workbench-title" : "ai-runlog-title"}>
      <h2 id={mode === "workbench" ? "ai-workbench-title" : "ai-runlog-title"} className="sr-only">
        {mode === "workbench" ? "工作台" : "运行记录"}
      </h2>

      {err ? <p className="mb-3 font-body-sm text-body-sm text-danger">{err}</p> : null}

      {mode === "workbench" ? (
        <div>
          <div className="mb-5 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <SummaryCard label="已配置账号" value={data ? String(data.account_count) : "—"} />
            <SummaryCard label="绑定环境" value={data ? String(data.bound_count) : "—"} />
            <SummaryCard label="需处理" value={data ? String(data.attention_count) : "—"} />
            <SummaryCard label="本地隔离环境" value={data ? String(data.profile_count) : "—"} />
          </div>

          <h3 className="mb-2 font-label-md text-label-md text-on-surface">常用账号</h3>
          {cards.length === 0 ? (
            <p className="mb-5 font-body-sm text-body-sm text-on-surface-variant">还没有预检或启动记录。</p>
          ) : (
            <div className="mb-5 grid gap-3 lg:grid-cols-3">
              {cards.map((account) => {
                const badge = statusBadge(account);
                const action = primaryAction(account);
                const busy = actions.busyById[account.id] ?? "";
                return (
                  <article key={account.id} className="flex flex-col rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="font-label-md text-label-md text-on-surface">{accountTitle(account)}</div>
                        <div className="mt-1 font-label-sm text-label-sm text-on-surface-variant">
                          {account.profile_bound ? account.profile_name || "已绑定" : "未绑定"} · {launchLabel(account.launch_method)}
                        </div>
                      </div>
                      <StatusBadge tone={badge.tone} label={badge.label} />
                    </div>
                    <div className="mt-4 flex justify-end">
                      <WorkbenchCardButton
                        account={account}
                        actionId={action.id}
                        label={action.label}
                        busy={busy}
                        actions={actions}
                      />
                    </div>
                  </article>
                );
              })}
            </div>
          )}

          <h3 className="mb-2 font-label-md text-label-md text-on-surface">最近事件</h3>
          {(data?.recent_records ?? []).length === 0 ? (
            <p className="font-body-sm text-body-sm text-on-surface-variant">预检、拦截或启动后会出现在这里。</p>
          ) : (
            <ul className="divide-y divide-outline-variant rounded-xl border border-outline-variant bg-surface-container-lowest">
              {(data?.recent_records ?? []).map((item) => (
                <li key={item.id}>
                  <button
                    type="button"
                    onClick={() => setDetail(item)}
                    className="flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left font-body-sm text-body-sm hover:bg-surface-container-low"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span className="material-symbols-outlined text-[18px] text-on-surface-variant" aria-hidden="true">
                        {eventIcon(item)}
                      </span>
                      <span className="truncate text-on-surface">{item.title}</span>
                    </span>
                    <span className="shrink-0 text-on-surface-variant">{relativeTime(item.created_at)}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
          <p className="mt-3 font-label-sm text-label-sm text-outline">记录不含凭据、邮箱、完整 IP 或本地路径</p>
        </div>
      ) : (
        <div>
          <div className="mb-3 flex flex-wrap items-center gap-2">
            {(
              [
                ["all", "全部记录"],
                ["blocked_launch", "拦截"],
                ["preflight", "预检"],
                ["start", "启动"],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                onClick={() => setFilter(id)}
                className={[
                  "rounded-full px-3 py-1 font-label-sm text-label-sm",
                  filter === id
                    ? "bg-secondary text-on-primary"
                    : "border border-outline-variant text-on-surface-variant hover:bg-surface-container",
                ].join(" ")}
              >
                {label}
              </button>
            ))}
          </div>
          {filtered.length === 0 ? (
            <p className="py-6 text-center font-body-sm text-body-sm text-on-surface-variant">还没有本地运行记录。</p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-outline-variant">
              <table className="w-full min-w-[40rem] text-left font-body-sm text-body-sm">
                <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
                  <tr>
                    <th className="px-3 py-2">时间</th>
                    <th className="px-3 py-2">账号</th>
                    <th className="px-3 py-2">环境</th>
                    <th className="px-3 py-2">结果</th>
                    <th className="px-3 py-2">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-outline-variant bg-surface-container-lowest">
                  {filtered.map((item) => {
                    const account = item.account_id ? accountById.get(item.account_id) : undefined;
                    return (
                      <tr key={item.id}>
                        <td className="px-3 py-2 text-on-surface-variant">{relativeTime(item.created_at)}</td>
                        <td className="px-3 py-2">{account ? accountTitle(account) : item.account_name || "—"}</td>
                        <td className="px-3 py-2">{envLabel(item, account)}</td>
                        <td className="px-3 py-2">
                          <StatusBadge tone={kindTone(item)} label={resultLabel(item)} />
                        </td>
                        <td className="px-3 py-2">
                          <button
                            type="button"
                            onClick={() => setDetail(item)}
                            className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                          >
                            查看详情
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          <section className="mt-4 rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3">
            <div className="flex items-start gap-2">
              <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
                info
              </span>
              <p className="font-body-sm text-body-sm text-on-surface-variant">记录不含凭据、邮箱、完整 IP 或本地路径。</p>
            </div>
          </section>
        </div>
      )}

      {detail ? (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="ai-run-detail-title"
          onClick={() => setDetail(null)}
        >
          <div
            className="w-full max-w-md rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
            onClick={(event) => event.stopPropagation()}
          >
            <h3 id="ai-run-detail-title" className="font-title-lg text-title-lg text-on-surface">
              {detail.title}
            </h3>
            <dl className="mt-3 space-y-2 font-body-sm text-body-sm">
              <div>
                <dt className="text-on-surface-variant">类型</dt>
                <dd>{kindLabel(detail.kind)}</dd>
              </div>
              <div>
                <dt className="text-on-surface-variant">账号</dt>
                <dd>{detail.account_name || "—"}</dd>
              </div>
              <div>
                <dt className="text-on-surface-variant">环境</dt>
                <dd>{detail.profile_name || "未绑定"}</dd>
              </div>
              <div>
                <dt className="text-on-surface-variant">链路</dt>
                <dd>{detail.chain_name || "—"}</dd>
              </div>
              <div>
                <dt className="text-on-surface-variant">说明</dt>
                <dd>{detail.reason || "无额外说明"}</dd>
              </div>
            </dl>
            <div className="mt-4 flex justify-end">
              <button
                type="button"
                onClick={() => setDetail(null)}
                className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md"
              >
                关闭
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </section>
  );
}

function SummaryCard({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
      <div className="font-label-sm text-label-sm text-on-surface-variant">{label}</div>
      <div className="mt-1 font-headline-sm text-headline-sm text-on-surface">{value}</div>
    </div>
  );
}

function WorkbenchCardButton({
  account,
  actionId,
  label,
  busy,
  actions,
}: {
  account: AIAccountView;
  actionId: ReturnType<typeof primaryAction>["id"];
  label: string;
  busy: string;
  actions: WorkbenchActions;
}) {
  const filled = actionId === "preflight";
  const className = filled
    ? "rounded-lg bg-primary-container px-2.5 py-1 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-50"
    : "rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container disabled:opacity-50";
  return (
    <button
      type="button"
      disabled={!!busy}
      className={className}
      onClick={() => {
        if (actionId === "preflight") actions.onLaunch(account);
        else if (actionId === "compat") actions.onCheckCompat();
        else if (actionId === "bind") actions.onBind(account);
        else if (actionId === "blocked") actions.onBlocked(account);
        else if (actionId === "view") actions.onView(account);
        else actions.onBind(account);
      }}
    >
      {busy === "launch" ? "启动中…" : label}
    </button>
  );
}
