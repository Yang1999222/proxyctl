import type { ReactNode } from "react";

export function Card({
  title,
  children,
  action,
}: {
  title?: string;
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <section className="rounded-lg border border-[var(--color-notion-border)] bg-white shadow-[0_1px_2px_rgb(0_0_0/0.04)]">
      {(title || action) && (
        <header className="flex items-center justify-between border-b border-[var(--color-notion-border)] px-4 py-3">
          {title ? (
            <h2 className="text-sm font-medium text-[var(--color-notion-text)]">
              {title}
            </h2>
          ) : (
            <span />
          )}
          {action}
        </header>
      )}
      <div className="px-4 py-3 text-sm text-[var(--color-notion-text)]">
        {children}
      </div>
    </section>
  );
}