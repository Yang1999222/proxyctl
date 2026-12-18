/** P5.1 MVP — local mock until GET/PUT /api/residential/slots lands. */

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
    const host = u.hostname ? `${u.hostname}:${u.port || "1080"}` : "***";
    return `socks5h://***@${host}`;
  } catch {
    return "socks5h://***";
  }
}