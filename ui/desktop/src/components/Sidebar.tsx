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

export type SidebarGroup = {
  label: string;
  items: SidebarItem[];
};

/** Grouped desktop sidebar for the 2026-12-21 shell. 住宅槽 stays behind 高级. */
export const SIDEBAR_GROUPS: SidebarGroup[] = [
  {
    label: "工作空间",
    items: [
      { to: "/workbench", label: "工作台", icon: "grid_view", end: true },
      { to: "/ai-accounts", label: "AI 账号", icon: "person" },
      { to: "/profiles", label: "运行环境", icon: "folder" },
      { to: "/clients", label: "客户端管理", icon: "desktop_windows" },
      { to: "/credentials", label: "凭据管理", icon: "lock" },
    ],
  },
  {
    label: "网络管理",
    items: [
      { to: "/sources", label: "来源", icon: "cloud" },
      { to: "/nodes", label: "节点", icon: "change_history" },
      { to: "/speedtest", label: "测速", icon: "speed" },
      { to: "/routes", label: "链路", icon: "link" },
      { to: "/residential", label: "住宅槽", icon: "cottage", advanced: true },
    ],
  },
  {
    label: "监控与诊断",
    items: [
      { to: "/connections", label: "连接", icon: "device_hub" },
      { to: "/diagnostics", label: "诊断", icon: "monitor_heart" },
      { to: "/records", label: "运行记录", icon: "history" },
    ],
  },
];

export const SIDEBAR_PRIMARY: SidebarItem[] = SIDEBAR_GROUPS.flatMap((group) => group.items);

function navClass(active: boolean) {
  return ["pc-nav-item", active ? "is-active" : ""].filter(Boolean).join(" ");
}

function FooterButton({
  icon,
  children,
  onClick,
  expanded,
}: {
  icon: string;
  children: ReactNode;
  onClick: () => void;
  expanded?: boolean;
}) {
  return (
    <button type="button" className={navClass(false)} onClick={onClick} aria-expanded={expanded}>
      <span className="material-symbols-outlined text-[18px]">{icon}</span>
      {children}
    </button>
  );
}

function itemActive(item: SidebarItem, pathname: string, isActive: boolean) {
  if (item.to === "/workbench" && (pathname === "/" || pathname === "/overview" || pathname === "/workbench")) {
    return true;
  }
  if (item.to === "/routes" && pathname.startsWith("/rules-dns")) return true;
  return isActive;
}

export function Sidebar({
  onOpenProtection,
  onOpenAppearance,
  onOpenHelp,
}: {
  onOpenProtection: () => void;
  onOpenAppearance: () => void;
  onOpenHelp: () => void;
}) {
  const [status, setStatus] = useState<Status | null>(null);
  const { enabled: advanced } = useAdvanced();
  const { pathname } = useLocation();
  const [helpOpen, setHelpOpen] = useState(false);

  useEffect(() => {
    const tick = () => void api.status().then(setStatus).catch(() => setStatus(null));
    tick();
    const t = setInterval(tick, 5000);
    return () => clearInterval(t);
  }, []);

  const alive = status?.core.controller_alive;

  return (
    <aside
      className="pc-sidebar fixed bottom-0 left-0 top-0 z-20 flex flex-col border-r border-outline-variant bg-surface-container-low"
      data-testid="app-sidebar"
    >
      <div className="flex h-full flex-col justify-between px-3 py-3">
        <div className="min-h-0 overflow-y-auto">
          <div className="mb-3 flex items-center gap-2 px-2.5 py-1.5">
            <div className="flex h-6 w-6 items-center justify-center rounded bg-primary text-on-primary">
              <span className="material-symbols-outlined text-[14px]">terminal</span>
            </div>
            <span className="font-title-lg text-title-lg leading-tight text-on-surface">proxyctl</span>
          </div>

          <nav aria-label="主导航" className="flex flex-col">
            {SIDEBAR_GROUPS.map((group) => {
              const items = group.items.filter((item) => !item.advanced || advanced);
              if (items.length === 0) return null;
              return (
                <div key={group.label} className="mb-2">
                  <div className="px-2.5 pb-1 pt-2 font-label-sm text-label-sm text-outline">{group.label}</div>
                  <div className="flex flex-col gap-0.5">
                    {items.map((item) => (
                      <NavLink
                        key={item.to}
                        to={item.to}
                        end={item.end}
                        className={({ isActive }) => navClass(itemActive(item, pathname, isActive))}
                      >
                        <span className="material-symbols-outlined text-[18px]">{item.icon}</span>
                        <span>{item.label}</span>
                        {item.advanced ? (
                          <span className="ml-auto rounded border border-outline-variant px-1.5 py-0.5 font-label-sm text-label-sm text-outline">
                            高级
                          </span>
                        ) : null}
                      </NavLink>
                    ))}
                  </div>
                </div>
              );
            })}
          </nav>
        </div>

        <div className="space-y-0.5 border-t border-outline-variant px-0 pt-3">
          <FooterButton icon="verified_user" onClick={onOpenProtection}>
            运行与保护
          </FooterButton>
          <button type="button" className={navClass(pathname === "/appearance")} onClick={onOpenAppearance}>
            <span className="material-symbols-outlined text-[18px]">contrast</span>
            外观切换
          </button>
          <div className="relative">
            <FooterButton icon="help" onClick={() => setHelpOpen((v) => !v)} expanded={helpOpen}>
              帮助与关于
            </FooterButton>
            {helpOpen ? (
              <div
                className="absolute bottom-full left-0 z-30 mb-1 w-full rounded-lg border border-outline-variant bg-surface-container-lowest p-1 shadow-sm"
                role="menu"
                aria-label="帮助与关于"
              >
                <button
                  type="button"
                  role="menuitem"
                  className={navClass(false)}
                  onClick={() => {
                    setHelpOpen(false);
                    onOpenHelp();
                  }}
                >
                  帮助
                </button>
                <NavLink to="/about" role="menuitem" className={({ isActive }) => navClass(isActive)} onClick={() => setHelpOpen(false)}>
                  关于
                </NavLink>
                <NavLink to="/history" role="menuitem" className={({ isActive }) => navClass(isActive)} onClick={() => setHelpOpen(false)}>
                  更新记录
                </NavLink>
                <NavLink to="/rules-dns" role="menuitem" className={({ isActive }) => navClass(isActive)} onClick={() => setHelpOpen(false)}>
                  规则与 DNS
                </NavLink>
              </div>
            ) : null}
          </div>
          <div
            className="mt-2 flex items-center gap-1.5 px-2.5 py-1 font-label-md text-label-md text-on-surface-variant"
            data-testid="sidebar-status"
          >
            <span className={["h-1.5 w-1.5 rounded-full", alive ? "bg-secondary" : "bg-outline"].join(" ")} />
            <span>{alive ? "核心运行中" : "已停止"}</span>
          </div>
        </div>
      </div>
    </aside>
  );
}
