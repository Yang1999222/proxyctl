import {
  type ButtonHTMLAttributes,
  type ReactNode,
  useCallback,
  useEffect,
  useState,
} from "react";
import { Link } from "react-router-dom";
import { api, type AppliedHop, type DesktopAppInfo, type DesktopShortcut, type Status } from "../api";
import { formatCoreVersion, formatDelayLabel } from "../lib/format";

const SETUP_STEPS: {
  id: string;
  title: string;
  href: string;
  detail: (s: Status | null, checkMs: string) => string;
  done: (s: Status | null, checkMs: string) => boolean;
}[] = [
  {
    id: "init",
    title: "初始化本地配置",
    href: "/overview",
    done: (s) => !!s,
    detail: (s) => (s ? "已完成" : "待执行"),
  },
  {
    id: "sources",
    title: "导入来源",
    href: "/sources",
    done: (s) => (s?.sources ?? 0) > 0,
    detail: (s) => ((s?.sources ?? 0) > 0 ? `已完成 · ${s?.sources} 个来源` : "待执行"),
  },
  {
    id: "nodes",
    title: "选择节点",
    href: "/nodes",
    done: (s) => !!s?.selected,
    detail: (s) => (s?.selected ? "已完成" : "待执行"),
  },
  {
    id: "apply",
    title: "应用并启动",
    href: "/overview",
    done: (s) => !!s?.core.controller_alive && !!s?.selected && !s?.pending_apply,
    detail: (s) => {
      if (s?.core.controller_alive && s?.selected && !s?.pending_apply) return "已完成";
      if (s?.pending_apply || (s?.selected && !s?.core.controller_alive)) return "当前待应用";
      return "待执行";
    },
  },
  {
    id: "verify",
    title: "检查连接",
    href: "/diagnostics",
    done: (_s, checkMs) => !!checkMs,
    detail: (_s, checkMs) => (checkMs ? "已完成" : "待执行"),
  },
];

function formatAppliedChain(status: Status | null): string {
  const hops = status?.applied_hops ?? [];
  const port = status?.port;
  const local = port ? `本机 127.0.0.1:${port}` : "本机";
  if (hops.length === 0) {
    return `${local} → 无链路（MATCH,REJECT）`;
  }
  const parts = hops.map((h: AppliedHop) => {
    const label = h.source_name ? `${h.source_name}:${h.name}` : h.name;
    if (h.role === "transit") return `前置入口（${label}）`;
    if (h.role === "exit") return `出口「${h.name}」（无链路时 MATCH,REJECT）`;
    return label;
  });
  const joined = parts.join(" → ");
  return joined.includes("MATCH,REJECT") ? `${local} → ${joined}` : `${local} → ${joined}（无链路时 MATCH,REJECT）`;
}

