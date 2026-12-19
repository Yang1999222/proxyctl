export type DiagnosticSummaryStep = {
  title: string;
  state: string;
  detail: string;
};

const STATE_LABEL: Record<string, string> = {
  ok: "通过",
  fail: "失败",
  busy: "检查中",
  idle: "未检查",
  stopped: "已停止",
};

const MASK_BITS_IPV4 = 24;
const MASK_BITS_IPV6 = 48;

/** Strip credentials and full IP literals from diagnostic copy. */
export function redactDiagnosticText(input: string): string {
  if (!input) return input;
  let out = input;
  out = out.replace(/\b((?:socks5h?|https?):\/\/)([^/\s:@]+):([^/\s@]+)@/gi, "$1***:***@");
  out = out.replace(/\b([^/\s:@]+):([^/\s@]+)@(?=\d|\.|\[|[A-Za-z0-9.-]+:\d)/g, "***:***@");
  out = out.replace(
    /\b(password|passwd|pwd|secret|token|access_token|refresh_token|api[_-]?key)\s*[=:]\s*([^\s,;]+)/gi,
    "$1=[redacted]",
  );
  out = out.replace(/\b(Authorization|Proxy-Authorization)\s*:\s*[^\r\n]+/gi, "$1: [redacted]");
  out = out.replace(/\bBearer\s+[A-Za-z0-9._\-+=\/]+/gi, "Bearer [redacted]");
  return maskIPsInText(out);
}

export function buildDiagnosticSummary(steps: DiagnosticSummaryStep[]): string {
  const done = steps.filter((s) => s.state === "ok" || s.state === "fail").length;
  const passed = steps.filter((s) => s.state === "ok").length;
  const failed = steps.filter((s) => s.state === "fail").length;
  const stopped = steps.filter((s) => s.state === "stopped").length;
  const lines = [
    "proxyctl 诊断摘要",
    `完成 ${done} / ${steps.length} 项（通过 ${passed} 项 · 失败 ${failed} 项${stopped ? ` · 已停止 ${stopped} 项` : ""}）`,
    "无链路时 MATCH,REJECT；失败不回退直连。",
    "",
  ];
  for (const step of steps) {
    const label = STATE_LABEL[step.state] ?? step.state;
    lines.push(`- ${step.title}：${label}`);
    if (step.detail) lines.push(`  ${step.detail}`);
  }
  return redactDiagnosticText(lines.join("\n"));
}

function maskIPsInText(s: string): string {
  let out = "";
  let i = 0;
  while (i < s.length) {
    const v6 = scanIPv6(s.slice(i));
    if (v6.n > 0) {
      const bits = scanPrefixBits(s.slice(i + v6.n), 128);
      out += maskIPv6(v6.addr, bits.bits);
      i += v6.n + bits.n;
      continue;
    }
    const v4 = scanIPv4(s.slice(i));
    if (v4.n > 0) {
      const bits = scanPrefixBits(s.slice(i + v4.n), 32);
      out += maskIPv4(v4.parts, bits.bits);
      i += v4.n + bits.n;
      continue;
    }
    out += s[i];
    i += 1;
  }
  return out;
}

function scanPrefixBits(s: string, maxBits: number): { bits: number; n: number } {
  if (s.length < 2 || s[0] !== "/") return { bits: -1, n: 0 };
  let end = 1;
  while (end < s.length && end <= 3 && s[end] >= "0" && s[end] <= "9") end += 1;
  if (end === 1 || (end < s.length && s[end] >= "0" && s[end] <= "9")) return { bits: -1, n: 0 };
  const bits = Number(s.slice(1, end));
  if (!Number.isInteger(bits) || bits < 0 || bits > maxBits) return { bits: -1, n: 0 };
  return { bits, n: end };
}

function scanIPv4(s: string): { n: number; parts: number[] } {
  let end = 0;
  while (end < s.length && (s[end] === "." || (s[end] >= "0" && s[end] <= "9"))) end += 1;
  while (end > 0 && s[end - 1] === ".") end -= 1;
  const segs = s.slice(0, end).split(".");
  if (segs.length !== 4) return { n: 0, parts: [] };
  const parts: number[] = [];
  for (const seg of segs) {
    if (!/^\d{1,3}$/.test(seg)) return { n: 0, parts: [] };
    const n = Number(seg);
    if (n > 255) return { n: 0, parts: [] };
    parts.push(n);
  }
  return { n: end, parts };
}

function maskIPv4(parts: number[], bits: number): string {
  const limit = bits < 0 || bits > MASK_BITS_IPV4 ? MASK_BITS_IPV4 : bits;
  const masked = parts.map((p, i) => {
    const bitStart = i * 8;
    if (limit >= bitStart + 8) return p;
    if (limit <= bitStart) return 0;
    const keep = limit - bitStart;
    return p & ((0xff << (8 - keep)) & 0xff);
  });
  return `${masked.join(".")}/${limit}`;
}

function scanIPv6(s: string): { addr: string; n: number } {
  let end = 0;
  while (end < s.length && isIPv6TextByte(s[end])) end += 1;
  if ((s.slice(0, end).match(/:/g) ?? []).length < 2) return { addr: "", n: 0 };
  while (end > 0) {
    const candidate = s.slice(0, end);
    if (isIPv6(candidate)) return { addr: candidate, n: end };
    const c = s[end - 1];
    if (c !== "." && c !== ":") break;
    end -= 1;
  }
  return { addr: "", n: 0 };
}

function isIPv6TextByte(c: string): boolean {
  return (
    c === ":" ||
    c === "." ||
    (c >= "0" && c <= "9") ||
    (c >= "a" && c <= "f") ||
    (c >= "A" && c <= "F")
  );
}

function isIPv6(raw: string): boolean {
  if (!raw.includes(":")) return false;
  try {
    const host = raw.includes("%") ? raw.slice(0, raw.indexOf("%")) : raw;
    return new URL(`http://[${host}]/`).hostname.includes(":");
  } catch {
    return false;
  }
}

function maskIPv6(raw: string, bits: number): string {
  const host = raw.includes("%") ? raw.slice(0, raw.indexOf("%")) : raw;
  const expanded = expandIPv6(host);
  if (!expanded) return "[redacted-ip]";
  const limit = bits < 0 || bits > MASK_BITS_IPV6 ? MASK_BITS_IPV6 : bits;
  const groups = expanded.map((g, i) => {
    const bitStart = i * 16;
    if (limit >= bitStart + 16) return g;
    if (limit <= bitStart) return 0;
    const keep = limit - bitStart;
    return g & ((0xffff << (16 - keep)) & 0xffff);
  });
  return `${compressIPv6(groups)}/${limit}`;
}

function expandIPv6(raw: string): number[] | null {
  const text = raw.toLowerCase();
  if (text.startsWith("::ffff:") && text.includes(".")) {
    const v4 = scanIPv4(text.slice(7));
    if (v4.n === 0) return null;
    return [0, 0, 0, 0, 0, 0xffff, (v4.parts[0] << 8) | v4.parts[1], (v4.parts[2] << 8) | v4.parts[3]];
  }
  const halves = text.split("::");
  if (halves.length > 2) return null;
  const parse = (part: string): number[] | null => {
    if (!part) return [];
    const out: number[] = [];
    for (const g of part.split(":")) {
      if (g.includes(".")) {
        const v4 = scanIPv4(g);
        if (v4.n !== g.length) return null;
        out.push((v4.parts[0] << 8) | v4.parts[1], (v4.parts[2] << 8) | v4.parts[3]);
        continue;
      }
      if (!/^[0-9a-f]{1,4}$/.test(g)) return null;
      out.push(parseInt(g, 16));
    }
    return out;
  };
  const head = parse(halves[0] ?? "");
  const tail = halves.length === 2 ? parse(halves[1] ?? "") : [];
  if (!head || !tail) return null;
  if (halves.length === 1) return head.length === 8 ? head : null;
  const fill = 8 - head.length - tail.length;
  if (fill < 0) return null;
  return [...head, ...Array(fill).fill(0), ...tail];
}

function compressIPv6(groups: number[]): string {
  const hex = groups.map((g) => g.toString(16));
  let bestStart = -1;
  let bestLen = 0;
  let curStart = -1;
  let curLen = 0;
  for (let i = 0; i <= hex.length; i++) {
    if (i < hex.length && hex[i] === "0") {
      if (curStart < 0) curStart = i;
      curLen += 1;
    } else {
      if (curLen > bestLen) {
        bestStart = curStart;
        bestLen = curLen;
      }
      curStart = -1;
      curLen = 0;
    }
  }
  if (bestLen < 2) return hex.join(":");
  const left = hex.slice(0, bestStart).join(":");
  const right = hex.slice(bestStart + bestLen).join(":");
  if (!left && !right) return "::";
  if (!left) return `::${right}`;
  if (!right) return `${left}::`;
  return `${left}::${right}`;
}
