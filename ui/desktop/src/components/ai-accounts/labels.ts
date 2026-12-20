import type { AIAccountView } from "../../api";
import type { StatusTone } from "../StatusBadge";

export function platformLabel(platform: string): string {
  switch (platform) {
    case "claude":
      return "Claude";
    case "chatgpt":
      return "ChatGPT";
    case "gemini":
      return "Gemini";
    case "cursor":
      return "Cursor";
    default:
      return "其他";
  }
}

export function launchLabel(method: string): string {
  switch (method) {
    case "claude_desktop":
      return "Claude Desktop";
    case "claude_code":
      return "Claude Code";
    default:
      return "独立浏览器";
  }
}

export function loginStatusLabel(_account?: AIAccountView): string {
  return "请在客户端内确认";
}

export function statusBadge(account: AIAccountView): { tone: StatusTone; label: string } {
  switch (account.status) {
    case "running":
      return { tone: "ok", label: "运行中" };
    case "precheck_ok":
      return { tone: "ok", label: "预检通过" };
    case "blocked":
      return { tone: "fail", label: "已拦截" };
    case "pending_client":
      return { tone: "warn", label: account.launch_method === "claude_code" ? "客户端待适配" : "客户端待验证" };
    case "unbound":
      return { tone: "warn", label: "待配置" };
    default:
      return { tone: "idle", label: "待启动" };
  }
}

export const STATUS_FILTERS: { value: string; label: string }[] = [
  { value: "all", label: "全部状态" },
  { value: "idle", label: "待启动" },
  { value: "precheck_ok", label: "预检通过" },
  { value: "running", label: "运行中" },
  { value: "blocked", label: "已拦截" },
  { value: "pending_client", label: "待验证" },
  { value: "unbound", label: "待配置" },
];

export function accountTitle(account: AIAccountView): string {
  return `${account.name} · ${platformLabel(account.platform)}`;
}

export type AccountPrimaryAction = {
  id: "launch" | "compat" | "bind" | "view" | "blocked" | "browser";
  label: string;
};

export function primaryAction(account: AIAccountView): AccountPrimaryAction {
  if (account.status === "running") return { id: "view", label: "查看" };
  if (account.status === "unbound" || !account.profile_bound) return { id: "bind", label: "去绑定" };
  if (account.status === "pending_client" || account.launch_method !== "browser") {
    return { id: "compat", label: "检查兼容性" };
  }
  if (account.status === "blocked") return { id: "blocked", label: "查看原因" };
  if (account.launch_ready) return { id: "launch", label: "启动" };
  return { id: "browser", label: "改用独立浏览器" };
}

export type AccountForm = {
  name: string;
  platform: string;
  plan: string;
  notes: string;
  profile_id: string;
  launch_method: string;
};

export const emptyAccountForm = (): AccountForm => ({
  name: "",
  platform: "claude",
  plan: "",
  notes: "",
  profile_id: "",
  launch_method: "browser",
});

export function formFromAccount(account: AIAccountView): AccountForm {
  return {
    name: account.name,
    platform: account.platform || "other",
    plan: account.plan ?? "",
    notes: account.notes ?? "",
    profile_id: account.profile_id ?? "",
    launch_method: account.launch_method || "browser",
  };
}
