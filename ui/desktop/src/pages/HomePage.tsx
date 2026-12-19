import {
  type ButtonHTMLAttributes,
  type ReactNode,
  useCallback,
  useEffect,
  useState,
} from "react";
import { Link } from "react-router-dom";
import { api, type Status } from "../api";
import { HomeCardGrid, PowerCard } from "../components/HomeCards";
import { PropertyRow, StitchLayout } from "../components/StitchLayout";
import { formatCoreVersion } from "../lib/format";

export function HomePage() {
  const [setup, setSetup] = useState<Awaited<ReturnType<typeof api.desktopSetup>> | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState("");
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");
  const [checkMs, setCheckMs] = useState("");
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

  const alive = status?.core.controller_alive;
  const needsInit = setup?.windows && setup.needs_init && !status;
  const missingCore = setup?.windows && setup.core !== "verified";
  const verLabel = formatCoreVersion(status?.core.version);

  return (
    <StitchLayout icon="dashboard" title="概览">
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
                {missingCore ? "请从托盘完全退出，重新运行安装向导，勾选下载 Mihomo 核心。也可先完成本地配置。" :
                  "已核对 SHA-256。启动时会再次核对文件与版本。"}
              </p>
            </div>
          </div>
          {!needsInit && <Link className="text-sm font-medium text-secondary underline" to="/sources">前往来源页导入节点 →</Link>}
        </section>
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

      <PowerCard
        alive={!!alive}
        busy={!!busy}
        version={status?.core.version}
        revision={status?.revision}
        onStart={() => void run("启动", api.start)}
        onStop={() => void run("停止", api.stop)}
      />

      <HomeCardGrid
        status={status}
        sourceCount={status?.sources ?? 0}
        onCopyProxyURL={() =>
          void run("复制", async () => {
            await navigator.clipboard.writeText(await api.proxyURL());
          })
        }
        checkMs={checkMs}
        busy={!!busy}
        alive={!!alive}
        onTest={() =>
          void run("测试", async () => {
            const r = await api.check();
            setCheckMs(String(r.delay_body ?? "已测试"));
          })
        }
        onApply={() => void run("应用", api.apply)}
      />

      <section className="mb-10 divide-y divide-outline-variant/60 border-y border-outline-variant/60">
        <PropertyRow icon="memory" label="核心">
          <div className="flex flex-wrap items-center gap-2 font-body-md text-body-md text-on-surface">
            <span className={`inline-flex items-center gap-1.5 font-medium ${alive ? "text-secondary" : "text-outline"}`}>
              <span className={`h-2 w-2 rounded-full ${alive ? "bg-secondary" : "bg-outline"}`} />
              {status?.core.message ?? "—"}
            </span>
            {verLabel && (
              <>
                <span className="text-outline">·</span>
                <span className="font-mono-md text-mono-md">{verLabel}</span>
              </>
            )}
          </div>
        </PropertyRow>

        <PropertyRow icon="logout" label="出口">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-body-sm text-body-sm text-on-surface-variant">
              凭据仅在点击复制时通过 POST 获取，不会在后台轮询
            </span>
            {alive && (
              <GhostButton
                onClick={() =>
                  void run("复制", async () => {
                    await navigator.clipboard.writeText(await api.proxyURL());
                  })
                }
              >
                复制 socks5h URL
              </GhostButton>
            )}
          </div>
        </PropertyRow>
      </section>

      <section className="mb-10">
        <h2 className="mb-4 font-headline-sm text-headline-sm">安全基线</h2>
        <MotionChecklist />
      </section>

      {!alive && (
        <section className="mb-8 flex items-center justify-between gap-4 rounded-xl bg-tertiary-fixed/70 px-4 py-3 text-on-tertiary-fixed">
          <div className="flex items-center gap-3">
            <span className="material-symbols-outlined text-[18px] text-on-tertiary-fixed-variant">info</span>
            <span className="font-body-sm text-body-sm">选择代理后「应用配置」，再「启动核心」</span>
          </div>
          <GhostButton onClick={() => void run("应用", api.apply)} disabled={!!busy}>
            应用
          </GhostButton>
        </section>
      )}

      <footer className="flex flex-wrap items-center gap-2.5 pt-2">
        <OutlineButton disabled={!!busy} onClick={() => void run("检查", () => api.check())}>
          连通性检查
        </OutlineButton>
      </footer>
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

function OutlineButton(props: ButtonHTMLAttributes<HTMLButtonElement>) {
  return (
    <button
      type="button"
      className="rounded-lg border border-outline-variant px-3.5 py-1.5 font-label-md text-label-md text-on-surface transition-colors hover:bg-surface-container disabled:opacity-40"
      {...props}
    />
  );
}