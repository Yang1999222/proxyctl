import { FormEvent, forwardRef, useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { PageHeader, StitchLayout } from "../components/StitchLayout";
import { SecretLinkField } from "../components/SecretLinkField";
import { StatusBadge } from "../components/StatusBadge";
import { api, type Source } from "../api";
import { formatSkipSummary, groupSkipDetails, summarizeIssues } from "../lib/skipSummary";

function formatFetchVia(v?: string): string {
  if (!v || v === "route") return "经链路";
  if (v === "direct") return "直连";
  return v;
}

function formatKind(kind: string): string {
  if (kind === "subscription" || kind === "url") return "订阅 · 已脱敏";
  if (kind === "local" || kind === "file") return "本地文件";
  return kind;
}

function formatUpdated(at?: string): string {
  if (!at) return "—";
  const d = new Date(at);
  if (Number.isNaN(d.getTime())) return "—";
  const pad = (n: number) => String(n).padStart(2, "0");
  const clock = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const now = new Date();
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const startThat = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const dayMs = 24 * 60 * 60 * 1000;
  if (startThat === startToday) return clock;
  if (startThat === startToday - dayMs) return `昨天 ${clock}`;
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${clock}`;
}

function formatNodeCount(s: Source): string {
  const n = s.nodes.length;
  const skipped = s.skipped?.length ?? 0;
  if (skipped > 0) return `${n}（跳过 ${skipped}）`;
  return String(n);
}

function sourceHint(s: Source): string {
  if (s.kind === "url") return "订阅链接已隐藏";
  return "本地文件 · 路径已隐藏";
}

function shortenError(error: string): string {
  const raw = error.trim().replace(/^订阅下载失败：/, "");
  if (!raw) return "抓取失败";
  return raw.length > 24 ? `${raw.slice(0, 24)}…` : raw;
}

function sourceStatus(
  s: Source,
  updating: boolean,
): { tone: "ok" | "warn" | "busy" | "fail"; label: string } {
  if (updating) return { tone: "busy", label: "刷新中" };
  if (s.error) {
    const keep = s.nodes.length > 0 ? "保留上次缓存，" : "";
    return {
      tone: "fail",
      label: `刷新失败：${shortenError(s.error)}，${keep}不回退直连`,
    };
  }
  const skipped = s.skipped?.length ?? 0;
  if (skipped > 0) {
    return { tone: "warn", label: `部分跳过 ${skipped}` };
  }
  if (s.nodes.length === 0) {
    return { tone: "warn", label: "格式不支持：未检测到有效节点" };
  }
  return { tone: "ok", label: "已导入" };
}

function skipTotals(sources: Source[]): { skipped: number; duplicate: number } {
  let skipped = 0;
  let duplicate = 0;
  for (const s of sources) {
    skipped += s.skipped?.length ?? 0;
    duplicate += summarizeIssues(s.skipped)?.duplicate ?? 0;
  }
  return { skipped, duplicate };
}

const rowActionClass =
  "font-label-md text-label-md text-on-surface-variant transition-colors hover:text-on-surface disabled:opacity-40";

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
  const [updating, setUpdating] = useState<Record<string, boolean>>({});
  const [editing, setEditing] = useState<Source | null>(null);
  const [editName, setEditName] = useState("");
  const [editUrl, setEditUrl] = useState("");
  const [editDirect, setEditDirect] = useState(false);
  const [editInterval, setEditInterval] = useState(0);
  const [editErr, setEditErr] = useState("");
  const [savingEdit, setSavingEdit] = useState(false);
  const [refreshingAll, setRefreshingAll] = useState(false);

  const addPanelRef = useRef<HTMLDivElement>(null);
  const addHeadingId = useId();
  const editHeadingId = useId();

  async function load() {
    try {
      setSources(await api.sources());
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  useEffect(() => {
    void load();
  }, []);

  async function refreshSource(id: string) {
    setUpdating((p) => ({ ...p, [id]: true }));
    setErr("");
    try {
      await api.updateSource(id, {});
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setUpdating((p) => ({ ...p, [id]: false }));
      await load();
    }
  }

  async function refreshAll() {
    setRefreshingAll(true);
    setErr("");
    try {
      const result = await api.refreshAllSources();
      const failed = (result.refreshed ?? []).filter((item) => !item.ok);
      if (failed.length > 0) {
        setErr(`有 ${failed.length} 个来源刷新失败，已保留上次节点，未改用直连。`);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setRefreshingAll(false);
      await load();
    }
  }

  function openAddPanel() {
    setShowAdd(true);
    requestAnimationFrame(() => {
      addPanelRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
    });
  }

  function openEdit(source: Source) {
    setEditing(source);
    setEditName(source.name);
    setEditUrl("");
    setEditDirect(source.fetch_via === "direct");
    setEditInterval(source.interval ?? 0);
    setEditErr("");
  }

  async function onSaveEdit(e: FormEvent) {
    e.preventDefault();
    if (!editing) return;
    setEditErr("");
    setSavingEdit(true);
    try {
      const body: { name: string; url?: string; direct?: boolean; insecure_http?: boolean } = {
        name: editName,
      };
      if (editing.kind === "url") {
        const nextUrl = editUrl.trim();
        if (nextUrl) {
          body.url = nextUrl;
          if (nextUrl.toLowerCase().startsWith("http://")) {
            body.insecure_http = true;
          }
        }
        body.direct = editDirect;
      }
      await api.editSource(editing.id, body);
      if (editing.kind === "url" && editInterval !== (editing.interval ?? 0)) {
        await api.setSourceInterval(editing.id, editInterval);
      }
      setEditing(null);
      await load();
    } catch (ex) {
      setEditErr(ex instanceof Error ? ex.message : String(ex));
    } finally {
      setSavingEdit(false);
    }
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

  const nodeTotal = sources.reduce((sum, s) => sum + s.nodes.length, 0);
  const skips = skipTotals(sources);
  const skipPhrase =
    skips.duplicate > 0
      ? `跳过 ${skips.duplicate} 个重复项`
      : skips.skipped > 0
        ? `跳过 ${skips.skipped} 个`
        : "";

  return (
    <div>
      <StitchLayout
        icon="dns"
        title="来源"
        subtitle={`已导入 ${nodeTotal} 个节点${skipPhrase ? `，${skipPhrase}` : ""} · ${sources.length} 个来源 · 共 ${nodeTotal} 个可用节点`}
        actions={
          <>
            <button
              type="button"
              disabled={refreshingAll || sources.every((s) => s.kind !== "url")}
              className="inline-flex items-center gap-1.5 rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container disabled:opacity-40"
              onClick={() => void refreshAll()}
            >
              <span className="material-symbols-outlined text-[16px]">refresh</span>
              {refreshingAll ? "刷新中…" : "全部刷新"}
            </button>
            <button
              type="button"
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary-container px-3 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
              onClick={openAddPanel}
            >
              <span className="material-symbols-outlined text-[16px]">add</span>
              添加订阅
            </button>
          </>
        }
      >
        {err && (
          <p className="mb-4 rounded-xl border border-danger/40 bg-surface-container px-3 py-2 font-body-sm text-body-sm text-danger">
            {err}
          </p>
        )}

        {sources.length === 0 ? (
          <p className="py-6 font-body-sm text-body-sm text-on-surface-variant">
            还没有来源。点击「添加订阅」导入订阅地址、本地 YAML 或代理链接。
          </p>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-outline-variant bg-surface-container-lowest">
            <table className="w-full min-w-[52rem] text-left font-body-sm text-body-sm">
              <thead className="border-b border-outline-variant bg-surface-container-low font-label-md text-label-md text-on-surface-variant">
                <tr>
                  <th className="px-4 py-2.5 font-medium">名称</th>
                  <th className="px-3 py-2.5 font-medium">类型</th>
                  <th className="px-3 py-2.5 font-medium">节点</th>
                  <th className="px-3 py-2.5 font-medium">最近刷新</th>
                  <th className="px-3 py-2.5 font-medium">状态</th>
                  <th className="px-4 py-2.5 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant">
                {sources.map((s) => {
                  const skipCount = s.skipped?.length ?? 0;
                  const open = expanded[s.id] ?? false;
                  const canExpand = skipCount > 0 || !!s.error;
                  const st = sourceStatus(s, !!updating[s.id]);
                  return (
                    <SourceTableRows
                      key={s.id}
                      source={s}
                      status={st}
                      open={open}
                      canExpand={canExpand}
                      updating={!!updating[s.id]}
                      onToggle={() =>
                        canExpand && setExpanded((prev) => ({ ...prev, [s.id]: !open }))
                      }
                      onUpdate={() => void refreshSource(s.id)}
                      onEdit={() => openEdit(s)}
                      onRemove={() =>
                        void api.removeSource(s.id).then(load).catch((e) => setErr(String(e)))
                      }
                    />
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        <p className="mt-4 flex items-start gap-2 rounded-xl border border-outline-variant bg-surface-container-low px-3 py-2.5 font-body-sm text-body-sm text-on-surface-variant">
          <span className="material-symbols-outlined mt-0.5 text-[16px] text-on-surface-variant">info</span>
          <span>
            点击「添加订阅」导入订阅地址、本地 YAML 或代理链接。所有订阅地址默认脱敏展示，仅保存在本地。
            刷新失败时保留上次可用节点，不会自动改用直连。{" "}
            <Link className="text-secondary underline" to="/nodes">
              前往节点
            </Link>
          </span>
        </p>

        {showAdd ? (
          <AddFormsPanel
            ref={addPanelRef}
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
                  setShowAdd(false);
                  return load();
                })
                .catch((ex) => setErr(ex instanceof Error ? ex.message : String(ex)));
            }}
            onDismiss={() => setShowAdd(false)}
          />
        ) : null}

        <EditSourceModal
          source={editing}
          headingId={editHeadingId}
          name={editName}
          setName={setEditName}
          url={editUrl}
          setUrl={setEditUrl}
          direct={editDirect}
          setDirect={setEditDirect}
          interval={editInterval}
          setIntervalValue={setEditInterval}
          saving={savingEdit}
          error={editErr}
          onSubmit={onSaveEdit}
          onClose={() => {
            if (!savingEdit) {
              setEditing(null);
              setEditErr("");
            }
          }}
        />
      </StitchLayout>
    </div>
  );
}

function SourceTableRows({
  source: s,
  status,
  open,
  canExpand,
  updating,
  onToggle,
  onUpdate,
  onEdit,
  onRemove,
}: {
  source: Source;
  status: { tone: "ok" | "warn" | "busy" | "fail"; label: string };
  open: boolean;
  canExpand: boolean;
  updating: boolean;
  onToggle: () => void;
  onUpdate: () => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const skipCount = s.skipped?.length ?? 0;
  return (
    <>
      <tr className="align-top hover:bg-surface-container-low/80">
        <td className="px-4 py-3">
          <button
            type="button"
            className="inline-flex items-center gap-1 text-left font-medium text-on-surface"
            disabled={!canExpand}
            onClick={onToggle}
          >
            {canExpand ? (
              <span className="material-symbols-outlined text-[16px] text-on-surface-variant">
                {open ? "expand_more" : "chevron_right"}
              </span>
            ) : null}
            {s.name}
          </button>
          <p className={`mt-0.5 font-mono-sm text-mono-sm text-on-surface-variant ${canExpand ? "pl-5" : ""}`}>
            {sourceHint(s)}
          </p>
        </td>
        <td className="whitespace-nowrap px-3 py-3">
          <span className="inline-flex rounded-md bg-surface-container px-2 py-0.5 font-label-sm text-label-sm text-on-surface-variant">
            {formatKind(s.kind)}
          </span>
        </td>
        <td className="whitespace-nowrap px-3 py-3 tabular-nums">{formatNodeCount(s)}</td>
        <td className="whitespace-nowrap px-3 py-3 font-mono-sm text-mono-sm text-on-surface-variant">
          {formatUpdated(s.updated_at)}
        </td>
        <td className="min-w-[14rem] px-3 py-3">
          <StatusBadge tone={status.tone} label={status.label} />
        </td>
        <td className="whitespace-nowrap px-4 py-3">
          <div className="flex flex-nowrap justify-end gap-3">
            {canExpand ? (
              <button type="button" className={rowActionClass} onClick={onToggle}>
                查看明细
              </button>
            ) : null}
            {s.kind === "url" && (
              <button type="button" disabled={updating} className={rowActionClass} onClick={onUpdate}>
                {s.error ? "重试" : "刷新"}
              </button>
            )}
            <button type="button" className={rowActionClass} onClick={onEdit}>
              编辑
            </button>
            <button type="button" className={rowActionClass} onClick={onRemove}>
              移除
            </button>
          </div>
        </td>
      </tr>
      {open && (
        <tr>
          <td colSpan={6} className="bg-surface-container-low px-6 py-3">
            <div className="flex flex-col gap-3">
              {s.kind === "url" ? (
                <p className="font-body-sm text-body-sm text-on-surface-variant">
                  抓取方式：{formatFetchVia(s.fetch_via)}
                  {s.interval ? ` · 自动刷新每 ${Math.round(s.interval / 3600) || 1} 小时` : " · 不自动刷新"}
                  。刷新失败沿用该方式，不会改用直连。
                </p>
              ) : null}
              {s.error ? (
                <p className="font-body-sm text-body-sm text-danger">
                  {s.error}
                  {s.nodes.length > 0 ? ` 已保留上次 ${s.nodes.length} 个节点。` : " 没有可保留的上次节点。"}
                  不回退直连。
                </p>
              ) : null}
              {skipCount > 0 ? (
                groupSkipDetails(s.skipped).map((group) => (
                  <section key={`${s.id}-${group.key}`}>
                    <h3 className="mb-1 font-label-md text-label-md text-on-surface">{group.title}</h3>
                    <ul className="flex flex-col gap-1.5">
                      {group.items.map((issue, i) => (
                        <li
                          key={`${s.id}-${group.key}-${issue.index ?? i}`}
                          className="font-mono-sm text-mono-sm text-on-surface-variant"
                        >
                          {issue.name || `#${issue.index ?? i}`}
                          {issue.type ? ` — ${issue.type}` : ""} — {issue.reason}
                        </li>
                      ))}
                    </ul>
                  </section>
                ))
              ) : skipCount === 0 && !s.error && s.kind === "url" ? (
                <p className="font-body-sm text-body-sm text-on-surface-variant">
                  {formatSkipSummary(summarizeIssues(s.skipped)) || "订阅链接已隐藏。"}
                </p>
              ) : null}
            </div>
          </td>
        </tr>
      )}
    </>
  );
}

