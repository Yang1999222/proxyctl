import { useCallback, useEffect, useMemo, useState } from "react";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { Sidebar, SIDEBAR_GROUPS } from "./Sidebar";
import { HelpModal, useHelpHotkey } from "./HelpModal";
import { AdvancedProvider, useAdvanced } from "../lib/advanced";
import { api, type DesktopAppInfo, type Status } from "../api";

const COLLAPSE_KEY = "proxyctl-ui-sidebar-collapsed";

type Crumb = { group: string; page: string };

function breadcrumbFor(pathname: string): Crumb {
  if (pathname === "/" || pathname === "/overview" || pathname === "/workbench") {
    return { group: "工作空间", page: "工作台" };
  }
  if (pathname.startsWith("/rules-dns")) return { group: "网络管理", page: "规则与 DNS" };
  if (pathname.startsWith("/residential")) return { group: "网络管理", page: "住宅槽" };
  if (pathname.startsWith("/appearance")) return { group: "外观切换", page: "外观与配色" };
  if (pathname.startsWith("/history")) return { group: "帮助与关于", page: "更新记录" };
  if (pathname.startsWith("/about")) return { group: "帮助与关于", page: "关于" };
  for (const group of SIDEBAR_GROUPS) {
    const hit = group.items.find((item) => pathname === item.to || pathname.startsWith(`${item.to}/`));
    if (hit) return { group: group.label, page: hit.label };
  }
  return { group: "工作空间", page: "工作台" };
}

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSE_KEY) === "1";
  } catch {
    return false;
  }
}

function ProtectionDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { enabled: advanced, loaded, setEnabled } = useAdvanced();
  const [status, setStatus] = useState<Status | null>(null);
  const [app, setApp] = useState<DesktopAppInfo | null>(null);
  const [err, setErr] = useState("");

  useEffect(() => {
    if (!open) return;
    void api.status().then(setStatus).catch(() => setStatus(null));
    void api.desktopApp().then(setApp).catch(() => setApp(null));
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  const port = status?.port;
  const listen = status?.core.controller_alive && port ? `127.0.0.1:${port}` : "未监听";
  const channel =
    app?.goos === "windows" ? "Windows 命名管道" : app?.goos ? "Unix socket" : "本机通道";

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4"
      role="dialog"
      aria-modal="true"
      aria-labelledby="protection-dialog-title"
      onClick={onClose}
    >
      <div
        className="w-full max-w-md rounded-lg border border-outline-variant bg-surface-container-lowest p-5"
        onClick={(event) => event.stopPropagation()}
      >
        <h2 id="protection-dialog-title" className="font-headline-sm text-headline-sm text-on-surface">
          运行与保护
        </h2>
        <dl className="mt-3 divide-y divide-outline-variant font-body-sm text-body-sm">
          <div className="flex items-center justify-between gap-3 py-2.5">
            <dt className="text-on-surface-variant">认证监听</dt>
            <dd className="font-mono-sm text-mono-sm text-on-surface">{listen}</dd>
          </div>
          <div className="flex items-center justify-between gap-3 py-2.5">
            <dt className="text-on-surface-variant">控制通道</dt>
            <dd className="text-on-surface">{channel}</dd>
          </div>
          <div className="flex items-center justify-between gap-3 py-2.5">
            <dt className="text-on-surface-variant">兜底策略</dt>
            <dd className="font-mono-sm text-mono-sm text-on-surface">MATCH,REJECT</dd>
          </div>
          <div className="flex items-center justify-between gap-3 py-2.5">
            <dt className="text-on-surface-variant">域名解析</dt>
            <dd className="text-on-surface">要求远程解析</dd>
          </div>
        </dl>
        <label className="mt-3 flex items-center gap-2 font-body-sm text-body-sm text-on-surface">
          <input
            type="checkbox"
            checked={advanced}
            disabled={!loaded}
            onChange={() => {
              void setEnabled(!advanced).catch((ex) => setErr(ex instanceof Error ? ex.message : String(ex)));
            }}
          />
          高级功能
        </label>
        <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">
          关闭后隐藏住宅槽等高级入口。未匹配流量保持拒绝，不回退直连。明文代理地址只通过显式复制提供。
        </p>
        {err ? <p className="mt-2 font-body-sm text-body-sm text-danger">{err}</p> : null}
        <div className="mt-4 flex justify-end">
          <button type="button" className="pc-btn pc-btn-secondary" onClick={onClose}>
            关闭
          </button>
        </div>
      </div>
    </div>
  );
}

