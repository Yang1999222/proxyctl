import { useTheme } from "./ThemeProvider";
import { type AppearanceMode, PALETTES, type PaletteId } from "./tokens";

const MODES: { id: AppearanceMode; label: string; icon: string }[] = [
  { id: "system", label: "跟随系统", icon: "desktop_windows" },
  { id: "light", label: "浅色", icon: "light_mode" },
  { id: "dark", label: "深色", icon: "dark_mode" },
];

export function AppearancePanel({ compact = false }: { compact?: boolean }) {
  const { appearance, paletteId, resolved, setAppearance, setPaletteId } = useTheme();
  const notion = PALETTES.find((p) => p.id === "notion") ?? PALETTES[0];

  return (
    <div>
      <p className="mb-2 font-label-md text-label-md text-on-surface-variant">主题模式</p>
      <div className={compact ? "mb-4 flex rounded-lg border border-outline-variant p-0.5" : "mb-4 grid gap-2 sm:grid-cols-3"}>
        {MODES.map((mode) => {
          const selected = appearance === mode.id;
          return (
            <button
              key={mode.id}
              type="button"
              className={
                compact
                  ? [
                      "flex-1 rounded-md px-2 py-1.5 font-label-md text-label-md transition-colors",
                      selected
                        ? "bg-surface-container-highest text-on-surface"
                        : "text-on-surface-variant hover:text-on-surface",
                    ].join(" ")
                  : [
                      "flex items-center justify-between rounded-xl border px-3 py-2.5 text-left transition-colors",
                      selected
                        ? "border-primary bg-surface-container-lowest text-on-surface"
                        : "border-outline-variant bg-surface-container-lowest text-on-surface-variant hover:bg-surface-container",
                    ].join(" ")
              }
              onClick={() => setAppearance(mode.id)}
            >
              <span className="inline-flex items-center gap-2 font-body-sm text-body-sm">
                <span className="material-symbols-outlined text-[18px]">{mode.icon}</span>
                {mode.label}
              </span>
              {!compact && selected ? (
                <span className="material-symbols-outlined text-[18px] text-secondary">check_circle</span>
              ) : null}
            </button>
          );
        })}
      </div>

      <p className="mb-2 font-label-md text-label-md text-on-surface-variant">
        主色调
        <span className="ml-2 font-mono-sm text-mono-sm text-outline">
          {resolved === "dark" ? "暗" : "亮"}
        </span>
      </p>
      <div className="grid grid-cols-2 gap-2">
        {PALETTES.map((p) => (
          <button
            key={p.id}
            type="button"
            className={[
              "flex items-center gap-2 rounded-lg border px-2.5 py-2 text-left transition-colors",
              paletteId === p.id
                ? "border-secondary bg-surface-container-high"
                : "border-outline-variant hover:bg-surface-container",
            ].join(" ")}
            onClick={() => setPaletteId(p.id as PaletteId)}
          >
            <span
              className="h-4 w-4 shrink-0 rounded-full border border-outline-variant"
              style={{ background: p.swatch }}
            />
            <span className="font-body-sm text-body-sm">
              {p.id === "notion" ? `炭黑主色 · ${notion.swatch}` : p.label}
            </span>
          </button>
        ))}
      </div>
    </div>
  );
}
