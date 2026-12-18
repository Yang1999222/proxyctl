export type UnlockEntry = {
  status: "unlocked" | "blocked" | "unknown";
  region?: string;
  checked_at?: string;
  source?: string;
};

export type NodeMeta = { unlock?: Record<string, UnlockEntry> };

const LABELS: Record<string, string> = {
  netflix: "NF",
  youtube: "YT",
  disney: "DSN",
  openai: "AI",
};

export function unlockSummaryChips(meta?: NodeMeta): string[] {
  if (!meta?.unlock) return [];
  const out: string[] = [];
  for (const [key, e] of Object.entries(meta.unlock)) {
    const label = LABELS[key] ?? key;
    if (e.status === "unlocked") {
      out.push(e.region ? `${label}·${e.region}` : label);
    } else if (e.status === "blocked") {
      out.push(`${label}×`);
    }
  }
  return out;
}

export function nodeHasUnlockMeta(meta?: NodeMeta): boolean {
  return !!meta?.unlock && Object.keys(meta.unlock).length > 0;
}

export function nodeHasUnlockedService(meta: NodeMeta | undefined, service: string): boolean {
  const e = meta?.unlock?.[service];
  return e?.status === "unlocked";
}