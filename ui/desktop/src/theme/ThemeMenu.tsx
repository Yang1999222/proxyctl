import { useEffect, useRef, useState } from "react";
import { AppearancePanel } from "./AppearancePanel";

export function ThemeMenu({ placement = "header" }: { placement?: "header" | "sidebar" }) {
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
            ? "pc-nav-item w-full"
            : "pc-btn pc-btn-secondary"
        }
        onClick={() => setOpen((v) => !v)}
      >
        <span className="material-symbols-outlined text-[18px]">palette</span>
        外观与配色
      </button>

      {open && (
        <div
          className={[
            "absolute z-30 mt-2 w-[min(20rem,calc(100vw-2rem))] rounded-xl border border-outline-variant bg-surface-container-low p-4 shadow-none",
            sidebar ? "left-0 top-full" : "right-0 top-full",
          ].join(" ")}
          role="dialog"
          aria-label="外观与配色"
        >
          <AppearancePanel compact />
        </div>
      )}
    </div>
  );
}
