import { FormEvent, forwardRef, useEffect, useId, useRef, useState } from "react";
import { PageHeader, StitchLayout } from "../components/StitchLayout";
import { api, type Source } from "../api";
import { formatSkipSummary, summarizeIssues } from "../lib/skipSummary";

function formatFetchVia(v?: string): string {
  if (!v || v === "route") return "经链路";
  if (v === "direct") return "直连";
  return v;
}

function formatKind(kind: string): string {
  if (kind === "subscription") return "订阅";
  if (kind === "local") return "文件";
  return kind;
}

function formatUpdated(at?: string): string {
  if (!at) return "—";
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}

function sourceSummaryLine(s: Source): string {
  const parts = [
    s.name,
    formatKind(s.kind),
    `${s.nodes.length} 个节点`,
  ];
  const skipped = formatSkipSummary(summarizeIssues(s.skipped));
  if (skipped) parts.push(skipped);
  parts.push(formatFetchVia(s.fetch_via));
  parts.push(formatUpdated(s.updated_at));
  return parts.join(" · ");
}

export function SourcesPage() {
  const [sources, setSources] = useState<Source[]>([]);
  const [err, setErr] = useState("");
  const [showAdd, setShowAdd] = useState(false);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [direct, setDirect] = useState(false);
  const [addInterval, setAddInterval] = useState(0);
  const [uriName, setUriName] = useState("");
  const [uri, setUri] = useState("");

  const addPanelRef = useRef<HTMLDivElement>(null);
  const addHeadingId = useId();

  async function load() {
    setErr("");
    try {
      setSources(await api.sources());
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  useEffect(() => {
    void load();
  }, []);

  function openAddPanel() {
    setShowAdd(true);
    requestAnimationFrame(() => {
      addPanelRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
    });
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!showAdd) return;
    setErr("");
    try {
      await api.addSource({
        name,
        url,
        direct,
        interval: addInterval > 0 ? addInterval : undefined,
      });
      setName("");
      setUrl("");
      setShowAdd(false);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex));
    }
  }

  return (
    <div>
      <StitchLayout
        icon="dns"
        title="来源"
        subtitle="订阅 URL、本地配置与代理链接；抓取结果以 Notion 数据库行展示（含跳过原因）。"
        actions={
          <button
            type="button"
            className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
            onClick={openAddPanel}
          >
            <span className="material-symbols-outlined text-[16px]">add</span>
            添加订阅
          </button>
        }
      >
        {err && (
          <p className="mb-4 rounded-xl border border-danger/40 bg-surface-container px-3 py-2 font-body-sm text-body-sm text-danger">
            {err}
          </p>
        )}

        <div className="border-t border-outline-variant">
          {sources.length === 0 ? (
            <p className="py-6 font-body-sm text-body-sm text-on-surface-variant">
              还没有来源。点击「添加订阅」或下方表单导入链接。
            </p>
          ) : (
            sources.map((s) => {
              const skipCount = s.skipped?.length ?? 0;
              const open = expanded[s.id] ?? false;
              const canExpand = skipCount > 0;
              return (
                <div key={s.id} className="border-b border-outline-variant py-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <button
                      type="button"
                      className={[
                        "flex min-w-0 flex-1 items-center gap-2.5 text-left font-body-md text-body-md text-on-surface",
                        canExpand ? "cursor-pointer" : "cursor-default",
                      ].join(" ")}
                      disabled={!canExpand}
                      onClick={() =>
                        canExpand &&
                        setExpanded((prev) => ({ ...prev, [s.id]: !open }))
                      }
                    >
                      {canExpand ? (
                        <span className="material-symbols-outlined text-[16px] text-on-surface-variant">
                          {open ? "expand_more" : "chevron_right"}
                        </span>
                      ) : (
                        <span className="w-4 shrink-0" aria-hidden />
                      )}
                      <span className="min-w-0 break-words">{sourceSummaryLine(s)}</span>
                    </button>
                    <div className="flex shrink-0 flex-wrap gap-2">
                      {s.url && (
                        <>
                          <select
                            className="rounded-lg border border-outline-variant bg-background px-2 py-1 font-label-md"
                            value={s.interval ?? 0}
                            onChange={(e) =>
                              void api
                                .setSourceInterval(s.id, Number(e.target.value))
                                .then(load)
                                .catch((x) => setErr(String(x)))
                            }
                            title="自动刷新间隔"
                          >
                            <option value={0}>不自动</option>
                            <option value={3600}>1h</option>
                            <option value={21600}>6h</option>
                            <option value={86400}>24h</option>
                          </select>
                          <button
                            type="button"
                            className="rounded-lg border border-outline-variant px-2 py-1 font-label-md text-label-md hover:bg-surface-container"
                            onClick={() =>
                              void api.updateSource(s.id, {}).then(load).catch((e) => setErr(String(e)))
                            }
                          >
                            更新
                          </button>
                        </>
                      )}
                      <button
                        type="button"
                        className="rounded-lg border border-outline-variant px-2 py-1 font-label-md text-label-md text-danger hover:bg-surface-container-high"
                        onClick={() =>
                          void api.removeSource(s.id).then(load).catch((e) => setErr(String(e)))
                        }
                      >
                        删除
                      </button>
                    </div>
                  </div>
                  {s.error && (
                    <p className="mt-2 pl-6 font-body-sm text-body-sm text-danger">上次更新失败：{s.error}</p>
                  )}
                  {open && skipCount > 0 && (
                    <ul className="mt-2.5 ml-6 flex flex-col gap-1.5 border-l border-outline-variant pl-3">
                      {s.skipped!.map((issue, i) => (
                        <li
                          key={`${s.id}-${issue.index ?? i}`}
                          className="font-mono-sm text-mono-sm text-on-surface-variant"
                        >
                          {issue.name || `#${issue.index ?? i}`}
                          {issue.type ? ` — ${issue.type}` : ""} — {issue.reason}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              );
            })
          )}
        </div>

        <AddFormsPanel
          ref={addPanelRef}
          show={showAdd}
          headingId={addHeadingId}
          name={name}
          setName={setName}
          url={url}
          setUrl={setUrl}
          direct={direct}
          setDirect={setDirect}
          addInterval={addInterval}
          setAddInterval={setAddInterval}
          uriName={uriName}
          setUriName={setUriName}
          uri={uri}
          setUri={setUri}
          onSubmit={onSubmit}
          onImportUri={(e) => {
            e.preventDefault();
            setErr("");
            void api
              .importURI(uriName, uri)
              .then(() => {
                setUriName("");
                setUri("");
                return load();
              })
              .catch((ex) => setErr(ex instanceof Error ? ex.message : String(ex)));
          }}
          onDismiss={() => setShowAdd(false)}
        />
      </StitchLayout>
    </div>
  );
}

type AddPanelProps = {
  show: boolean;
  headingId: string;
  name: string;
  setName: (v: string) => void;
  url: string;
  setUrl: (v: string) => void;
  direct: boolean;
  setDirect: (v: boolean) => void;
  addInterval: number;
  setAddInterval: (v: number) => void;
  uriName: string;
  setUriName: (v: string) => void;
  uri: string;
  setUri: (v: string) => void;
  onSubmit: (e: FormEvent) => void;
  onImportUri: (e: FormEvent) => void;
  onDismiss: () => void;
};

const AddFormsPanel = forwardRef<HTMLDivElement, AddPanelProps>(function AddFormsPanel(
  {
    show: showAdd,
    headingId,
    name,
    setName,
    url,
    setUrl,
    direct,
    setDirect,
    addInterval,
    setAddInterval,
    uriName,
    setUriName,
    uri,
    setUri,
    onSubmit,
    onImportUri,
    onDismiss,
  },
  ref,
) {
  return (
    <div ref={ref} className="mt-10 space-y-8">
      <PageHeader
        icon="add_circle"
        title={showAdd ? "添加订阅" : "更多导入方式"}
        subtitle={
          showAdd
            ? "新建远程订阅；抓取可走当前链路或直连。"
            : "展开「添加订阅」填写 URL，或使用代理链接导入单节点。"
        }
        actions={
          showAdd ? (
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={onDismiss}
            >
              收起
            </button>
          ) : null
        }
      />

      <section
        className={[
          "rounded-xl border border-outline-variant bg-surface-container-lowest p-5 transition-opacity",
          showAdd ? "opacity-100" : "opacity-90",
        ].join(" ")}
        aria-labelledby={headingId}
      >
        <h2 id={headingId} className="sr-only">
          添加订阅
        </h2>
        <form className="flex flex-col gap-3" onSubmit={onSubmit}>
          <label className="font-label-md text-label-md text-on-surface-variant">
            名称
            <input
              className="mt-1 w-full rounded-lg border border-outline-variant bg-background px-2.5 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required={showAdd}
            />
          </label>
          <label className="font-label-md text-label-md text-on-surface-variant">
            订阅 URL
            <input
              className="mt-1 w-full rounded-lg border border-outline-variant bg-background px-2.5 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              required={showAdd}
              type="url"
            />
          </label>
          <label className="flex items-center gap-2 font-body-md text-body-md">
            <input type="checkbox" checked={direct} onChange={(e) => setDirect(e.target.checked)} />
            直连抓取（不经当前链路）
          </label>
          <label className="font-label-md text-label-md text-on-surface-variant">
            自动刷新（需保持 serve 运行，最短 5 分钟）
            <select
              className="mt-1 block rounded-lg border border-outline-variant bg-background px-2 py-1.5 font-body-md"
              value={addInterval}
              onChange={(e) => setAddInterval(Number(e.target.value))}
            >
              <option value={0}>关闭</option>
              <option value={3600}>每 1 小时</option>
              <option value={21600}>每 6 小时</option>
              <option value={86400}>每 24 小时</option>
            </select>
          </label>
          <button
            type="submit"
            disabled={!showAdd}
            className="mt-1 w-fit rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-40"
          >
            添加并抓取
          </button>
        </form>
      </section>

      <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <h2 className="mb-1 font-headline-sm text-headline-sm">粘贴代理链接</h2>
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          住宅/跳板 SOCKS5（单节点，不经订阅列表）
        </p>
        <form className="flex flex-col gap-3" onSubmit={onImportUri}>
          <label className="font-label-md text-label-md text-on-surface-variant">
            名称
            <input
              className="mt-1 w-full rounded-lg border border-outline-variant bg-background px-2.5 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
              value={uriName}
              onChange={(e) => setUriName(e.target.value)}
              required
            />
          </label>
          <label className="font-label-md text-label-md text-on-surface-variant">
            socks5 / socks5h 链接
            <input
              className="mt-1 w-full rounded-lg border border-outline-variant bg-background px-2.5 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
              value={uri}
              onChange={(e) => setUri(e.target.value)}
              required
              placeholder="socks5h://user:pass@host:port"
              autoComplete="off"
            />
          </label>
          <button
            type="submit"
            className="mt-1 w-fit rounded-lg bg-secondary-container px-3.5 py-1.5 font-label-md text-label-md text-on-secondary hover:bg-secondary"
          >
            导入节点
          </button>
        </form>
      </section>
    </div>
  );
});