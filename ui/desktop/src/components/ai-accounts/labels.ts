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

export function platformMark(platform: string): string {
  return platformLabel(platform).slice(0, 1);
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
  return "请在官方应用内确认";
}

export function subscriptionLabel(account: AIAccountView): string {
  const platform = platformLabel(account.platform);
  return account.plan ? `${platform} · ${account.plan}` : platform;
}

export type AccountListStatus = "unbound" | "pending" | "adapting" | "ready" | "blocked" | "running";

export function listStatus(account: AIAccountView): AccountListStatus {
  if (account.status === "running") return "running";
  if (account.status === "unbound" || !account.profile_bound) return "unbound";
  if (account.status === "blocked") return "blocked";
  if (account.launch_method === "claude_code") return "adapting";
  if (account.status === "pending_client" || account.launch_method !== "browser") return "pending";
  return "ready";
}

export function statusBadge(account: AIAccountView): { tone: StatusTone; label: string } {
  switch (listStatus(account)) {
    case "running":
      return { tone: "ok", label: "运行中" };
    case "ready":
      return { tone: "ok", label: "可预检" };
    case "blocked":
      return { tone: "fail", label: "已拦截" };
    case "pending":
      return { tone: "warn", label: "待验证" };
    case "adapting":
      return { tone: "idle", label: "待适配" };
    default:
      return { tone: "warn", label: "未绑定" };
  }
}

export const LIST_FILTERS: { value: string; label: string }[] = [
  { value: "all", label: "全部" },
  { value: "attention", label: "需处理" },
  { value: "ready", label: "可预检" },
  { value: "running", label: "运行中" },
];

export function matchesListFilter(account: AIAccountView, filter: string): boolean {
  const status = listStatus(account);
  if (filter === "attention") return status !== "ready" && status !== "running";
  if (filter === "ready") return status === "ready";
  if (filter === "running") return status === "running";
  return true;
}

export function accountTitle(account: AIAccountView): string {
  return `${account.name} · ${platformLabel(account.platform)}`;
}

export type AccountPrimaryAction = {
  id: "preflight" | "compat" | "bind" | "view" | "blocked" | "browser";
  label: string;
};

export function primaryAction(account: AIAccountView): AccountPrimaryAction {
  const status = listStatus(account);
  if (status === "running") return { id: "view", label: "查看运行" };
  if (status === "unbound") return { id: "bind", label: "去绑定" };
  if (status === "blocked") return { id: "blocked", label: "查看原因" };
  if (status === "adapting") return { id: "compat", label: "查看客户端" };
  if (status === "pending") return { id: "compat", label: "检查兼容性" };
  if (account.launch_ready) return { id: "preflight", label: "启动前检查" };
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
