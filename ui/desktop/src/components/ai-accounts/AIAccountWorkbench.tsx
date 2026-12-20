import { useCallback, useEffect, useMemo, useState } from "react";
import { StatusBadge } from "../StatusBadge";
import { api, type AIRunRecord, type AIWorkbenchResponse } from "../../api";
import { platformLabel } from "./labels";

const POLL_INTERVAL_MS = 5000;

type WorkbenchTab = "workbench" | "records";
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

function kindTone(record: AIRunRecord): "ok" | "fail" | "warn" | "idle" {
  if (record.kind === "blocked_launch" || record.status === "blocked") return "fail";
  if (record.kind === "preflight" && record.status === "ok") return "ok";
  if (record.kind === "start") return "ok";
  return "idle";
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
  return `${Math.floor(hours / 24)} 天前`;
}

function recordMeta(record: AIRunRecord): string {
  return [record.account_name, record.profile_name, record.chain_name].filter(Boolean).join(" · ");
}

export function AIAccountWorkbench() {
  const [tab, setTab] = useState<WorkbenchTab>("workbench");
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

  const counts = useMemo(
    () => ({
      all: records.length,
      preflight: records.filter((item) => item.kind === "preflight").length,
      blocked: records.filter((item) => item.kind === "blocked_launch").length,
      start: records.filter((item) => item.kind === "start").length,
    }),
    [records],
  );

  return (
    <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-4" aria-labelledby="ai-workbench-title">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 id="ai-workbench-title" className="font-title-lg text-title-lg text-on-surface">
            工作台与运行记录
          </h2>
          <p className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">
            汇总本地账号与环境，并记录预检、拦截和启动事件。记录不含凭据、邮箱、完整 IP 或本地路径。
          </p>
        </div>
        <button
          type="button"
          onClick={() => void fetchWorkbench()}
          className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container"
        >
          刷新记录
        </button>
      </div>

      <div className="mb-4 flex flex-wrap items-center gap-3 border-b border-outline-variant pb-2">
        {(
          [
            ["workbench", "工作台"],
            ["records", "运行记录"],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            onClick={() => setTab(id)}
            className={[
              "border-b-2 px-1 pb-2 font-label-md text-label-md",
              tab === id ? "border-on-surface text-on-surface" : "border-transparent text-on-surface-variant",
            ].join(" ")}
          >
            {label}
          </button>
        ))}
      </div>

      {err ? (
        <p className="mb-3 font-body-sm text-body-sm text-danger">{err}</p>
      ) : null}

      {tab === "workbench" ? (
        <div>
          <div className="mb-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <SummaryCard label="已配置账号" value={data ? String(data.account_count) : "—"} hint={data ? `${data.running_count} 运行中` : "加载中"} />
            <SummaryCard label="绑定环境" value={data ? String(data.bound_count) : "—"} hint="已关联隔离环境的账号" />
            <SummaryCard label="需处理" value={data ? String(data.attention_count) : "—"} hint="未绑定、待验证或已拦截" />
            <SummaryCard label="本地隔离环境" value={data ? String(data.profile_count) : "—"} hint="本机已创建的环境数" />
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            <div className="rounded-lg border border-outline-variant p-3">
              <h3 className="font-label-md text-label-md text-on-surface">常用账号</h3>
              {(data?.frequent_accounts ?? []).length === 0 ? (
                <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">还没有预检或启动记录。</p>
              ) : (
                <ul className="mt-2 space-y-2">
                  {(data?.frequent_accounts ?? []).map((item) => (
                    <li key={item.id} className="flex items-center justify-between gap-2 font-body-sm text-body-sm">
                      <span>
                        {item.name}
                        <span className="ml-1 text-on-surface-variant">{platformLabel(item.platform ?? "")}</span>
                      </span>
                      <span className="text-on-surface-variant">{item.event_count} 次</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
            <div className="rounded-lg border border-outline-variant p-3">
              <h3 className="font-label-md text-label-md text-on-surface">最近事件</h3>
              {(data?.recent_records ?? []).length === 0 ? (
                <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">预检、拦截或启动后会出现在这里。</p>
              ) : (
                <ul className="mt-2 space-y-2">
                  {(data?.recent_records ?? []).map((item) => (
                    <li key={item.id}>
                      <button
                        type="button"
                        onClick={() => setDetail(item)}
                        className="flex w-full items-start justify-between gap-2 text-left font-body-sm text-body-sm hover:opacity-80"
                      >
                        <span>
                          <span className="font-medium text-on-surface">{item.title}</span>
                          <span className="mt-0.5 block text-on-surface-variant">{recordMeta(item)}</span>
                        </span>
                        <span className="shrink-0 text-on-surface-variant">{relativeTime(item.created_at)}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </div>
        </div>
      ) : (
        <div>
          <div className="mb-3 flex flex-wrap items-center gap-2">
            {(
              [
                ["all", `全部记录 ${counts.all}`],
                ["blocked_launch", `拦截 ${counts.blocked}`],
                ["preflight", `预检 ${counts.preflight}`],
                ["start", `启动 ${counts.start}`],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                onClick={() => setFilter(id)}
                className={[
                  "rounded-full border px-2.5 py-1 font-label-sm text-label-sm",
                  filter === id
                    ? "border-on-surface bg-surface-container text-on-surface"
                    : "border-outline-variant text-on-surface-variant",
                ].join(" ")}
              >
                {label}
              </button>
            ))}
            <span className="ml-auto font-label-sm text-label-sm text-outline">共 {filtered.length} 条本地事件</span>
          </div>
          {filtered.length === 0 ? (
            <p className="py-6 text-center font-body-sm text-body-sm text-on-surface-variant">还没有本地运行记录。</p>
          ) : (
            <ul className="divide-y divide-outline-variant rounded-lg border border-outline-variant">
              {filtered.map((item) => (
                <li key={item.id} className="flex flex-wrap items-start justify-between gap-3 px-3 py-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <StatusBadge tone={kindTone(item)} label={kindLabel(item.kind)} />
                      <span className="font-medium text-on-surface">{item.title}</span>
                    </div>
                    <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{recordMeta(item) || "本地事件"}</p>
                    {item.reason ? (
                      <p className="mt-0.5 font-label-sm text-label-sm text-outline">{item.reason}</p>
                    ) : null}
                  </div>
                  <div className="flex items-center gap-2">
                    <span className="font-label-sm text-label-sm text-on-surface-variant">{relativeTime(item.created_at)}</span>
                    <button
                      type="button"
                      onClick={() => setDetail(item)}
                      className="rounded-lg border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
                    >
                      查看详情
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}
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

function SummaryCard({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="rounded-lg border border-outline-variant bg-surface-container-low px-3 py-3">
      <div className="font-label-sm text-label-sm text-on-surface-variant">{label}</div>
      <div className="mt-1 font-title-lg text-title-lg text-on-surface">{value}</div>
      <div className="mt-0.5 font-label-sm text-label-sm text-outline">{hint}</div>
    </div>
  );
}
