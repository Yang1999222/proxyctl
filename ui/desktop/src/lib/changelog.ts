export type ChangelogKind = "added" | "improved" | "fixed";

export type ChangelogGroup = {
  kind: ChangelogKind;
  label: string;
  items: string[];
};

export type ChangelogCard = {
  title: string;
  date: string;
  headline: string;
  groups: ChangelogGroup[];
};

const KIND_LABEL: Record<ChangelogKind, string> = {
  added: "新增",
  improved: "优化",
  fixed: "修复",
};

const HEADING_KIND: Record<string, ChangelogKind> = {
  新增: "added",
  优化: "improved",
  修复: "fixed",
  Added: "added",
  Improved: "improved",
  Fixed: "fixed",
};

const KIND_ORDER: ChangelogKind[] = ["added", "improved", "fixed"];

/** Split changelog markdown on ## headings and group items as 新增 / 优化 / 修复. */
export function parseChangelog(md: string): ChangelogCard[] {
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  const sections: { title: string; body: string[] }[] = [];
  let current: { title: string; body: string[] } | null = null;

  for (const line of lines) {
    if (line.startsWith("## ")) {
      if (current) sections.push(current);
      current = { title: line.slice(3).trim(), body: [] };
      continue;
    }
    if (current) current.body.push(line);
  }
  if (current) sections.push(current);

  return sections.filter((s) => s.title).map((s) => toCard(s.title, s.body));
}

function toCard(title: string, body: string[]): ChangelogCard {
  const { date, headline } = splitTitle(title);
  return { title, date, headline, groups: groupBody(body) };
}

function splitTitle(title: string): { date: string; headline: string } {
  const m = title.match(/^(\d{4}-\d{2}-\d{2})\s*[—–-]\s*(.+)$/);
  if (m) return { date: m[1], headline: m[2].trim() };
  return { date: "", headline: title };
}

function groupBody(body: string[]): ChangelogGroup[] {
  const buckets: Record<ChangelogKind, string[]> = { added: [], improved: [], fixed: [] };
  let explicit: ChangelogKind | null = null;

  for (const raw of body) {
    const line = raw.trim();
    if (!line || line === "---") continue;

    const heading = headingKind(line);
    if (heading) {
      explicit = heading;
      continue;
    }

    const item = itemText(line);
    if (!item) continue;
    const kind = explicit ?? classifyItem(item);
    buckets[kind].push(item);
  }

  return KIND_ORDER.filter((k) => buckets[k].length > 0).map((k) => ({
    kind: k,
    label: KIND_LABEL[k],
    items: buckets[k],
  }));
}

function headingKind(line: string): ChangelogKind | null {
  const text = line.replace(/^#+\s*/, "").replace(/[:：]\s*$/, "").trim();
  if (line.startsWith("#") || /^(新增|优化|修复|Added|Improved|Fixed)$/.test(text)) {
    return HEADING_KIND[text] ?? null;
  }
  return null;
}

function itemText(line: string): string {
  if (line.startsWith("- ")) return line.slice(2).trim();
  if (line.startsWith("* ")) return line.slice(2).trim();
  if (line.startsWith("#")) return "";
  if (line.startsWith("**分支：**") || line.startsWith("**项目：**")) return "";
  return line;
}

function classifyItem(text: string): ChangelogKind {
  const plain = text.replace(/[*`]/g, "");
  if (/^(修复|Fixed)\b/.test(plain) || /修复[：:]/.test(plain) || plain.includes("修复")) {
    return "fixed";
  }
  if (
    /^(优化|Improved)\b/.test(plain) ||
    /优化[：:]/.test(plain) ||
    plain.includes("优化") ||
    plain.includes("对齐")
  ) {
    return "improved";
  }
  if (/不再|空白|失败时|拒绝覆盖|未覆盖/.test(plain) && !/增加|新增|可/.test(plain)) {
    return "fixed";
  }
  return "added";
}

/** Render a changelog item as React-safe text segments (code + bold only). */
export function changelogInlineParts(text: string): { kind: "text" | "code" | "strong"; value: string }[] {
  const parts: { kind: "text" | "code" | "strong"; value: string }[] = [];
  const re = /(`[^`]+`|\*\*[^*]+\*\*)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text))) {
    if (m.index > last) parts.push({ kind: "text", value: text.slice(last, m.index) });
    const token = m[0];
    if (token.startsWith("`")) parts.push({ kind: "code", value: token.slice(1, -1) });
    else parts.push({ kind: "strong", value: token.slice(2, -2) });
    last = m.index + token.length;
  }
  if (last < text.length) parts.push({ kind: "text", value: text.slice(last) });
  return parts.length ? parts : [{ kind: "text", value: text }];
}
