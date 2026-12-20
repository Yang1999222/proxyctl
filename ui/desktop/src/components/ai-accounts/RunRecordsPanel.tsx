import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { api, type AIRunRecord } from "../../api";
import {
  isRunException,
  runRecordClock,
  runRecordEnv,
  runRecordResult,
} from "../../lib/aiRunRecords";

const POLL_INTERVAL_MS = 5000;

export function RunRecordsPanel() {
  const [records, setRecords] = useState<AIRunRecord[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [err, setErr] = useState("");
  const [exceptionsOnly, setExceptionsOnly] = useState(false);

  const fetchRecords = useCallback(async () => {
    try {
      const res = await api.aiAccountWorkbench();
      setRecords(Array.isArray(res.records) ? res.records : []);
      setErr("");
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setLoaded(true);
    }
  }, []);

  useEffect(() => {
    let active = true;
    void fetchRecords();
    const timer = window.setInterval(() => {
      if (active) void fetchRecords();
    }, POLL_INTERVAL_MS);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [fetchRecords]);

  const visible = useMemo(
    () => (exceptionsOnly ? records.filter(isRunException) : records),
    [exceptionsOnly, records],
  );

  return (
    <section aria-labelledby="ai-runlog-title">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <h2 id="ai-runlog-title" className="font-label-md text-label-md text-on-surface">
          本次会话
        </h2>
        <button
          type="button"
          onClick={() => setExceptionsOnly((value) => !value)}
          className="rounded-lg border border-outline-variant bg-surface-container-lowest px-3 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container"
        >
          {exceptionsOnly ? "查看全部" : "只看异常"}
        </button>
      </div>

      {err ? <p className="mb-3 font-body-sm text-body-sm text-danger">{err}</p> : null}

      {!loaded ? (
        <p className="py-6 font-body-sm text-body-sm text-on-surface-variant">加载运行记录…</p>
      ) : visible.length === 0 ? (
        <p className="rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-6 text-center font-body-sm text-body-sm text-on-surface-variant">
          {exceptionsOnly ? "本次会话没有异常记录。" : "本次会话还没有运行记录。"}
        </p>
      ) : (
        <ul className="divide-y divide-outline-variant rounded-xl border border-outline-variant bg-surface-container-lowest">
          {visible.map((item) => {
            const blocked = isRunException(item);
            return (
              <li key={item.id} className="flex items-start gap-3 px-4 py-3 font-body-sm text-body-sm">
                <time className="w-12 shrink-0 text-on-surface-variant">{runRecordClock(item.created_at)}</time>
                <span
                  className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${blocked ? "bg-danger" : "bg-secondary"}`}
                  aria-hidden="true"
                />
                <span className="min-w-0 text-on-surface">
                  {runRecordEnv(item)}
                  <span className="text-on-surface-variant"> · {runRecordResult(item)}</span>
                </span>
              </li>
            );
          })}
        </ul>
      )}

      <div className="mt-4">
        <Link
          to="/profiles"
          className="inline-flex rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container"
        >
          检查运行环境
        </Link>
      </div>

      <p className="mt-3 font-label-sm text-label-sm text-outline">记录不含凭据、邮箱、完整 IP 或本地路径。</p>
    </section>
  );
}
