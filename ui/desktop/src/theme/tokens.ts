/** CSS variable names applied on `document.documentElement` (see index.css @theme fallbacks). */
export type ThemeTokens = {
  background: string;
  surface: string;
  surfaceContainerLow: string;
  surfaceContainer: string;
  surfaceContainerHigh: string;
  surfaceContainerHighest: string;
  surfaceContainerLowest: string;
  onSurface: string;
  onSurfaceVariant: string;
  outline: string;
  outlineVariant: string;
  primary: string;
  primaryContainer: string;
  onPrimary: string;
  secondary: string;
  secondaryContainer: string;
  accent: string;
};

export function tokensToCssVars(t: ThemeTokens): Record<string, string> {
  return {
    "--pc-background": t.background,
    "--pc-surface": t.surface,
    "--pc-surface-container-low": t.surfaceContainerLow,
    "--pc-surface-container": t.surfaceContainer,
    "--pc-surface-container-high": t.surfaceContainerHigh,
    "--pc-surface-container-highest": t.surfaceContainerHighest,
    "--pc-surface-container-lowest": t.surfaceContainerLowest,
    "--pc-on-surface": t.onSurface,
    "--pc-on-surface-variant": t.onSurfaceVariant,
    "--pc-outline": t.outline,
    "--pc-outline-variant": t.outlineVariant,
    "--pc-primary": t.primary,
    "--pc-primary-container": t.primaryContainer,
    "--pc-on-primary": t.onPrimary,
    "--pc-secondary": t.secondary,
    "--pc-secondary-container": t.secondaryContainer,
    "--pc-accent": t.accent,
  };
}

export type PaletteId = "notion" | "cage" | "ocean" | "sage" | "dusk";

export type PaletteDef = {
  id: PaletteId;
  label: string;
  swatch: string;
  light: ThemeTokens;
  dark: ThemeTokens;
};

import { obsidianProxyDarkThemeTokens } from "./stitchObsidian";

