import type { ReactNode } from "react";
import { NavLink, useLocation } from "react-router-dom";
import { useEffect, useState } from "react";
import { api, type Status } from "../api";
import { ThemeMenu } from "../theme/ThemeMenu";
import { useAdvanced } from "../lib/advanced";

function ShellFooterLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        [
          "flex items-center gap-2 rounded-lg px-2.5 py-1.5 font-body-sm text-body-sm transition-colors",
          isActive
            ? "bg-surface-container font-medium text-on-surface"
            : "text-on-surface-variant hover:bg-surface-container hover:text-on-surface",
        ].join(" ")
      }
    >
      {children}
    </NavLink>
  );
}

/** Stitch「proxyctl 桌面 UI（Notion 风格）」侧栏信息架构 */
/** 路线图 §5：概览 → 住宅槽（高级）→ 来源 → 节点 → 测速 → 链路 → 连接 → 诊断 */
const items: { to: string; label: string; icon: string; end?: boolean; advanced?: boolean }[] = [
  { to: "/overview", label: "概览", icon: "dashboard", end: true },
  { to: "/residential", label: "住宅槽", icon: "cottage", advanced: true },
  { to: "/sources", label: "来源", icon: "dns" },
  { to: "/nodes", label: "节点", icon: "hub" },
  { to: "/speedtest", label: "测速", icon: "speed" },
  { to: "/routes", label: "链路", icon: "route" },
  { to: "/profiles", label: "环境", icon: "workspaces" },
  { to: "/ai-accounts", label: "AI 账号", icon: "person" },
  { to: "/connections", label: "连接", icon: "device_hub" },
  { to: "/diagnostics", label: "诊断", icon: "stethoscope" },
];

export function Sidebar() {
  const [status, setStatus] = useState<Status | null>(null);
  const { enabled: advanced } = useAdvanced();
  const { pathname } = useLocation();

  useEffect(() => {
    const tick = () => void api.status().then(setStatus).catch(() => setStatus(null));
    tick();
    const t = setInterval(tick, 5000);
    return () => clearInterval(t);
  }, []);

  const alive = status?.core.controller_alive;

  return (
    <aside className="fixed bottom-0 left-0 top-0 z-20 flex w-60 flex-col border-r border-outline-variant bg-surface-container-low">
      <div className="flex h-full flex-col justify-between px-3 py-4">
        <div>
          <div className="mb-4 flex items-center gap-2.5 px-2.5 py-2">
            <div className="flex h-6 w-6 items-center justify-center rounded-lg bg-surface-container-high text-on-surface-variant">
              <span className="material-symbols-outlined text-[16px]">terminal</span>
            </div>
            <div className="flex min-w-0 flex-col">
              <span className="font-title-lg text-title-lg leading-tight text-on-surface">proxyctl</span>
              <span className="font-mono-sm text-mono-sm leading-tight text-outline">SOCKS5 / HTTP</span>
            </div>
          </div>

          <nav aria-label="主导航" className="flex flex-col gap-0.5">
            {items.filter((item) => !item.advanced || advanced).map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) => {
                  const active =
                    isActive || (item.to === "/routes" && pathname.startsWith("/rules-dns"));
                  return [
                    "flex items-center gap-2.5 rounded-lg px-2.5 py-1.5 transition-colors duration-150",
                    active
                      ? "bg-surface-container font-semibold text-primary"
                      : "text-on-surface-variant hover:bg-surface-container hover:text-on-surface",
                  ].join(" ");
                }}
              >
                <span className="material-symbols-outlined text-[18px]">{item.icon}</span>
                <span className="font-body-md text-body-md">{item.label}</span>
                {item.advanced ? (
                  <span className="ml-auto rounded-full border border-outline-variant px-1.5 py-0.5 font-label-sm text-label-sm text-outline">
                    高级
                  </span>
                ) : null}
              </NavLink>
            ))}
          </nav>
        </div>

        <div className="space-y-2 px-1.5 pt-2">
          <ThemeMenu placement="sidebar" />
          <ShellFooterLink to="/history">
            <span className="material-symbols-outlined text-[16px]">history</span>
            更新记录
          </ShellFooterLink>
          <ShellFooterLink to="/about">
            <span className="material-symbols-outlined text-[16px]">info</span>
            关于
          </ShellFooterLink>
          <div
            className={[
              "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 font-label-md text-label-md",
              alive ? "bg-surface-container text-secondary" : "bg-surface-container text-outline",
            ].join(" ")}
          >
            <span
              className={[
                "h-1.5 w-1.5 rounded-full",
                alive ? "bg-secondary shadow-[0_0_6px_var(--pc-secondary)]" : "bg-outline",
              ].join(" ")}
            />
            <span>{alive ? "运行中" : "已停止"}</span>
          </div>
        </div>
      </div>
    </aside>
  );
}