type AddPanelProps = {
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
        title="添加订阅"
        subtitle="填写订阅 URL，或粘贴代理链接导入单节点。订阅地址默认隐藏。"
        actions={
          <button
            type="button"
            className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
            onClick={onDismiss}
          >
            收起
          </button>
        }
      />

      <section
        className="rounded-xl border border-outline-variant bg-surface-container-lowest p-5"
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
              required
            />
          </label>
          <SecretLinkField
            label="订阅 URL"
            value={url}
            onChange={setUrl}
            required
            placeholder="粘贴订阅链接"
          />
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
            className="mt-1 w-fit rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary"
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
          <SecretLinkField
            label="socks5 / socks5h 链接"
            value={uri}
            onChange={setUri}
            required
            placeholder="粘贴代理链接"
          />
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

function EditSourceModal({
  source,
  headingId,
  name,
  setName,
  url,
  setUrl,
  direct,
  setDirect,
  interval,
  setIntervalValue,
  saving,
  error,
  onSubmit,
  onClose,
}: {
  source: Source | null;
  headingId: string;
  name: string;
  setName: (v: string) => void;
  url: string;
  setUrl: (v: string) => void;
  direct: boolean;
  setDirect: (v: boolean) => void;
  interval: number;
  setIntervalValue: (v: number) => void;
  saving: boolean;
  error: string;
  onSubmit: (e: FormEvent) => void;
  onClose: () => void;
}) {
  useEffect(() => {
    if (!source) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [source, onClose]);

  if (!source) return null;
  const canEditURL = source.kind === "url";
  const willFetch =
    canEditURL && (url.trim() !== "" || direct !== (source.fetch_via === "direct"));

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby={headingId}
      onClick={onClose}
    >
      <div
        className="flex max-h-[88vh] w-full max-w-xl flex-col rounded-xl border border-outline-variant bg-surface-container-lowest shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between gap-3 border-b border-outline-variant px-5 py-4">
          <div>
            <h3 id={headingId} className="font-title-lg text-title-lg text-on-surface">
              编辑来源 · {source.name}
            </h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
              {canEditURL
                ? "可改名称、订阅链接和抓取方式。原链接不显示；留空则保留。填写新链接或更改抓取方式后会重新抓取，失败时保留上次节点和原链接。"
                : "本地文件或粘贴导入的来源可改名称。更换代理链接请删除后重新导入。"}
            </p>
          </div>
          <button
            type="button"
            aria-label="关闭弹窗"
            onClick={onClose}
            className="rounded-lg p-1 text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-on-surface"
          >
            <span className="material-symbols-outlined text-[20px]">close</span>
          </button>
        </div>
        <form onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
          <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
            {error && (
              <p className="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 font-body-sm text-body-sm text-danger">
                {error}
              </p>
            )}
            <label className="font-label-md text-label-md text-on-surface-variant">
              名称
              <input
                className="mt-1 w-full rounded-lg border border-outline-variant bg-background px-2.5 py-1.5 font-body-md text-body-md outline-none focus:border-secondary"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </label>
            {canEditURL ? (
              <>
                <SecretLinkField
                  label="订阅 URL"
                  value={url}
                  onChange={setUrl}
                  placeholder="留空则保留原链接"
                />
                <label className="mt-1 flex items-center gap-2 font-body-md text-body-md">
                  <input
                    type="checkbox"
                    checked={direct}
                    onChange={(e) => setDirect(e.target.checked)}
                  />
                  直连抓取（不经当前链路）
                </label>
                {direct ? (
                  <p className="font-body-sm text-body-sm text-on-surface-variant">
                    直连会把你的真实 IP 暴露给订阅服务器。抓取失败不会自动改用直连。
                  </p>
                ) : null}
                <label className="font-label-md text-label-md text-on-surface-variant">
                  自动刷新
                  <select
                    className="mt-1 block rounded-lg border border-outline-variant bg-background px-2 py-1.5 font-body-md"
                    value={interval}
                    onChange={(e) => setIntervalValue(Number(e.target.value))}
                  >
                    <option value={0}>关闭</option>
                    <option value={3600}>每 1 小时</option>
                    <option value={21600}>每 6 小时</option>
                    <option value={86400}>每 24 小时</option>
                  </select>
                </label>
              </>
            ) : null}
          </div>
          <div className="flex justify-end gap-2 border-t border-outline-variant px-5 py-3">
            <button
              type="button"
              className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
              onClick={onClose}
              disabled={saving}
            >
              取消
            </button>
            <button
              type="submit"
              disabled={saving}
              className="rounded-lg bg-primary-container px-3.5 py-1.5 font-label-md text-label-md text-on-primary hover:bg-primary disabled:opacity-40"
            >
              {saving ? "保存中…" : willFetch ? "保存并抓取" : "保存"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
