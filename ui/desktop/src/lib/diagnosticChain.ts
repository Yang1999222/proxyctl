import type { AppliedHop } from "../api";
import { looksLikeIP, maskHostIfIP, maskLocalPath } from "./connections";
import { redactDiagnosticText } from "./diagnosticSummary";

const RESIDENTIAL_NAME = /住宅|家宽|静态|isp|residential|static|slot/i;

export function hopLooksResidential(hop: AppliedHop): boolean {
  const type = (hop.type ?? "").trim().toLowerCase();
  if (type === "socks5" || type === "http" || type === "https") return true;
  const hay = `${hop.name ?? ""} ${hop.source_name ?? ""} ${hop.role ?? ""}`;
  return RESIDENTIAL_NAME.test(hay);
}

function publicHopName(hop: AppliedHop): string {
  const raw = maskLocalPath((hop.name ?? "").trim());
  if (!raw) return "未命名节点";
  if (looksLikeIP(raw)) return maskHostIfIP(raw);
  return redactDiagnosticText(raw);
}

/** Format applied hops for diagnostics. Residential hop names stay hidden while Advanced is off. */
export function formatDiagnosticChain(hops: AppliedHop[] | undefined, advanced: boolean, coreAlive: boolean): string {
  if (!coreAlive) return "未执行";
  const list = hops ?? [];
  if (list.length === 0) return "未应用";
  return list
    .map((hop) => {
      if (!advanced && hopLooksResidential(hop)) return "住宅落地";
      return publicHopName(hop);
    })
    .join(" → ");
}

export function coreShaLabel(core?: string): string {
  if (core === "verified") return "已校验";
  if (core === "missing") return "未安装";
  if (core === "invalid") return "校验失败";
  return "待真机校验";
}
