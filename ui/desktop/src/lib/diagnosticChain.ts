import type { AppliedHop } from "../api";
import { looksLikeIP, maskHostIfIP, maskLocalPath } from "./connections";
import { redactDiagnosticText } from "./diagnosticSummary";

const RESIDENTIAL_NAME = /住宅|家宽|residential|\bslot\b/i;
const RESIDENTIAL_SLOT_NAME = /^res:slot[1-3]$/i;

/** True only for hops that are actually residential, not for ordinary socks5/http nodes. */
export function hopLooksResidential(hop: AppliedHop): boolean {
  const name = (hop.name ?? "").trim();
  const source = (hop.source_name ?? "").trim();
  if (RESIDENTIAL_SLOT_NAME.test(name)) return true;
  if (source.toLowerCase() === "slot") return true;
  return RESIDENTIAL_NAME.test(`${name} ${source} ${hop.role ?? ""}`);
}

function publicHopName(hop: AppliedHop): string {
  const raw = maskLocalPath((hop.name ?? "").trim());
  if (!raw) return "未命名节点";
  if (looksLikeIP(raw)) return maskHostIfIP(raw);
  return redactDiagnosticText(raw);
}

function residentialHopLabel(hop: AppliedHop, advanced: boolean): string {
  if (!advanced) return "出口节点";
  const name = publicHopName(hop);
  return name === "未命名节点" ? "住宅落地" : name;
}

/** Format applied hops for diagnostics. Ordinary nodes keep their names; residential wording stays behind Advanced. */
export function formatDiagnosticChain(hops: AppliedHop[] | undefined, advanced: boolean, coreAlive: boolean): string {
  if (!coreAlive) return "未执行";
  const list = hops ?? [];
  if (list.length === 0) return "未应用";
  return list
    .map((hop) => (hopLooksResidential(hop) ? residentialHopLabel(hop, advanced) : publicHopName(hop)))
    .join(" → ");
}

export function coreShaLabel(core?: string): string {
  if (core === "verified") return "已校验";
  if (core === "missing") return "未安装";
  if (core === "invalid") return "校验失败";
  return "待真机校验";
}
