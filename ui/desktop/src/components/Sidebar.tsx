import type { ReactNode } from "react";
import { NavLink, useLocation } from "react-router-dom";
import { useEffect, useState } from "react";
import { api, type Status } from "../api";
import { useAdvanced } from "../lib/advanced";

export type SidebarItem = {
  to: string;
  label: string;
  icon: string;
  end?: boolean;
  advanced?: boolean;
};

/** Shared desktop sidebar: 概览 → 住宅槽（高级）→ 来源 → 节点 → 测速 → 链路 → 环境 → AI 账号 → 连接 → 诊断 */
export const SIDEBAR_PRIMARY: SidebarItem[] = [
  { to: "/overview", label: "概览", icon: "dashboard", end: true },
  { to: "/residential", label: "住宅槽", icon: "cottage", advanced: true },
  { to: "/sources", label: "来源", icon: "cloud" },
  { to: "/nodes", label: "节点", icon: "view_list" },
  { to: "/speedtest", label: "测速", icon: "speed" },
  { to: "/routes", label: "链路", icon: "link" },
  { to: "/profiles", label: "环境", icon: "workspaces" },
  { to: "/ai-accounts", label: "AI 账号", icon: "person" },
  { to: "/connections", label: "连接", icon: "device_hub" },
  { to: "/diagnostics", label: "诊断", icon: "manage_search" },
];

export const SIDEBAR_FOOTER: SidebarItem[] = [
  { to: "/appearance", label: "外观与配色", icon: "palette" },
  { to: "/history", label: "更新记录", icon: "history" },
  { to: "/about", label: "关于", icon: "info" },
];

function navClass(active: boolean) {
  return ["pc-nav-item", active ? "is-active" : ""].filter(Boolean).join(" ");
}

function FooterLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <NavLink to={to} className={({ isActive }) => navClass(isActive)}>
      {children}
    </NavLink>
  );
}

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
  const items = SIDEBAR_PRIMARY.filter((item) => !item.advanced || advanced);

  return (
    <aside
      className="pc-sidebar fixed bottom-0 left-0 top-0 z-20 flex flex-col border-r border-outline-variant bg-surface-container-low"
      data-testid="app-sidebar"
    >
      <div className="flex h-full flex-col justify-between px-3 py-4">
        <div>
          <div className="mb-4 flex items-center gap-2.5 px-2.5 py-2">
            <div className="flex h-7 w-7 items-center justify-center rounded-md bg-primary text-on-primary">
              <span className="material-symbols-outlined text-[16px]">terminal</span>
            </div>
            <div className="flex min-w-0 flex-col">
              <span className="font-title-lg text-title-lg leading-tight text-on-surface">proxyctl</span>
              <span className="font-mono-sm text-mono-sm leading-tight text-outline">SOCKS5 / HTTP</span>
            </div>
          </div>

          <nav aria-label="主导航" className="flex flex-col gap-0.5">
            {items.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) => {
                  const active =
                    isActive || (item.to === "/routes" && pathname.startsWith("/rules-dns"));
                  return navClass(active);
                }}
              >
                <span className="material-symbols-outlined text-[18px]">{item.icon}</span>
                <span>{item.label}</span>
                {item.advanced ? (
                  <span className="ml-auto rounded-full border border-outline-variant px-1.5 py-0.5 font-label-sm text-label-sm text-outline">
                    高级
                  </span>
                ) : null}
              </NavLink>
            ))}
          </nav>
        </div>

        <div className="space-y-0.5 border-t border-outline-variant px-0 pt-3">
          {SIDEBAR_FOOTER.map((item) => (
            <FooterLink key={item.to} to={item.to}>
              <span className="material-symbols-outlined text-[16px]">{item.icon}</span>
              {item.label}
            </FooterLink>
          ))}
          <div
            className="mt-2 flex items-center gap-1.5 px-2.5 py-1 font-label-md text-label-md text-on-surface-variant"
            data-testid="sidebar-status"
          >
            <span
              className={[
                "h-1.5 w-1.5 rounded-full",
                alive ? "bg-secondary" : "bg-outline",
              ].join(" ")}
            />
            <span>{alive ? "运行中" : "已停止"}</span>
          </div>
        </div>
      </div>
    </aside>
  );
}
