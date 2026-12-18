/** P5.1 MVP — presets + route_domains until PATCH /api/diagnostics/rules. */

export type RulePresetsState = {
  google: boolean;
  stripe: boolean;
  claude: boolean;
  route_domains: string;
  last_reload_ms: number | null;
};

const LS = "proxyctl-ui-rule-presets-v1";

export const DEFAULT_RULE_PRESETS: RulePresetsState = {
  google: true,
  stripe: false,
  claude: true,
  route_domains: "accounts.google.com\npay.stripe.com",
  last_reload_ms: null,
};

export function loadRulePresets(): RulePresetsState {
  try {
    const raw = localStorage.getItem(LS);
    if (!raw) return { ...DEFAULT_RULE_PRESETS };
    return { ...DEFAULT_RULE_PRESETS, ...JSON.parse(raw) };
  } catch {
    return { ...DEFAULT_RULE_PRESETS };
  }
}

export function saveRulePresets(state: RulePresetsState) {
  localStorage.setItem(LS, JSON.stringify(state));
}