/** Notion-inspired palettes (warm neutrals + restrained accents). */
export const PALETTES: PaletteDef[] = [
  {
    id: "notion",
    label: "Notion 经典",
    swatch: "#37352f",
    light: {
      background: "#fbfbfa",
      surface: "#f9f9f8",
      surfaceContainerLow: "#f3f4f3",
      surfaceContainer: "#eeeeed",
      surfaceContainerHigh: "#e8e8e7",
      surfaceContainerHighest: "#e2e2e2",
      surfaceContainerLowest: "#ffffff",
      onSurface: "#1a1c1c",
      onSurfaceVariant: "#49473f",
      outline: "#7a776e",
      outlineVariant: "#e9e9e7",
      primary: "#37352f",
      primaryContainer: "#37352f",
      onPrimary: "#ffffff",
      secondary: "#0f7b6c",
      secondaryContainer: "#d3ece8",
      accent: "#0f7b6c",
    },
    dark: {
      background: "#191919",
      surface: "#191919",
      surfaceContainerLow: "#202020",
      surfaceContainer: "#252525",
      surfaceContainerHigh: "#2f2f2f",
      surfaceContainerHighest: "#373737",
      surfaceContainerLowest: "#141414",
      onSurface: "#e6e6e5",
      onSurfaceVariant: "#9b9a97",
      outline: "#6f6f6b",
      outlineVariant: "rgba(255,255,255,0.09)",
      primary: "#e6e6e5",
      primaryContainer: "#e6e6e5",
      onPrimary: "#191919",
      secondary: "#4dab9a",
      secondaryContainer: "#1e3d38",
      accent: "#4dab9a",
    },
  },
  {
    id: "cage",
    label: "Cage 暗色",
    swatch: "#121212",
    light: {
      background: "#f5f5f4",
      surface: "#fafaf9",
      surfaceContainerLow: "#f0f0ef",
      surfaceContainer: "#e7e7e5",
      surfaceContainerHigh: "#dddddb",
      surfaceContainerHighest: "#d4d4d2",
      surfaceContainerLowest: "#ffffff",
      onSurface: "#0c0c0c",
      onSurfaceVariant: "#57534e",
      outline: "#78716c",
      outlineVariant: "#e7e5e4",
      primary: "#0c0c0c",
      primaryContainer: "#0c0c0c",
      onPrimary: "#fafaf9",
      secondary: "#2563eb",
      secondaryContainer: "#dbeafe",
      accent: "#16a34a",
    },
    dark: obsidianProxyDarkThemeTokens(),
  },
  {
    id: "ocean",
    label: "海洋",
    swatch: "#0f766e",
    light: {
      background: "#f7faf9",
      surface: "#f7faf9",
      surfaceContainerLow: "#eef5f4",
      surfaceContainer: "#e4eeec",
      surfaceContainerHigh: "#d9e8e5",
      surfaceContainerHighest: "#cedfdb",
      surfaceContainerLowest: "#ffffff",
      onSurface: "#0f1f1c",
      onSurfaceVariant: "#3d534f",
      outline: "#5c726d",
      outlineVariant: "#d0deda",
      primary: "#0f766e",
      primaryContainer: "#0f766e",
      onPrimary: "#ffffff",
      secondary: "#0369a1",
      secondaryContainer: "#bae6fd",
      accent: "#0d9488",
    },
    dark: {
      background: "#0b1413",
      surface: "#0f1a19",
      surfaceContainerLow: "#132220",
      surfaceContainer: "#172b28",
      surfaceContainerHigh: "#1c3531",
      surfaceContainerHighest: "#223f3a",
      surfaceContainerLowest: "#080f0e",
      onSurface: "#e2eeec",
      onSurfaceVariant: "#94a8a3",
      outline: "#5f7771",
      outlineVariant: "rgba(255,255,255,0.08)",
      primary: "#5eead4",
      primaryContainer: "#14b8a6",
      onPrimary: "#042f2e",
      secondary: "#38bdf8",
      secondaryContainer: "#0c4a6e",
      accent: "#2dd4bf",
    },
  },
  {
    id: "sage",
    label: "鼠尾草",
    swatch: "#4d7c0f",
    light: {
      background: "#fafaf8",
      surface: "#f8f8f5",
      surfaceContainerLow: "#f1f2eb",
      surfaceContainer: "#e9ebe3",
      surfaceContainerHigh: "#dfe2d8",
      surfaceContainerHighest: "#d5d9cd",
      surfaceContainerLowest: "#ffffff",
      onSurface: "#1a1c14",
      onSurfaceVariant: "#4a4f42",
      outline: "#6b715f",
      outlineVariant: "#e3e6dc",
      primary: "#3f6212",
      primaryContainer: "#4d7c0f",
      onPrimary: "#ffffff",
      secondary: "#78716c",
      secondaryContainer: "#e7e5e4",
      accent: "#65a30d",
    },
    dark: {
      background: "#141612",
      surface: "#181a15",
      surfaceContainerLow: "#1d2019",
      surfaceContainer: "#22251d",
      surfaceContainerHigh: "#2a2f24",
      surfaceContainerHighest: "#32382b",
      surfaceContainerLowest: "#10110e",
      onSurface: "#e8ebe2",
      onSurfaceVariant: "#a3a899",
      outline: "#6d7564",
      outlineVariant: "rgba(255,255,255,0.08)",
      primary: "#bef264",
      primaryContainer: "#65a30d",
      onPrimary: "#1a2e05",
      secondary: "#a8a29e",
      secondaryContainer: "#44403c",
      accent: "#84cc16",
    },
  },
  {
    id: "dusk",
    label: "薄暮",
    swatch: "#6d28d9",
    light: {
      background: "#faf9fc",
      surface: "#faf9fc",
      surfaceContainerLow: "#f3f1f7",
      surfaceContainer: "#ebe8f1",
      surfaceContainerHigh: "#e2deea",
      surfaceContainerHighest: "#d9d4e3",
      surfaceContainerLowest: "#ffffff",
      onSurface: "#1c1626",
      onSurfaceVariant: "#524a5e",
      outline: "#736b82",
      outlineVariant: "#e6e2ec",
      primary: "#5b21b6",
      primaryContainer: "#6d28d9",
      onPrimary: "#ffffff",
      secondary: "#7c3aed",
      secondaryContainer: "#ede9fe",
      accent: "#8b5cf6",
    },
    dark: {
      background: "#120f18",
      surface: "#16121f",
      surfaceContainerLow: "#1b1726",
      surfaceContainer: "#201c2d",
      surfaceContainerHigh: "#282336",
      surfaceContainerHighest: "#302a40",
      surfaceContainerLowest: "#0d0a12",
      onSurface: "#ece8f4",
      onSurfaceVariant: "#a69fb8",
      outline: "#726a86",
      outlineVariant: "rgba(255,255,255,0.08)",
      primary: "#c4b5fd",
      primaryContainer: "#7c3aed",
      onPrimary: "#1e1b4b",
      secondary: "#a78bfa",
      secondaryContainer: "#4c1d95",
      accent: "#a78bfa",
    },
  },
];

export const STORAGE_KEY = "proxyctl-ui-appearance";
export const STORAGE_PALETTE = "proxyctl-ui-palette";

export type AppearanceMode = "system" | "light" | "dark";