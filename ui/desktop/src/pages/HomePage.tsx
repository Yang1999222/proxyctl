import {
  type ButtonHTMLAttributes,
  type ReactNode,
  useCallback,
  useEffect,
  useState,
} from "react";
import { Link } from "react-router-dom";
import { api, type AppliedHop, type DesktopShortcut, type Status } from "../api";
import { StitchLayout } from "../components/StitchLayout";
import { StatusBadge } from "../components/StatusBadge";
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
    if (h.role === "transit") return `前置入口 (${label})`;
    if (h.role === "exit") return `出口「${h.name}」`;
    return label;
  });
  return `${local} → ${parts.join(" → ")}`;
}

function selectedTargetLabel(status: Status | null): string {
  const node = status?.selected_node;
  if (!node) return "未选择";
  return node.type ? `${node.name}（${node.type}）` : node.name;
}

export function HomePage() {
  const [setup, setSetup] = useState<Awaited<ReturnType<typeof api.desktopSetup>> | null>(null);
  const [shortcut, setShortcut] = useState<DesktopShortcut | null>(null);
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
  const verLabel = formatCoreVersion(status?.core.version);
  const pending = !!status?.pending_apply;
  const selectedName = status?.selected_node?.name ?? "";

  return (
    <StitchLayout
      icon="dashboard"
      title="概览"
      actions={
        <>
          <HeaderButton disabled={!!busy} onClick={() => void run("应用", api.apply)}>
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
        </>
      }
    >
      <div className="-mt-6 mb-6">
        <StatusBadge
          tone={alive ? "ok" : "idle"}
          label={alive ? `核心运行中${verLabel ? ` · ${verLabel}` : ""}` : "核心已停止"}
        />
      </div>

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
      {shortcut?.windows && !shortcut.owned && (
        <Banner
          kind="warn"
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
                添加到开始菜单
              </GhostButton>
            )
          }
        >
          {shortcut.conflict
            ? "开始菜单里已有指向其他位置的 proxyctl 快捷方式，未覆盖。可在关于页查看状态。"
            : "可将当前程序添加到当前用户开始菜单，无需管理员权限。"}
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

      {pending && (
        <Banner
          kind="warn"
          action={
            <GhostButton disabled={!!busy} onClick={() => void run("应用", api.apply)}>
              立即应用
            </GhostButton>
          }
        >
          配置状态：有待应用变更
          {selectedName ? `（已选节点已切换为「${selectedName}」，尚未应用到运行核心）` : "（当前选择尚未应用到运行核心）"}
        </Banner>
      )}

      <section className="mb-8 overflow-hidden rounded-xl border border-outline-variant">
        <div className="border-b border-outline-variant bg-surface-container px-4 py-2.5">
          <h2 className="font-body-md text-body-md font-medium">运行与链路摘要</h2>
        </div>
        <table className="w-full text-left font-body-sm text-body-sm">
          <tbody className="divide-y divide-outline-variant">
            <tr>
              <td className="w-36 px-4 py-2.5 text-on-surface-variant">核心状态</td>
              <td className="px-4 py-2.5">
                <div className="flex flex-wrap items-center gap-2">
                  <StatusBadge tone={alive ? "ok" : "idle"} label={alive ? "运行中" : "已停止"} />
                  {verLabel ? <span className="font-mono-sm text-mono-sm">{verLabel}</span> : null}
                  <span className="text-on-surface-variant">仅本机回环监听</span>
                </div>
              </td>
            </tr>
            <tr>
              <td className="px-4 py-2.5 text-on-surface-variant">实际运行链路</td>
              <td className="px-4 py-2.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span>{formatAppliedChain(status)}</span>
                  <StatusBadge
                    tone={pending ? "warn" : status?.applied_hops?.length ? "ok" : "idle"}
                    label={pending ? "尚未对齐" : status?.applied_hops?.length ? "已生效" : "无链路"}
                  />
                </div>
              </td>
            </tr>
            <tr>
              <td className="px-4 py-2.5 text-on-surface-variant">已选目标节点</td>
              <td className="px-4 py-2.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span>{selectedTargetLabel(status)}</span>
                  {pending ? <StatusBadge tone="warn" label="待应用" /> : null}
                  <Link className="text-secondary underline" to="/nodes">
                    更换
                  </Link>
                </div>
              </td>
            </tr>
            <tr>
              <td className="px-4 py-2.5 text-on-surface-variant">连接检查结果</td>
              <td className="px-4 py-2.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span>
                    {checkMs
                      ? `连通性检查 · 延迟 ${checkMs}${checkAt ? ` · 上次检查 ${checkAt}` : ""}`
                      : "未测"}
                  </span>
                  <GhostButton disabled={!!busy || !alive} onClick={() => void runCheck()}>
                    重新检查
                  </GhostButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </section>

      <section className="mb-8 overflow-hidden rounded-xl border border-outline-variant">
        <div className="border-b border-outline-variant bg-surface-container px-4 py-2.5">
          <h2 className="font-body-md text-body-md font-medium">本机代理地址</h2>
        </div>
        <table className="w-full text-left font-body-sm text-body-sm">
          <tbody className="divide-y divide-outline-variant">
            <tr>
              <td className="w-36 px-4 py-2.5 text-on-surface-variant">SOCKS5</td>
              <td className="px-4 py-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <code className="font-mono-md text-mono-md">
                    {status?.masked_socks_url ?? (status?.port ? `socks5h://***@127.0.0.1:${status.port}` : "—")}
                  </code>
                  <GhostButton disabled={!!busy || !status} onClick={() => void copyProxy("socks")}>
                    复制地址
                  </GhostButton>
                </div>
              </td>
            </tr>
            <tr>
              <td className="px-4 py-2.5 text-on-surface-variant">HTTP</td>
              <td className="px-4 py-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <code className="font-mono-md text-mono-md">
                    {status?.masked_http_url ?? (status?.port ? `http://***@127.0.0.1:${status.port}` : "—")}
                  </code>
                  <GhostButton disabled={!!busy || !status} onClick={() => void copyProxy("http")}>
                    复制地址
                  </GhostButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
        <p className="border-t border-outline-variant px-4 py-2.5 font-body-sm text-body-sm text-on-surface-variant">
          凭据仅在本地生成与保存，不展示真实订阅与明文密码。明文地址只在点击「复制地址」时获取。
        </p>
      </section>

      <section className="mb-8">
        <h2 className="mb-3 font-headline-sm text-headline-sm">首次使用引导</h2>
        <ol className="grid gap-2 sm:grid-cols-5">
          {SETUP_STEPS.map((step, i) => {
            const done = step.done(status, checkMs);
            return (
              <li key={step.id}>
                <Link
                  to={step.href}
                  className={[
                    "flex h-full flex-col rounded-xl border px-3 py-3",
                    done
                      ? "border-secondary/30 bg-secondary-container/20"
                      : "border-outline-variant bg-surface-container-low hover:bg-surface-container",
                  ].join(" ")}
                >
                  <span className="font-label-sm text-label-sm text-outline">{i + 1}. {step.title}</span>
                  <span className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
                    {step.detail(status, checkMs)}
                  </span>
                </Link>
              </li>
            );
          })}
        </ol>
        <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
          支持未初始化、空数据及连接失败时的可恢复引导提示
        </p>
      </section>

      <section className="mb-10">
        <h2 className="mb-4 font-headline-sm text-headline-sm">安全基线</h2>
        <MotionChecklist />
      </section>
    </StitchLayout>
  );
}

