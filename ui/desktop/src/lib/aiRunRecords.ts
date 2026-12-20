import type { AIAccountView, AIRunRecord } from "../api";
import { launchLabel } from "../components/ai-accounts/labels";
import { redactDiagnosticText } from "./diagnosticSummary";

const EMAIL_RE = /[A-Z0-9._%+\-]+@[A-Z0-9.\-]+\.[A-Z]{2,}/gi;
const WIN_PATH_RE = /(?:[a-z]:[\\/]|\\\\)[^\s]+/gi;
const UNIX_PATH_RE = /(?:\/(?:home|Users|var|tmp|opt|usr|private|AppData)[^\s]*)/g;
const IPV4_RE = /\b(?:\d{1,3}\.){3}\d{1,3}\b/g;
const TOKEN_RE = /\b(password|passwd|pwd|secret|token|access_token|refresh_token|api[_-]?key)\s*[=:]\s*([^\s,;]+)/gi;
const BARE_TOKEN_RE = /\btok_[A-Za-z0-9._\-+=\/]+\b/g;

/** Strip credentials, email, full IPs, and local paths from run-record copy. */
export function sanitizeRunText(raw?: string | null): string {
  let text = (raw ?? "").trim();
  if (!text) return "";
  text = text.replace(EMAIL_RE, "[redacted]");
  text = text.replace(WIN_PATH_RE, "[redacted]");
  text = text.replace(UNIX_PATH_RE, "[redacted]");
  text = text.replace(TOKEN_RE, "$1=[redacted]");
  text = text.replace(BARE_TOKEN_RE, "[redacted]");
  text = redactDiagnosticText(text);
  text = text.replace(IPV4_RE, "[redacted]");
  return text.replace(/\s+/g, " ").trim();
}

export function isRunException(record: AIRunRecord): boolean {
  return record.kind === "blocked_launch" || record.status === "blocked";
}

export function runRecordClock(iso: string): string {
  const at = Date.parse(iso);
  if (Number.isNaN(at)) return "—";
  const d = new Date(at);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

export function runRecordEnv(record: AIRunRecord): string {
  return sanitizeRunText(record.profile_name) || "未绑定";
}

export function runRecordResult(record: AIRunRecord): string {
  const reason = sanitizeRunText(record.reason);
  const title = sanitizeRunText(record.title);
  if (isRunException(record)) {
    if (reason) return reason.includes("拦截") ? reason : `${reason}，已拦截`;
    return title || "启动已拦截";
  }
  if (record.kind === "start") return "浏览器已打开，登录待确认";
  if (record.kind === "preflight" && record.status === "ok") return "网络预检通过";
  return title || "已记录";
}

export function sessionOwnerLabel(account: AIAccountView): string {
  if (!account.profile_bound) return "未配置";
  return launchLabel(account.launch_method);
}

export function vaultLabel(goos?: string | null): string {
  if (goos === "windows") return "Windows 凭据管理器";
  if (goos === "darwin") return "macOS 钥匙串";
  return "系统凭据库";
}
