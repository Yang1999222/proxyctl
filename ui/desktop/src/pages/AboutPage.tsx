import { useEffect, useState } from "react";
import { StatusBadge } from "../components/StatusBadge";
import {
  api,
  type DesktopAppInfo,
  type DesktopSession,
  type DesktopShortcut,
  type DesktopUpdateCheck,
  type Status,
} from "../api";
import { formatCoreVersion } from "../lib/format";

const FALLBACK_CORE_COMPAT = "v1.19.x";
const PENDING = "待确认";
const REPO_URL = "https://github.com/Yang1999222/proxyctl";

const headerBtn =
  "inline-flex items-center gap-1.5 rounded-md border border-outline-variant bg-surface-container-lowest px-2.5 py-1.5 font-label-md text-label-md text-on-surface hover:bg-surface-container disabled:opacity-50";

function dash(v?: string | null): string {
  const t = v?.trim();
  return t ? t : "—";
}

function displayVersion(v?: string | null): string {
  const t = dash(v);
  if (t === "—") return t;
  return t.startsWith("v") || t.startsWith("V") ? t : `v${t}`;
}

function versionCopyText(app: DesktopAppInfo | null, core: string): string {
  return [
    `proxyctl 桌面版`,
    `版本: ${displayVersion(app?.app_version)}`,
    `系统: ${dash(app?.goos)}`,
    `架构: ${dash(app?.goarch)}`,
    `核心: ${core}`,
  ].join("\n");
}

function coreEngineLabel(app: DesktopAppInfo | null, status: Status | null): string {
  const live = formatCoreVersion(status?.core.version);
  if (live) return live.toLowerCase().startsWith("mihomo") ? live.replace(/^mihomo/i, "Mihomo") : `Mihomo ${live}`;
  const locked = app?.core_compat?.trim();
  if (locked) return locked.toLowerCase().startsWith("mihomo") ? locked : `Mihomo ${locked}`;
  return `Mihomo ${FALLBACK_CORE_COMPAT}`;
}

