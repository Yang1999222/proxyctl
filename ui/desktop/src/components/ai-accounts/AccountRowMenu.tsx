import { useEffect, useRef, useState } from "react";

export type AccountMenuItem = {
  id: string;
  label: string;
  danger?: boolean;
  disabled?: boolean;
  onSelect: () => void;
};

export function AccountRowMenu({ items, label = "更多操作" }: { items: AccountMenuItem[]; label?: string }) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDoc = (event: MouseEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDoc);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDoc);
      window.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        aria-label={label}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="rounded-lg border border-outline-variant px-2 py-1 font-label-md text-label-md hover:bg-surface-container"
      >
        ···
      </button>
      {open ? (
        <div className="absolute right-0 z-20 mt-1 min-w-[8rem] rounded-lg border border-outline-variant bg-surface-container-lowest py-1 shadow-lg">
          {items.map((item) => (
            <button
              key={item.id}
              type="button"
              disabled={item.disabled}
              onClick={() => {
                setOpen(false);
                item.onSelect();
              }}
              className={[
                "block w-full px-3 py-1.5 text-left font-label-md text-label-md hover:bg-surface-container disabled:opacity-50",
                item.danger ? "text-danger" : "text-on-surface",
              ].join(" ")}
            >
              {item.label}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