function MotionChecklist() {
  const items = ["仅回环监听", "强制认证", "断链拒绝（不回退直连）", "控制面 Unix socket"];
  return (
    <div className="flex flex-col gap-2.5">
      {items.map((label) => (
        <label key={label} className="group flex cursor-default items-center gap-3">
          <input
            type="checkbox"
            checked
            readOnly
            className="h-4 w-4 cursor-default rounded border-outline-variant text-primary-container"
          />
          <span className="font-body-md text-body-md text-on-surface-variant">{label}</span>
        </label>
      ))}
    </div>
  );
}

function Banner({ kind, children, action }: { kind: "warn" | "ok"; children: ReactNode; action?: ReactNode }) {
  return (
    <div
      className={[
        "mb-6 flex flex-wrap items-center justify-between gap-3 rounded-lg border px-3 py-2 text-sm",
        kind === "warn" ? "border-outline-variant bg-surface-container" : "border-secondary-container bg-secondary-container/30",
      ].join(" ")}
    >
      <span className="whitespace-pre-line break-words">{children}</span>
      {action}
    </div>
  );
}

function GhostButton(props: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      className="rounded-lg px-2 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container disabled:opacity-40"
      {...props}
    />
  );
}

function HeaderButton(props: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      className="rounded-lg border border-outline-variant px-3.5 py-1.5 font-label-md text-label-md text-on-surface transition-colors hover:bg-surface-container disabled:opacity-40"
      {...props}
    />
  );
}
