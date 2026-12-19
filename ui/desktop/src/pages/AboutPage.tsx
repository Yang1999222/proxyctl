import { useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";
import { api, type DesktopAppInfo, type DesktopSession, type DesktopShortcut, type DesktopUpdateCheck } from "../api";

function dash(v?: string | null): string {
  const t = v?.trim();
  return t ? t : "—";
}

function versionCopyText(app: DesktopAppInfo | null): string {
  const version = dash(app?.app_version);
  const os = dash(app?.goos);
  const arch = dash(app?.goarch);
  return [`proxyctl 桌面版`, `版本: ${version}`, `系统: ${os}`, `架构: ${arch}`].join("\n");
}

export function AboutPage() {
  const [app, setApp] = useState<DesktopAppInfo | null>(null);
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

  async function copyVersion() {
    setCopied("");
    setErr("");
    try {
      await navigator.clipboard.writeText(versionCopyText(app));
      setCopied("已复制版本信息（不含凭据）");
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  }

  const appRows: [string, string][] = [
    ["版本", dash(app?.app_version)],
    ["系统", dash(app?.goos)],
    ["架构", dash(app?.goarch)],
    ["构建", "—"],
    ["提交", "—"],
  ];

  const securityRows: [string, string][] = [
    ["监听", "仅 127.0.0.1 回环"],
    ["认证", "强制认证"],
    ["无链路 / 失败", "MATCH,REJECT；不回退 DIRECT"],
    ["控制面", "named pipe / Unix socket"],
    ["API", "响应脱敏凭据"],
    ["明文路径", "仅显式「复制代理地址」"],
  ];

  return (
    <StitchLayout
      icon="info"
      title="关于"
      subtitle="桌面版不会静默安装或覆盖当前二进制。更新检查仅在您点击按钮时发起 HTTPS 请求；下载与安装由您在浏览器或包管理器中手动完成。"
      actions={
        <button
          type="button"
          className="rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
          onClick={() => void copyVersion()}
        >
          复制版本信息
        </button>
      }
    >
      {copied && <p className="mb-4 font-body-sm text-body-sm text-secondary">{copied}</p>}
      {err && <p className="mb-4 text-sm text-error">{err}</p>}

      <section className="mb-6 overflow-hidden rounded-xl border border-outline-variant">
        <div className="border-b border-outline-variant bg-surface-container px-4 py-2.5">
          <h2 className="font-body-md text-body-md font-medium">应用信息</h2>
        </div>
        <table className="w-full text-left font-body-sm text-body-sm">
          <tbody className="divide-y divide-outline-variant">
            {appRows.map(([label, value]) => (
              <tr key={label}>
                <td className="w-32 px-4 py-2.5 text-on-surface-variant">{label}</td>
                <td className="px-4 py-2.5 font-mono-sm text-mono-sm">{value}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className="mb-6 overflow-hidden rounded-xl border border-outline-variant">
        <div className="border-b border-outline-variant bg-surface-container px-4 py-2.5">
          <h2 className="font-body-md text-body-md font-medium">运行与安全边界</h2>
        </div>
        <table className="w-full text-left font-body-sm text-body-sm">
          <tbody className="divide-y divide-outline-variant">
            {securityRows.map(([label, value]) => (
              <tr key={label}>
                <td className="w-40 px-4 py-2.5 text-on-surface-variant">{label}</td>
                <td className="px-4 py-2.5">{value}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      {shortcut?.windows && (
        <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-4">
          <h2 className="font-title-md text-title-md text-on-surface">开始菜单快捷方式</h2>
          <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
            写入当前用户开始菜单，指向正在运行的程序，无需管理员权限。安装向导已创建同名快捷方式时不会重复添加；若同名项指向其他路径，程序拒绝覆盖。
          </p>
          <p className="mt-2 font-body-sm text-body-sm">
            {shortcut.owned ? "已指向当前程序。" : shortcut.conflict ? "同名快捷方式指向其他路径，未覆盖。" : "尚未添加。"}
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            {!shortcut.owned && !shortcut.conflict && (
              <button
                type="button"
                disabled={shortcutBusy}
                className="rounded-lg bg-primary px-4 py-2 font-label-md text-label-md text-on-primary disabled:opacity-50"
                onClick={() => void updateShortcut("create")}
              >
                {shortcutBusy ? "处理中…" : "添加到开始菜单"}
              </button>
            )}
            {shortcut.owned && (
              <button
                type="button"
                disabled={shortcutBusy}
                className="rounded-lg border border-outline-variant px-4 py-2 font-label-md text-label-md hover:bg-surface-container-high disabled:opacity-50"
                onClick={() => void updateShortcut("remove")}
              >
                {shortcutBusy ? "处理中…" : "从开始菜单移除"}
              </button>
            )}
          </div>
          {shortcutMsg && <p className="mt-2 text-sm text-secondary">{shortcutMsg}</p>}
        </section>
      )}

      <section className="mt-4 rounded-xl border border-outline-variant bg-surface-container-low p-4">
        <h2 className="font-title-md text-title-md text-on-surface">检查更新</h2>
        <button
          type="button"
          disabled={busy}
          className="mt-3 rounded-lg bg-primary px-4 py-2 font-label-md text-label-md text-on-primary disabled:opacity-50"
          onClick={() => void runCheck()}
        >
          {busy ? "检查中…" : "检查更新"}
        </button>
        {check && (
          <div className="mt-4 space-y-2 font-body-sm text-body-sm text-on-surface">
            <p>
              最新：<span className="font-mono">{check.latest_version}</span> · 当前：
              <span className="font-mono"> {check.current_version}</span>
            </p>
            {check.update_available ? (
              <p className="text-secondary">有新版本可用。请从发布页或下方链接手动下载并验证后安装。</p>
            ) : (
              <p className="text-outline">已是最新（或清单版本不高于当前）。</p>
            )}
            {check.release_page && (
              <p>
                <a
                  className="text-primary underline"
                  href={check.release_page}
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  打开发布说明
                </a>
              </p>
            )}
            {check.release_notes && <p className="text-on-surface-variant">{check.release_notes}</p>}
            {check.assets && check.assets.length > 0 && (
              <ul className="list-disc pl-5">
                {check.assets.map((a) => (
                  <li key={a.url}>
                    <a
                      className="text-primary underline"
                      href={a.url}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      {a.name}
                    </a>
                    {a.sha256 ? <span className="text-outline"> · sha256 见清单</span> : null}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </section>

      <section className="mt-4 rounded-xl border border-outline-variant bg-surface-container-low p-4">
        <h2 className="font-title-md text-title-md text-on-surface">启动提醒（可选）</h2>
        <label className="mt-3 flex cursor-pointer items-center gap-2 font-body-md text-body-md">
          <input
            type="checkbox"
            checked={!!session?.update_reminders}
            onChange={(e) => void toggleReminders(e.target.checked)}
          />
          在概览页显示「可到关于页检查更新」提示（不会自动联网）
        </label>
        {saved && <p className="mt-2 text-sm text-secondary">{saved}</p>}
      </section>
    </StitchLayout>
  );
}
