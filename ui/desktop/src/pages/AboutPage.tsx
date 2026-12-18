import { useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";
import { api, type DesktopAppInfo, type DesktopSession, type DesktopUpdateCheck } from "../api";

export function AboutPage() {
  const [app, setApp] = useState<DesktopAppInfo | null>(null);
  const [session, setSession] = useState<DesktopSession | null>(null);
  const [check, setCheck] = useState<DesktopUpdateCheck | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [saved, setSaved] = useState("");

  useEffect(() => {
    void api.desktopApp().then(setApp).catch(() => setApp(null));
    void api.desktopSession().then(setSession).catch(() => setSession(null));
  }, []);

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

  return (
    <StitchLayout icon="info" title="关于与更新">
      <p className="font-body-md text-body-md text-on-surface-variant">
        桌面版不会静默安装或覆盖当前二进制。更新检查仅在您点击按钮时发起 HTTPS 请求；下载与安装由您在浏览器或包管理器中手动完成。
      </p>

      <section className="mt-6 rounded-xl border border-outline-variant bg-surface-container-low p-4">
        <h2 className="font-title-md text-title-md text-on-surface">当前版本</h2>
        <p className="mt-2 font-mono-sm text-mono-sm text-on-surface">
          {app?.app_version ?? "—"}{" "}
          <span className="text-outline">
            ({app?.goos ?? "?"}/{app?.goarch ?? "?"})
          </span>
        </p>
      </section>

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
        {err && <p className="mt-2 text-sm text-error">{err}</p>}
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