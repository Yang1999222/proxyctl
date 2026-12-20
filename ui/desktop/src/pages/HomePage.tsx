import {
  type ButtonHTMLAttributes,
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react";
import { Link } from "react-router-dom";
import {
  api,
  type AIAccountView,
  type AIRunRecord,
  type AIWorkbenchResponse,
  type AppliedHop,
  type DesktopAppInfo,
  type DesktopShortcut,
  type Status,
} from "../api";
import { accountTitle, launchLabel, primaryAction, statusBadge } from "../components/ai-accounts/labels";
import { useAdvanced } from "../lib/advanced";
import { formatCoreVersion, formatDelayLabel } from "../lib/format";

function hopLooksResidential(hop: AppliedHop): boolean {
  const hay = `${hop.name} ${hop.source_name ?? ""} ${hop.type ?? ""}`.toLowerCase();
  return /住宅|家宽|residential|\bslot\b/.test(hay);
}

function visibleAppliedHops(status: Status | null, advanced: boolean): AppliedHop[] {
  const hops = status?.applied_hops ?? [];
  if (advanced) return hops;
  return hops.filter((hop) => !hopLooksResidential(hop));
}

function hopDisplayName(hop: AppliedHop): string {
  return hop.name || "未命名节点";
}

function coreEngineLabel(version?: string): string {
  const ver = formatCoreVersion(version);
  if (!ver) return "";
  return /mihomo/i.test(ver) ? ver.replace(/^mihomo/i, "Mihomo") : `Mihomo ${ver}`;
}

function controlPlaneLabel(app: DesktopAppInfo | null, setupWindows?: boolean): string {
  const goos = app?.goos?.toLowerCase();
  if (goos === "windows" || (!goos && setupWindows)) return "控制面 named pipe";
  return "控制面 Unix socket";
}

function listenLabel(status: Status | null, alive: boolean): string {
  if (!alive) return "未监听";
  return status?.port ? `127.0.0.1:${status.port}` : "127.0.0.1";
}

function accountNeedsAttention(account: AIAccountView): boolean {
  return (
    account.status === "blocked" ||
    account.status === "unbound" ||
    account.status === "pending_client" ||
    !account.profile_bound
  );
}

function formatClock(iso: string): string {
  const at = Date.parse(iso);
  if (Number.isNaN(at)) return "—";
  const d = new Date(at);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function activityLine(record: AIRunRecord): string {
  const env = record.profile_name || record.account_name || "本机";
  const result = record.title || (record.status === "blocked" ? "已拦截" : "记录");
  return `${env} · ${result}`;
}

export function HomePage() {
  const { enabled: advanced } = useAdvanced();
  const [setup, setSetup] = useState<Awaited<ReturnType<typeof api.desktopSetup>> | null>(null);
  const [shortcut, setShortcut] = useState<DesktopShortcut | null>(null);
  const [appInfo, setAppInfo] = useState<DesktopAppInfo | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [accounts, setAccounts] = useState<AIAccountView[]>([]);
  const [workbench, setWorkbench] = useState<AIWorkbenchResponse | null>(null);
  const [busy, setBusy] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [checkMs, setCheckMs] = useState("");
  const [checkAt, setCheckAt] = useState("");
  const [updateReminder, setUpdateReminder] = useState(false);

  const refresh = useCallback(async () => {
    setErr("");
    try {
      const s = await api.status();
      setStatus(s);
    } catch (e) {
      setStatus(null);
      setErr(e instanceof Error ? e.message : String(e));
    }
    try {
      const listed = await api.aiAccounts();
      setAccounts(Array.isArray(listed.accounts) ? listed.accounts : []);
    } catch {
      setAccounts([]);
    }
    try {
      setWorkbench(await api.aiAccountWorkbench());
    } catch {
      setWorkbench(null);
    }
  }, []);

  useEffect(() => {
    let active = true;
    void api.desktopSetup().then((s) => { if (active) setSetup(s); }).catch(() => {});
    void api.desktopShortcut().then((s) => { if (active) setShortcut(s); }).catch(() => {});
    void api.desktopApp().then((s) => { if (active) setAppInfo(s); }).catch(() => {});
    return () => { active = false; };
  }, []);

  useEffect(() => {
    void refresh();
    const t = setInterval(() => void refresh(), 4000);
    return () => clearInterval(t);
  }, [refresh]);

  useEffect(() => {
    void api
      .desktopSession()
      .then((s) => setUpdateReminder(!!s.update_reminders))
      .catch(() => setUpdateReminder(false));
  }, []);

  async function run(label: string, fn: () => Promise<unknown>) {
    setBusy(label);
    setMsg("");
    setErr("");
    try {
      await fn();
      setMsg(`${label} 完成`);
      await refresh();
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  }

  async function copyProxy(kind: "socks" | "http") {
    await run("复制", async () => {
      const urls = await api.proxyURLs();
      const text = kind === "http" ? urls.http_proxy_url : urls.proxy_url;
      if (!text) throw new Error("未返回代理地址");
      await navigator.clipboard.writeText(text);
    });
  }

  async function runCheck() {
    await run("检查连接", async () => {
      const r = await api.check();
      setCheckMs(formatDelayLabel(r));
      setCheckAt(new Date().toLocaleTimeString("zh-CN", { hour12: false }));
    });
  }

  const alive = !!status?.core.controller_alive;
  const needsInit = setup?.windows && setup.needs_init && !status;
  const missingCore = setup?.windows && setup.core !== "verified";
  const verLabel = coreEngineLabel(status?.core.version);
  const pending = !!status?.pending_apply;
  const selectedName = status?.selected_node?.name ?? "";
  const port = status?.port;
  const socksMasked = status?.masked_socks_url ?? (port ? `socks5h://***@127.0.0.1:${port}` : "—");
  const httpMasked = status?.masked_http_url ?? (port ? `http://***@127.0.0.1:${port}` : "—");
  const plane = controlPlaneLabel(appInfo, setup?.windows);
  const hops = visibleAppliedHops(status, advanced);
  const accountById = useMemo(() => {
    const map = new Map<string, AIAccountView>();
    for (const account of accounts) map.set(account.id, account);
    return map;
  }, [accounts]);
  const frequentAccounts = useMemo(() => {
    const frequent = workbench?.frequent_accounts ?? [];
    const fromFrequent = frequent
      .map((item) => accountById.get(item.id))
      .filter((item): item is AIAccountView => !!item);
    if (fromFrequent.length > 0) return fromFrequent.slice(0, 2);
    return accounts.filter((account) => account.status === "running" || account.status === "precheck_ok").slice(0, 2);
  }, [accountById, accounts, workbench?.frequent_accounts]);
  const attentionAccounts = useMemo(
    () => accounts.filter(accountNeedsAttention).slice(0, 2),
    [accounts],
  );
  const attentionCount = workbench?.attention_count ?? accounts.filter(accountNeedsAttention).length;
  const recentRecords = (workbench?.recent_records ?? []).slice(0, 3);
  const accountCount = workbench?.account_count ?? accounts.length;
  const profileCount = workbench?.profile_count;
  const runningCount = workbench?.running_count ?? accounts.filter((account) => account.status === "running").length;

  return (
    <>
      <header className="mb-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <h1 className="font-headline-lg text-headline-lg text-on-surface">工作台</h1>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              查看当前链路和需要处理的账号。
            </p>
          </div>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            <HeaderButton
              disabled={!!busy}
              onClick={() => void run(alive ? "停止" : "启动", alive ? api.stop : api.start)}
            >
              {alive ? "停止核心" : "启动核心"}
            </HeaderButton>
            <HeaderButton disabled={!!busy || !alive} onClick={() => void runCheck()}>
              检查连接
            </HeaderButton>
            <HeaderButton disabled={!!busy} onClick={() => void run("初始化", api.init)}>
              初始化
            </HeaderButton>
            <HeaderButton primary disabled={!!busy} onClick={() => void run("应用", api.apply)}>
              应用配置
            </HeaderButton>
          </div>
        </div>
      </header>

      {(needsInit || missingCore) && (
        <section className="mb-5 rounded-xl border border-outline-variant bg-surface-container-lowest p-6" aria-labelledby="setup-title">
          <p className="mb-2 text-xs font-medium tracking-widest text-secondary">WINDOWS · 首次设置</p>
          <h2 id="setup-title" className="text-xl font-semibold">
            {needsInit ? "准备你的工作区" : "检查运行核心"}
          </h2>
          <div className="my-5 grid gap-5 sm:grid-cols-2">
            <div className="rounded-lg bg-surface-container-low p-4">
              <h3 className="font-medium">01　{needsInit ? "创建本地配置" : "已检测到本地配置"}</h3>
              <p className="mt-2 text-sm leading-6 text-on-surface-variant">
                {needsInit ? "首次启动通常会自动完成；若尚未创建，可手动触发。自动分配本地端口并生成随机凭据，不会导入订阅或启动代理。" : "保留现有配置，升级无需再次初始化。"}
              </p>
              {needsInit && (
                <button className="mt-4 rounded-md bg-primary px-4 py-2 text-sm text-on-primary disabled:opacity-50"
                  disabled={!!busy} onClick={() => void run("创建配置", () => api.init(true))}>
                  {busy ? "正在创建…" : "创建配置"}
                </button>
              )}
            </div>
            <div className="rounded-lg bg-surface-container-low p-4">
              <h3 className="font-medium">02　{setup?.core === "verified" ? "核心校验通过" :
                setup?.core === "missing" ? "尚未安装核心" : "核心校验未通过"}</h3>
              <p className="mt-2 text-sm leading-6 text-on-surface-variant">
                {missingCore ? "请从托盘完全退出。安装版可重新运行安装向导并勾选下载 Mihomo；免安装包请确认程序目录中有 core.lock 与 core\\mihomo.exe。也可先完成本地配置。" :
                  "已核对 SHA-256。启动时会再次核对文件与版本。"}
              </p>
            </div>
          </div>
          {!needsInit && <Link className="text-sm font-medium text-secondary underline" to="/sources">前往来源页导入节点 →</Link>}
        </section>
      )}

      {pending && (
        <Banner
          kind="pending"
          action={
            <OutlineSmallButton disabled={!!busy} onClick={() => void run("应用", api.apply)}>
              立即应用
            </OutlineSmallButton>
          }
        >
          配置状态：有 1 项待应用变更
          {selectedName ? `（已选节点已切换为「${selectedName}」，尚未应用到运行核心）` : "（当前选择尚未应用到运行核心）"}
        </Banner>
      )}

      {shortcut?.windows && !shortcut.owned && (
        <Banner
          kind="idle"
          icon="grid_view"
          action={
            shortcut.conflict ? undefined : (
              <GhostButton
                disabled={!!busy}
                onClick={() =>
                  void run("开始菜单快捷方式", async () => {
                    setShortcut(await api.createDesktopShortcut());
                  })
                }
              >
                立即添加
              </GhostButton>
            )
          }
        >
          {shortcut.conflict
            ? "开始菜单里已有指向其他位置的 proxyctl 快捷方式，未覆盖。可在关于页查看状态。"
            : "可将当前程序添加到当前用户开始菜单"}
        </Banner>
      )}
      {err && !needsInit && (
        <Banner kind="warn" action={<GhostButton onClick={() => void run("初始化", api.init)}>初始化 store</GhostButton>}>
          {err}
        </Banner>
      )}
      {needsInit && err && !err.includes("尚未初始化") && <Banner kind="warn">{err}</Banner>}
      {msg && <Banner kind="ok">{msg}{msg === "创建配置 完成" && <Link className="ml-3 underline" to="/sources">导入节点 →</Link>}</Banner>}
      {updateReminder && (
        <Banner kind="warn">
          可在{" "}
          <Link className="underline" to="/about">
            关于
          </Link>{" "}
          页手动检查桌面版更新（不会自动下载或安装）。
        </Banner>
      )}

      <section className="mb-6 overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
        <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="font-headline-sm text-headline-sm">当前运行</h2>
            <StatusCapsule alive={alive} version={verLabel} />
          </div>
          <Link className="font-label-md text-label-md text-secondary" to="/routes">
            查看链路 ›
          </Link>
        </div>
        <div className="flex flex-wrap items-center gap-4 px-5 pb-4">
          <PathNode title="本机 Mihomo" detail={listenLabel(status, alive)} icon="dns" />
          <PathArrow />
          {hops.length === 0 ? (
            <PathNode title="无链路" detail="MATCH,REJECT" icon="block" />
          ) : (
            <>
              <PathNode
                title={hopDisplayName(hops[0])}
                detail={hops.length > 1 ? "入口节点" : "出口节点"}
                icon="cell_tower"
              />
              {hops.length > 1 ? (
                <>
                  <PathArrow />
                  <PathNode
                    title={hopDisplayName(hops[hops.length - 1])}
                    detail={advanced ? "固定落地" : "出口节点"}
                    icon={advanced ? "home" : "public"}
                  />
                </>
              ) : null}
            </>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-x-8 gap-y-3 border-t border-outline-variant px-5 py-4">
          <Stat value={String(accountCount)} label="个账号" />
          <Stat value={profileCount == null ? "—" : String(profileCount)} label="个环境" />
          <Stat value={String(runningCount)} label="个进程运行中" />
          <div className="ml-auto flex flex-wrap items-center gap-2">
            <Link className="rounded-md border border-outline-variant px-2.5 py-1 font-label-md text-label-md text-on-surface hover:bg-surface-container" to="/diagnostics">
              运行与保护
            </Link>
            <OutlineSmallButton disabled={!!busy || !alive} onClick={() => void runCheck()}>
              {checkMs ? "重新检查" : "检查连接"}
            </OutlineSmallButton>
          </div>
        </div>
        {checkMs ? (
          <p className="border-t border-outline-variant px-5 py-2.5 font-body-sm text-body-sm text-on-surface-variant">
            连通性正常 · 延迟 {checkMs}{checkAt ? ` · 上次检查 ${checkAt}` : ""}
          </p>
        ) : null}
      </section>

      <section className="mb-6">
        <h2 className="mb-3 font-headline-sm text-headline-sm">本机代理地址</h2>
        <div className="overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
          <SummaryRow
            label="SOCKS5"
            trailing={
              <OutlineSmallButton disabled={!!busy || !status} onClick={() => void copyProxy("socks")}>
                复制代理地址
              </OutlineSmallButton>
            }
          >
            <code className="font-mono-md text-mono-md">{socksMasked}</code>
          </SummaryRow>
          <SummaryRow
            label="HTTP"
            trailing={
              <OutlineSmallButton disabled={!!busy || !status} onClick={() => void copyProxy("http")}>
                复制代理地址
              </OutlineSmallButton>
            }
          >
            <code className="font-mono-md text-mono-md">{httpMasked}</code>
          </SummaryRow>
          <p className="border-t border-outline-variant px-4 py-2.5 font-body-sm text-body-sm text-on-surface-variant">
            凭据仅在本地生成与保存，不展示真实订阅与明文密码。明文地址只在点击「复制代理地址」时获取。
          </p>
        </div>
      </section>

      <div className="mb-6 grid gap-4 md:grid-cols-2">
        <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
          <div className="mb-2 flex items-center justify-between gap-3">
            <h2 className="font-headline-sm text-headline-sm">常用账号</h2>
            <Link className="font-label-md text-label-md text-secondary" to="/ai-accounts">
              全部账号 ›
            </Link>
          </div>
          {frequentAccounts.length === 0 ? (
            <p className="py-3 font-body-sm text-body-sm text-on-surface-variant">暂无可启动的浏览器账号。</p>
          ) : (
            <ul>
              {frequentAccounts.map((account) => (
                <AccountTask key={account.id} account={account} />
              ))}
            </ul>
          )}
        </section>
        <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
          <div className="mb-2 flex items-center justify-between gap-3">
            <h2 className="font-headline-sm text-headline-sm">需要处理 · {attentionCount}</h2>
            <Link className="font-label-md text-label-md text-secondary" to="/ai-accounts">
              查看全部 ›
            </Link>
          </div>
          {attentionAccounts.length === 0 ? (
            <p className="py-3 font-body-sm text-body-sm text-on-surface-variant">暂无待处理事项。</p>
          ) : (
            <ul>
              {attentionAccounts.map((account) => (
                <AccountTask key={account.id} account={account} />
              ))}
            </ul>
          )}
        </section>
      </div>

      <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
        <div className="mb-2 flex items-center justify-between gap-3">
          <h2 className="font-headline-sm text-headline-sm">最近活动</h2>
          <Link className="font-label-md text-label-md text-secondary" to="/records">
            运行记录 ›
          </Link>
        </div>
        {recentRecords.length === 0 ? (
          <p className="py-2 font-body-sm text-body-sm text-on-surface-variant">预检、拦截或启动后会出现在这里。</p>
        ) : (
          <ul>
            {recentRecords.map((record) => (
              <li key={record.id} className="flex items-center gap-3 border-t border-outline-variant py-2.5 first:border-t-0">
                <time className="w-12 shrink-0 font-mono-sm text-mono-sm text-on-surface-variant">{formatClock(record.created_at)}</time>
                <span
                  className={[
                    "h-1.5 w-1.5 shrink-0 rounded-full",
                    record.status === "blocked" || record.kind === "blocked_launch" ? "bg-[#d28832]" : "bg-secondary",
                  ].join(" ")}
                />
                <span className="min-w-0 font-body-sm text-body-sm text-on-surface">{activityLine(record)}</span>
              </li>
            ))}
          </ul>
        )}
        <p className="mt-2 font-label-sm text-label-sm text-outline">记录不含凭据、邮箱、完整 IP 或本地路径</p>
      </section>

      <div className="mb-8 flex flex-wrap gap-2">
        <Link className="rounded-md border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container" to="/ai-accounts">
          ＋ 添加账号
        </Link>
        <Link className="rounded-md border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container" to="/sources">
          管理来源
        </Link>
        <Link className="rounded-md border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container" to="/routes">
          新建链路
        </Link>
      </div>

      <section className="mb-10">
        <h2 className="mb-3 font-headline-sm text-headline-sm">安全基线</h2>
        <div className="overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
          <BaselineRow label="仅回环监听" value="127.0.0.1" />
          <BaselineRow label="强制认证" value="已启用" accent />
          <BaselineRow label="断链拒绝（不能回退直连）" value="MATCH,REJECT" mono />
          <BaselineRow label={plane} value="已隔离" accent />
        </div>
      </section>
    </>
  );
}

function PathNode({ title, detail, icon }: { title: string; detail: string; icon: string }) {
  return (
    <div className="flex min-w-[9rem] items-center gap-3">
      <span className="grid h-9 w-9 shrink-0 place-items-center rounded-full border border-outline-variant bg-surface-container-lowest text-secondary">
        <span className="material-symbols-outlined text-[18px]" aria-hidden="true">{icon}</span>
      </span>
      <span>
        <strong className="block font-label-md text-label-md text-on-surface">{title}</strong>
        <small className="font-body-sm text-body-sm text-on-surface-variant">{detail}</small>
      </span>
    </div>
  );
}

function PathArrow() {
  return (
    <span className="material-symbols-outlined text-[18px] text-on-surface-variant" aria-hidden="true">
      chevron_right
    </span>
  );
}

function Stat({ value, label }: { value: string; label: string }) {
  return (
    <span className="font-body-sm text-body-sm text-on-surface">
      <b className="mr-1.5 font-headline-sm text-headline-sm">{value}</b>
      {label}
    </span>
  );
}

function AccountTask({ account }: { account: AIAccountView }) {
  const badge = statusBadge(account);
  const action = primaryAction(account);
  const env = account.profile_bound ? account.profile_name || "已绑定" : "未绑定";
  return (
    <li className="flex items-center gap-3 border-t border-outline-variant py-3 first:border-t-0">
      <span className="grid h-8 w-8 shrink-0 place-items-center rounded-lg bg-secondary-container/40 text-secondary">
        <span className="material-symbols-outlined text-[18px]" aria-hidden="true">person</span>
      </span>
      <div className="min-w-0 flex-1">
        <div className="truncate font-label-md text-label-md text-on-surface">{accountTitle(account)}</div>
        <div className="truncate font-body-sm text-body-sm text-on-surface-variant">
          {env} · {launchLabel(account.launch_method)} · {badge.label}
        </div>
      </div>
      <Link
        className="shrink-0 rounded-md border border-outline-variant px-2.5 py-1 font-label-md text-label-md hover:bg-surface-container"
        to="/ai-accounts"
      >
        {action.label}
      </Link>
    </li>
  );
}

function StatusCapsule({ alive, version }: { alive: boolean; version: string }) {
  return (
    <span
      className={[
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 font-label-md text-label-md",
        alive
          ? "border-secondary/25 bg-secondary-container/40 text-secondary"
          : "border-outline-variant bg-surface-container-low text-on-surface-variant",
      ].join(" ")}
    >
      {alive ? (
        <span className="material-symbols-outlined text-[16px] leading-none" style={{ fontVariationSettings: '"FILL" 1' }}>
          check_circle
        </span>
      ) : (
        <span className="h-1.5 w-1.5 rounded-full bg-outline" />
      )}
      {alive ? `核心运行中${version ? ` · ${version}` : ""}` : "核心已停止"}
    </span>
  );
}

function OkMark() {
  return (
    <span
      className="material-symbols-outlined shrink-0 text-[18px] leading-none text-secondary"
      style={{ fontVariationSettings: '"FILL" 1' }}
      aria-hidden="true"
    >
      check_circle
    </span>
  );
}

function SummaryRow({
  label,
  children,
  trailing,
}: {
  label: string;
  children: ReactNode;
  trailing?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center gap-3 border-t border-outline-variant px-4 py-3 first:border-t-0">
      <div className="w-28 shrink-0 font-body-sm text-body-sm text-on-surface-variant">{label}</div>
      <div className="min-w-0 flex-1 font-body-sm text-body-sm text-on-surface">{children}</div>
      {trailing ? <div className="ml-auto shrink-0">{trailing}</div> : null}
    </div>
  );
}

function BaselineRow({
  label,
  value,
  accent,
  mono,
}: {
  label: string;
  value: string;
  accent?: boolean;
  mono?: boolean;
}) {
  return (
    <div className="flex items-center justify-between gap-3 border-t border-outline-variant px-4 py-3 first:border-t-0">
      <div className="flex items-center gap-2 font-body-md text-body-md text-on-surface">
        <OkMark />
        <span>{label}</span>
      </div>
      <span
        className={[
          accent ? "font-label-md text-label-md text-secondary" : "font-body-sm text-body-sm text-on-surface-variant",
          mono ? "font-mono-sm text-mono-sm" : "",
        ].join(" ")}
      >
        {value}
      </span>
    </div>
  );
}

function Banner({
  kind,
  children,
  action,
  icon,
}: {
  kind: "warn" | "ok" | "pending" | "idle";
  children: ReactNode;
  action?: ReactNode;
  icon?: string;
}) {
  const cls =
    kind === "pending"
      ? "border-[#ead9b8] bg-[#f8f1e3]"
      : kind === "ok"
        ? "border-secondary-container bg-secondary-container/30"
        : kind === "idle"
          ? "border-outline-variant bg-surface-container"
          : "border-outline-variant bg-surface-container";
  return (
    <div className={`mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3 py-2.5 text-sm ${cls}`}>
      <span className="flex min-w-0 items-start gap-2 whitespace-pre-line break-words">
        {kind === "pending" ? (
          <span className="mt-0.5 inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-[#c4b59a] text-[10px] text-white">
            i
          </span>
        ) : null}
        {icon ? (
          <span className="material-symbols-outlined mt-0.5 text-[16px] text-on-surface-variant">{icon}</span>
        ) : null}
        <span>{children}</span>
      </span>
      {action}
    </div>
  );
}

function GhostButton(props: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      className="rounded-lg px-2 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container-high disabled:opacity-40"
      {...props}
    />
  );
}

function HeaderButton({
  primary,
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { primary?: boolean }) {
  return (
    <button
      type="button"
      className={[
        "rounded-lg px-3.5 py-1.5 font-label-md text-label-md transition-colors disabled:opacity-40",
        primary
          ? "bg-primary text-on-primary hover:bg-primary-container"
          : "border border-outline-variant text-on-surface hover:bg-surface-container",
        className,
      ].join(" ")}
      {...props}
    />
  );
}

function OutlineSmallButton(props: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      className="rounded-md border border-outline-variant px-2.5 py-1 font-label-md text-label-md text-on-surface hover:bg-surface-container disabled:opacity-40"
      {...props}
    />
  );
}