function ShellFrame() {
  const [helpOpen, setHelpOpen] = useState(false);
  const [protectionOpen, setProtectionOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(readCollapsed);
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const isFullWidth = pathname === "/routes" || pathname.startsWith("/routes/");
  const crumb = useMemo(() => breadcrumbFor(pathname), [pathname]);
  const openHelp = useCallback(() => setHelpOpen(true), []);
  const closeHelp = useCallback(() => setHelpOpen(false), []);
  useHelpHotkey(openHelp);

  const toggleCollapsed = useCallback(() => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(COLLAPSE_KEY, next ? "1" : "0");
      } catch {
        /* ignore */
      }
      return next;
    });
  }, []);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.ctrlKey && event.shiftKey && event.key.toLowerCase() === "s") {
        event.preventDefault();
        toggleCollapsed();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [toggleCollapsed]);

  return (
    <div
      className={[
        "min-h-screen bg-background text-on-surface selection:bg-secondary-container selection:text-on-surface",
        collapsed ? "pc-shell is-collapsed" : "pc-shell",
      ].join(" ")}
    >
      {collapsed ? null : (
        <Sidebar
          onOpenProtection={() => setProtectionOpen(true)}
          onOpenAppearance={() => navigate("/appearance")}
          onOpenHelp={openHelp}
        />
      )}
      <HelpModal open={helpOpen} onClose={closeHelp} />
      <ProtectionDialog open={protectionOpen} onClose={() => setProtectionOpen(false)} />
      <div className="pc-main flex min-h-screen flex-col bg-background">
        <header className="pc-topbar flex h-11 shrink-0 items-center gap-1 border-b border-outline-variant px-3">
          <button
            type="button"
            className="pc-btn pc-btn-secondary h-8 w-8 p-0"
            aria-label="切换侧栏"
            title="切换侧栏"
            onClick={toggleCollapsed}
          >
            <span className="material-symbols-outlined text-[18px]">left_panel_close</span>
          </button>
          <button
            type="button"
            className="pc-btn pc-btn-secondary h-8 w-8 p-0"
            aria-label="后退"
            title="后退"
            onClick={() => navigate(-1)}
          >
            <span className="material-symbols-outlined text-[18px]">chevron_left</span>
          </button>
          <button
            type="button"
            className="pc-btn pc-btn-secondary h-8 w-8 p-0"
            aria-label="前进"
            title="前进"
            onClick={() => navigate(1)}
          >
            <span className="material-symbols-outlined text-[18px]">chevron_right</span>
          </button>
          <nav aria-label="面包屑" className="ml-2 font-label-md text-label-md text-on-surface-variant">
            <span>{crumb.group}</span>
            <span className="px-1.5 text-outline">/</span>
            <span className="text-on-surface">{crumb.page}</span>
          </nav>
        </header>
        <main className="min-h-0 flex-1">
          {isFullWidth ? (
            <div className="w-full">
              <Outlet />
            </div>
          ) : (
            <div className="pc-page">
              <Outlet />
            </div>
          )}
        </main>
        <footer className="flex h-8 shrink-0 items-center justify-end border-t border-outline-variant px-4 font-label-sm text-label-sm text-outline">
          本机控制面 · 响应不含明文凭据
        </footer>
      </div>
    </div>
  );
}

export function AppShell() {
  return (
    <AdvancedProvider>
      <ShellFrame />
    </AdvancedProvider>
  );
}
