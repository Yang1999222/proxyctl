export type DomainLineIssue = {
  line: number;
  value: string;
  message: string;
};

function catchAll(value: string): boolean {
  const t = value.trim().toLowerCase();
  return t === "*" || t === "*.*" || t === "*." || t === "?*" || t === "." || t === "match" || t === "match,*" || t === "all";
}

function isIPv4(value: string): boolean {
  const parts = value.split(".");
  if (parts.length !== 4) return false;
  return parts.every((p) => /^\d{1,3}$/.test(p) && Number(p) <= 255);
}

function isIPv6(value: string): boolean {
  return value.includes(":") && /^[0-9a-fA-F:]+$/.test(value);
}

/** Per-line syntax check aligned with store.NormalizeDirectDomains. */
export function domainLineIssue(raw: string): string {
  const d = raw.trim().toLowerCase();
  if (!d) return "";
  if (catchAll(d)) return "禁止写全网放行规则";
  if (/[\s,;|]/.test(d)) return "域名含非法字符";
  const host = d.startsWith("*.") ? d.slice(2) : d;
  if (!host || host === ".") return "域名不能为空或仅有点";
  if (isIPv4(host) || isIPv6(host)) return "请用域名，不要写 IP";
  if (host.includes("..") || host.startsWith("-")) return "域名格式无效";
  if (!/^[a-z0-9.-]+$/.test(host)) return "域名含非法字符";
  const labels = host.split(".");
  if (labels.some((label) => label === "" || label.startsWith("-") || label.endsWith("-"))) {
    return "域名格式无效";
  }
  return "";
}

export function domainLineIssues(text: string): DomainLineIssue[] {
  const issues: DomainLineIssue[] = [];
  text.split(/\n/).forEach((raw, idx) => {
    const value = raw.trim();
    if (!value) return;
    const message = domainLineIssue(value);
    if (message) issues.push({ line: idx + 1, value, message });
  });
  return issues;
}

export function formatDomainLineIssues(issues: DomainLineIssue[]): string {
  if (issues.length === 0) return "";
  const first = issues[0];
  const head = `第 ${first.line} 行格式无效：${first.value}`;
  if (issues.length === 1) return `${head}。${first.message}`;
  return `${head} 等 ${issues.length} 处。请手动修正或删除无效条目。`;
}