function selectedTargetLabel(status: Status | null): string {
  const node = status?.selected_node;
  if (!node) return "未选择";
  return node.type ? `${node.name}（${node.type}）` : node.name;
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

export function HomePage() {
  const [setup, setSetup] = useState<Awaited<ReturnType<typeof api.desktopSetup>> | null>(null);
  const [shortcut, setShortcut] = useState<DesktopShortcut | null>(null);
  const [appInfo, setAppInfo] = useState<DesktopAppInfo | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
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

  return (
    <>
      <header className="mb-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex min-w-0 flex-wrap items-center gap-3">
            <h1 className="font-headline-lg text-headline-lg text-on-surface">概览</h1>
            <StatusCapsule alive={alive} version={verLabel} />
          </div>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            <HeaderButton primary disabled={!!busy} onClick={() => void run("应用", api.apply)}>
              应用配置
            </HeaderButton>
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

      <section className="mb-8">
        <h2 className="mb-3 font-headline-sm text-headline-sm">运行与链路摘要</h2>
        <div className="overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
          <SummaryRow label="核心状态">
            <div className="flex flex-wrap items-center gap-2">
              <OkMark ok={alive} />
              <span>
                {alive ? "运行中" : "已停止"}
                {verLabel ? ` · ${verLabel}` : ""}
                {" · 仅本机回环监听"}
              </span>
            </div>
          </SummaryRow>
          <SummaryRow
            label="实际运行链路"
            trailing={
              <Pill tone={status?.applied_hops?.length ? "ok" : "idle"}>
                {status?.applied_hops?.length ? "已生效" : "无链路"}
              </Pill>
            }
          >
            <span className="leading-6">{formatAppliedChain(status)}</span>
          </SummaryRow>
          <SummaryRow
            label="已选目标节点"
            trailing={pending ? <Pill tone="warn">待应用</Pill> : (
              <Link className="font-label-md text-label-md text-secondary underline" to="/nodes">
                更换
              </Link>
            )}
          >
            <span>{selectedTargetLabel(status)}</span>
          </SummaryRow>
          <SummaryRow
            label="连接检查结果"
            trailing={
              <OutlineSmallButton disabled={!!busy || !alive} onClick={() => void runCheck()}>
                重新检查
              </OutlineSmallButton>
            }
          >
            <div className="flex flex-wrap items-center gap-2">
              {checkMs ? <OkMark ok /> : null}
              <span>
                {checkMs
                  ? `连通性正常 · 延迟 ${checkMs}${checkAt ? ` · 上次检查 ${checkAt}` : ""}`
                  : "未测"}
              </span>
            </div>
          </SummaryRow>
        </div>
      </section>

      <section className="mb-8">
        <h2 className="mb-3 font-headline-sm text-headline-sm">本机代理地址</h2>
        <div className="overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
          <SummaryRow
            label="SOCKS5"
            trailing={
              <OutlineSmallButton disabled={!!busy || !status} onClick={() => void copyProxy("socks")}>
                复制地址
              </OutlineSmallButton>
            }
          >
            <code className="font-mono-md text-mono-md">{socksMasked}</code>
          </SummaryRow>
          <SummaryRow
            label="HTTP"
            trailing={
              <OutlineSmallButton disabled={!!busy || !status} onClick={() => void copyProxy("http")}>
                复制地址
              </OutlineSmallButton>
            }
          >
            <code className="font-mono-md text-mono-md">{httpMasked}</code>
          </SummaryRow>
          <p className="border-t border-outline-variant px-4 py-2.5 font-body-sm text-body-sm text-on-surface-variant">
            凭据仅在本地生成与保存，不展示真实订阅与明文密码。明文地址只在点击「复制地址」时获取。
          </p>
        </div>
      </section>

      <section className="mb-8">
        <h2 className="mb-3 font-headline-sm text-headline-sm">首次使用引导</h2>
        <div className="rounded-xl border border-outline-variant bg-surface-container-lowest px-3 py-4">
          <ol className="grid gap-3 sm:grid-cols-5">
            {SETUP_STEPS.map((step, i) => {
              const done = step.done(status, checkMs);
              const current = !done && SETUP_STEPS.slice(0, i).every((prev) => prev.done(status, checkMs));
              return (
                <li key={step.id}>
                  <Link to={step.href} className="flex h-full min-w-0 flex-col gap-1 px-2 py-1">
                    <span className="flex items-start gap-1.5 font-label-sm text-label-sm text-on-surface">
                      {done ? (
                        <OkMark ok />
                      ) : (
                        <span className={[
                          "mt-0.5 inline-flex h-4 w-4 shrink-0 items-center justify-center rounded-full border text-[10px]",
                          current ? "border-primary bg-primary text-on-primary" : "border-outline-variant text-outline",
                        ].join(" ")}>
                          {i + 1}
                        </span>
                      )}
                      <span className="min-w-0 font-medium leading-5">{step.title}</span>
                    </span>
                    <span className="pl-6 font-body-sm text-body-sm text-on-surface-variant">
                      {step.detail(status, checkMs)}
                    </span>
                  </Link>
                </li>
              );
            })}
          </ol>
          <p className="mt-3 px-2 font-body-sm text-body-sm text-on-surface-variant">
            支持未初始化、空数据及连接失败时的可恢复引导提示
          </p>
        </div>
      </section>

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

function OkMark({ ok }: { ok: boolean }) {
  if (!ok) {
    return <span className="inline-block h-1.5 w-1.5 rounded-full bg-outline" />;
  }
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

function Pill({ tone, children }: { tone: "ok" | "warn" | "idle"; children: ReactNode }) {
  const cls =
    tone === "ok"
      ? "bg-secondary-container/50 text-secondary"
      : tone === "warn"
        ? "bg-[#f3e6c8] text-[#8a6a2f]"
        : "bg-surface-container text-on-surface-variant";
  return (
    <span className={`inline-flex rounded-md px-2 py-0.5 font-label-sm text-label-sm ${cls}`}>
      {children}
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
        <OkMark ok />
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
