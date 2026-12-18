import { useEffect, useRef, useState } from "react";
import { useTheme } from "./ThemeProvider";
import { type AppearanceMode, PALETTES, type PaletteId } from "./tokens";

export function ThemeMenu({ placement = "header" }: { placement?: "header" | "sidebar" }) {
  const { appearance, paletteId, resolved, setAppearance, setPaletteId } = useTheme();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const sidebar = placement === "sidebar";

  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, [open]);

  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        aria-expanded={open}
        aria-haspopup="dialog"
        className={
          sidebar
            ? "flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface-variant transition-colors hover:bg-surface-container hover:text-on-surface"
            : "inline-flex items-center gap-1.5 rounded-full border border-outline-variant bg-surface-container px-3 py-1.5 font-label-md text-label-md text-on-surface-variant hover:bg-surface-container-high hover:text-on-surface"
        }
        onClick={() => setOpen((v) => !v)}
      >
        <span className="material-symbols-outlined text-[18px]">palette</span>
        外观与配色
      </button>

      {open && (
        <MotionPanel
          className={[
            "absolute z-30 mt-2 w-[min(20rem,calc(100vw-2rem))] rounded-xl border border-outline-variant bg-surface-container-low p-4 shadow-none",
            sidebar ? "left-0 top-full" : "right-0 top-full",
          ].join(" ")}
          role="dialog"
          aria-label="外观与配色"
        >
          <p className="mb-2 font-label-md text-label-md text-on-surface-variant">明暗</p>
          <div className="mb-4 flex rounded-lg border border-outline-variant p-0.5">
            {(
              [
                ["system", "跟随系统"],
                ["light", "浅色"],
                ["dark", "深色"],
              ] as const
            ).map(([id, label]) => (
              <button
                key={id}
                type="button"
                className={[
                  "flex-1 rounded-md px-2 py-1.5 font-label-md text-label-md transition-colors",
                  appearance === id
                    ? "bg-surface-container-highest text-on-surface"
                    : "text-on-surface-variant hover:text-on-surface",
                ].join(" ")}
                onClick={() => setAppearance(id as AppearanceMode)}
              >
                {label}
              </button>
            ))}
          </div>

          <p className="mb-2 font-label-md text-label-md text-on-surface-variant">
            配色（Notion 风格）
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
                <span className="font-body-sm text-body-sm">{p.label}</span>
              </button>
            ))}
          </div>
        </MotionPanel>
      )}
    </div>
  );
}

function MotionPanel(props: React.HTMLAttributes<HTMLDivElement>) {
  return <div {...props} />;
}