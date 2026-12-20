/** P5.1 MVP — local mock until GET/PUT /api/residential/slots lands. */

import { maskHostIfIP } from "./connections";

export type SessionMode = "sticky" | "rotating";

export type ResidentialSlot = {
  index: 1 | 2 | 3;
  label: string;
  /** Masked endpoint for UI only; real URI stays in uri field locally. */
  endpoint_summary: string;
  uri: string;
  is_dynamic: boolean;
  session_mode: SessionMode;
  country: string;
};

export type ResidentialSlotsState = {
  slots: ResidentialSlot[];
  active_slot: 1 | 2 | 3;
};

const LS = "proxyctl-ui-residential-slots-v1";

const DEFAULT: ResidentialSlotsState = {
  active_slot: 1,
  slots: [
    {
      index: 1,
      label: "Slot 1 · 美国静态",
      endpoint_summary: "socks5h://***@us-static.example:1080",
      uri: "",
      is_dynamic: false,
      session_mode: "sticky",
      country: "US",
    },
    {
      index: 2,
      label: "Slot 2 · 英国静态",
      endpoint_summary: "socks5h://***@uk-static.example:1080",
      uri: "",
      is_dynamic: false,
      session_mode: "sticky",
      country: "UK",
    },
    {
      index: 3,
      label: "Slot 3 · 动态住宅",
      endpoint_summary: "rotating gateway",
      uri: "",
      is_dynamic: true,
      session_mode: "rotating",
      country: "JP",
    },
  ],
};

export function loadResidentialSlots(): ResidentialSlotsState {
  try {
    const raw = localStorage.getItem(LS);
    if (!raw) return structuredClone(DEFAULT);
    return { ...DEFAULT, ...JSON.parse(raw) };
  } catch {
    return structuredClone(DEFAULT);
  }
}

export function saveResidentialSlots(state: ResidentialSlotsState) {
  localStorage.setItem(LS, JSON.stringify(state));
}

export function maskUri(uri: string): string {
  if (!uri.trim()) return "未配置";
  try {
    const u = new URL(uri.replace(/^socks5h?:\/\//, "http://"));
    const hostName = u.hostname ? maskHostIfIP(u.hostname) : "";
    const host = hostName ? `${hostName}:${u.port || "1080"}` : "***";
    return `socks5h://***@${host}`;
  } catch {
    return "socks5h://***";
  }
}

/** UI-safe endpoint: credentials stay ***, full IPs are masked, session ids never appear. */
export function displaySlotEndpoint(summary: string): string {
  const raw = (summary || "").trim();
  if (!raw || raw === "未配置") return "未配置";
  let out = raw.replace(/^(socks5h?:\/\/)([^/@\s]+@)/i, "$1***@");
  out = out.replace(/\b((?:\d{1,3}\.){3}\d{1,3})\b/g, (ip) => maskHostIfIP(ip));
  out = out.replace(/\b(?:[0-9a-fA-F]{1,4}:){2,7}[0-9a-fA-F]{1,4}\b/g, (ip) => maskHostIfIP(ip));
  return out;
}
