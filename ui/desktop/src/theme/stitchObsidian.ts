import type { ThemeTokens } from "./tokens";
import stitchTokens from "../../stitch/obsidian-proxy-dark.tokens.json";

/** Maps Stitch Obsidian Proxy dark named colors → desktop `ThemeTokens`. */
export function obsidianProxyDarkThemeTokens(): ThemeTokens {
  const c = stitchTokens.colors;
  return {
    background: c.background,
    surface: c.surface,
    surfaceContainerLowest: c.surfaceContainerLowest,
    surfaceContainerLow: c.surfaceContainerLow,
    surfaceContainer: c.surfaceContainer,
    surfaceContainerHigh: c.surfaceContainerHigh,
    surfaceContainerHighest: c.surfaceContainerHighest,
    onSurface: c.onSurface,
    onSurfaceVariant: c.onSurfaceVariant,
    outline: c.outline,
    outlineVariant: c.outlineVariant,
    primary: c.primary,
    primaryContainer: c.primary,
    onPrimary: c.onPrimary,
    secondary: c.secondary,
    secondaryContainer: c.secondaryContainer,
    accent: c.accent,
  };
}

export const STITCH_OBSIDIAN_DESIGN_SYSTEM_ID = stitchTokens.designSystemId;
export const STITCH_PROJECT_ID = stitchTokens.stitchProjectId;