function InfoTable({ rows }: { rows: { label: string; value: string; href?: string; pending?: boolean; mono?: boolean }[] }) {
  return (
    <div className="overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
      <table className="w-full text-left font-body-sm text-body-sm">
        <tbody className="divide-y divide-outline-variant">
          {rows.map((row) => (
            <tr key={row.label}>
              <td className="w-40 px-4 py-3 text-on-surface-variant">{row.label}</td>
              <td className="px-4 py-3 text-on-surface">
                {row.pending ? (
                  <span className="text-on-surface-variant">{row.value}</span>
                ) : row.href ? (
                  <a className="text-primary underline" href={row.href} target="_blank" rel="noopener noreferrer">
                    {row.value}
                  </a>
                ) : (
                  <span className={row.mono ? "font-mono-sm text-mono-sm" : undefined}>{row.value}</span>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const SECURITY_ITEMS: { icon: string; title: string; detail: string }[] = [
  {
    icon: "verified_user",
    title: "仅回环监听",
    detail: "仅监听 127.0.0.1，allow-lan=false，不向局域网或公网暴露代理端口",
  },
  {
    icon: "folder_open",
    title: "强制认证与本地存储",
    detail: "本地代理启用强制认证，配置仅保存在本地。本页不展示本地路径",
  },
  {
    icon: "gpp_maybe",
    title: "Fail-Closed 断链保护",
    detail: "异常或无可用链路时默认 MATCH,REJECT，不回退直连",
  },
  {
    icon: "security",
    title: "控制面隔离",
    detail: "控制面使用 named pipe / Unix socket，不暴露 TCP external-controller。API 响应脱敏凭据",
  },
];

export function AboutPage() {
  const [app, setApp] = useState<DesktopAppInfo | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [session, setSession] = useState<DesktopSession | null>(null);
  const [check, setCheck] = useState<DesktopUpdateCheck | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [saved, setSaved] = useState("");
  const [copied, setCopied] = useState("");
  const [shortcut, setShortcut] = useState<DesktopShortcut | null>(null);
  const [shortcutBusy, setShortcutBusy] = useState(false);
  const [shortcutMsg, setShortcutMsg] = useState("");

  useEffect(() => {
    void api.desktopApp().then(setApp).catch(() => setApp(null));
    void api.status().then(setStatus).catch(() => setStatus(null));
    void api.desktopSession().then(setSession).catch(() => setSession(null));
    void api.desktopShortcut().then(setShortcut).catch(() => setShortcut(null));
  }, []);

  async function updateShortcut(kind: "create" | "remove") {
    setShortcutBusy(true);
    setShortcutMsg("");
    setErr("");
    try {
      const next = kind === "create" ? await api.createDesktopShortcut() : await api.removeDesktopShortcut();
      setShortcut(next);
      setShortcutMsg(kind === "create" ? "已添加到当前用户开始菜单" : "已从开始菜单移除");
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
      void api.desktopShortcut().then(setShortcut).catch(() => {});
    } finally {
      setShortcutBusy(false);
    }
  }

  async function runCheck() {
    setBusy(true);
    setErr("");
    setCheck(null);
    try {
      setCheck(await api.desktopUpdateCheck());
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  async function toggleReminders(on: boolean) {
    setSaved("");
    try {
      const s = await api.patchDesktopSession({ update_reminders: on });
      setSession(s);
      setSaved(on ? "已开启启动提醒（仅文案，不会自动下载）" : "已关闭启动提醒");
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  const coreLabel = coreEngineLabel(app, status);
  const alive = !!status?.core.controller_alive;
  const shortcutReady = !!shortcut?.windows;
  const shortcutDisabled = shortcutBusy || !shortcutReady || !!shortcut?.conflict;

  async function copyVersion() {
    setCopied("");
    setErr("");
    try {
      await navigator.clipboard.writeText(versionCopyText(app, coreLabel));
      setCopied("已复制版本信息（不含凭据）");
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  function onShortcutClick() {
    if (!shortcutReady || shortcut?.conflict) return;
    void updateShortcut(shortcut.owned ? "remove" : "create");
  }

  const appRows = [
    { label: "应用名称", value: "proxyctl" },
    { label: "运行模式", value: "本机桌面控制面 · 非云服务" },
    { label: "软件版本", value: displayVersion(app?.app_version), mono: true },
    { label: "核心引擎", value: coreLabel, mono: true },
    { label: "系统", value: dash(app?.goos), mono: true },
    { label: "架构", value: dash(app?.goarch), mono: true },
  ];

  const projectRows = [
    { label: "开源协议", value: "MIT" },
    { label: "项目仓库地址", value: REPO_URL, href: REPO_URL },
    { label: "问题反馈方式", value: PENDING, pending: true },
  ];

  return (
    <div>
      <header className="mb-8 border-b border-outline-variant pb-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="font-headline-lg text-headline-lg text-on-surface">关于</h1>
              <StatusBadge tone={alive ? "ok" : "idle"} label={alive ? "本机运行" : "已停止"} />
            </div>
            <p className="mt-2 max-w-2xl font-body-sm text-body-sm text-on-surface-variant">
              以 Mihomo 为核心的本机代理管理工具
            </p>
          </div>
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            <button type="button" disabled={busy} className={headerBtn} onClick={() => void runCheck()}>
              <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                download
              </span>
              {busy ? "检查中…" : "检查更新"}
            </button>
            <button
              type="button"
              disabled={shortcutDisabled}
              className={headerBtn}
              title={
                !shortcutReady
                  ? "开始菜单快捷方式仅在 Windows 可用"
                  : shortcut?.conflict
                    ? "同名快捷方式指向其他路径，未覆盖"
                    : shortcut?.owned
                      ? "从开始菜单移除"
                      : "添加到开始菜单"
              }
              onClick={onShortcutClick}
            >
              <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
                bookmark
              </span>
              开始菜单快捷方式
            </button>
          </div>
        </div>
      </header>

      {err && <p className="mb-4 text-sm text-error">{err}</p>}
      {shortcutMsg && <p className="mb-4 font-body-sm text-body-sm text-secondary">{shortcutMsg}</p>}
      {shortcut?.conflict && (
        <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
          同名快捷方式指向其他路径，未覆盖。本页不展示本地路径。
        </p>
      )}

      {check && (
        <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest px-4 py-3">
          <p className="font-body-sm text-body-sm text-on-surface">
            最新：<span className="font-mono-sm text-mono-sm">{check.latest_version}</span>
            {" · "}
            当前：<span className="font-mono-sm text-mono-sm">{check.current_version}</span>
          </p>
          {check.update_available ? (
            <p className="mt-1 font-body-sm text-body-sm text-secondary">
              有新版本可用。请从发布页手动下载并验证后安装，桌面版不会静默安装或覆盖当前二进制。
            </p>
          ) : (
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">已是最新（或清单版本不高于当前）。</p>
          )}
          {check.release_page && (
            <p className="mt-2">
              <a className="text-primary underline" href={check.release_page} target="_blank" rel="noopener noreferrer">
                打开发布说明
              </a>
            </p>
          )}
          {check.release_notes && (
            <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">{check.release_notes}</p>
          )}
          {check.assets && check.assets.length > 0 && (
            <ul className="mt-2 list-disc pl-5 font-body-sm text-body-sm">
              {check.assets.map((a) => (
                <li key={a.url}>
                  <a className="text-primary underline" href={a.url} target="_blank" rel="noopener noreferrer">
                    {a.name}
                  </a>
                  {a.sha256 ? <span className="text-outline"> · sha256 见清单</span> : null}
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      <section className="mb-8">
        <h2 className="mb-2 font-body-md text-body-md font-medium text-on-surface">应用信息</h2>
        <InfoTable rows={appRows} />
      </section>

      <section className="mb-8">
        <h2 className="mb-2 font-body-md text-body-md font-medium text-on-surface">运行与安全边界</h2>
        <div className="overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
          <ul className="divide-y divide-outline-variant">
            {SECURITY_ITEMS.map((item) => (
              <li key={item.title} className="flex gap-3 px-4 py-3.5">
                <span className="material-symbols-outlined mt-0.5 text-[20px] text-on-surface-variant" aria-hidden="true">
                  {item.icon}
                </span>
                <div>
                  <p className="font-body-md text-body-md font-medium text-on-surface">{item.title}</p>
                  <p className="mt-0.5 font-body-sm text-body-sm text-on-surface-variant">{item.detail}</p>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </section>

      <section className="mb-8">
        <h2 className="mb-2 font-body-md text-body-md font-medium text-on-surface">项目资料与许可</h2>
        <InfoTable rows={projectRows} />
      </section>

      <label className="mb-8 flex cursor-pointer items-center gap-2 font-body-sm text-body-sm text-on-surface-variant">
        <input
          type="checkbox"
          checked={!!session?.update_reminders}
          onChange={(e) => void toggleReminders(e.target.checked)}
        />
        启动时在概览页提示可到关于页检查更新（不会自动联网）
      </label>
      {saved && <p className="-mt-6 mb-8 text-sm text-secondary">{saved}</p>}

      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-outline-variant pt-4">
        <p className={`font-body-sm text-body-sm ${copied ? "text-secondary" : "text-on-surface-variant"}`}>
          {copied || "用于本地排障与环境核对时，可复制当前版本摘要。"}
        </p>
        <button type="button" className={headerBtn} onClick={() => void copyVersion()}>
          <span className="material-symbols-outlined text-[16px]" aria-hidden="true">
            {copied ? "check" : "content_copy"}
          </span>
          {copied ? "已复制" : "复制版本信息"}
        </button>
      </div>
    </div>
  );
}
