import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  type AppearanceMode,
  type PaletteId,
  PALETTES,
  STORAGE_KEY,
  STORAGE_PALETTE,
  tokensToCssVars,
} from "./tokens";

type ThemeContextValue = {
  appearance: AppearanceMode;
  paletteId: PaletteId;
  resolved: "light" | "dark";
  setAppearance: (m: AppearanceMode) => void;
  setPaletteId: (id: PaletteId) => void;
};

const ThemeContext = createContext<ThemeContextValue | null>(null);

function readStoredAppearance(): AppearanceMode {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    if (v === "light" || v === "dark" || v === "system") return v;
  } catch {
    /* ignore */
  }
  return "system";
}

function readStoredPalette(): PaletteId {
  try {
    const v = localStorage.getItem(STORAGE_PALETTE) as PaletteId | null;
    if (v && PALETTES.some((p) => p.id === v)) return v;
  } catch {
    /* ignore */
  }
  return "windows";
}

function systemPrefersDark(): boolean {
  return typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: dark)").matches;
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [appearance, setAppearanceState] = useState<AppearanceMode>(readStoredAppearance);
  const [paletteId, setPaletteIdState] = useState<PaletteId>(readStoredPalette);
  const [systemDark, setSystemDark] = useState(systemPrefersDark);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = () => setSystemDark(mq.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);

  const resolved: "light" | "dark" =
    appearance === "system" ? (systemDark ? "dark" : "light") : appearance;

  const palette = useMemo(
    () => PALETTES.find((p) => p.id === paletteId) ?? PALETTES[0],
    [paletteId],
  );

  useEffect(() => {
    const tokens = resolved === "dark" ? palette.dark : palette.light;
    const root = document.documentElement;
    const vars = tokensToCssVars(tokens);
    for (const [k, v] of Object.entries(vars)) {
      root.style.setProperty(k, v);
    }
    root.dataset.palette = paletteId;
    root.dataset.theme = resolved;
    root.style.colorScheme = resolved;
  }, [palette, paletteId, resolved]);

  const setAppearance = useCallback((m: AppearanceMode) => {
    setAppearanceState(m);
    try {
      localStorage.setItem(STORAGE_KEY, m);
    } catch {
      /* ignore */
    }
  }, []);

  const setPaletteId = useCallback((id: PaletteId) => {
    setPaletteIdState(id);
    try {
      localStorage.setItem(STORAGE_PALETTE, id);
    } catch {
      /* ignore */
    }
  }, []);

  const value = useMemo(
    () => ({ appearance, paletteId, resolved, setAppearance, setPaletteId }),
    [appearance, paletteId, resolved, setAppearance, setPaletteId],
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme() {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error("useTheme outside ThemeProvider");
  return ctx;
}