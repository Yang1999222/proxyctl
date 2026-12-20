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
    <section className="rounded-xl border border-outline-variant bg-surface-container-lowest">
      {(title || action) && (
        <header className="flex items-center justify-between border-b border-outline-variant px-4 py-3">
          {title ? (
            <h2 className="font-title-lg text-title-lg text-on-surface">{title}</h2>
          ) : (
            <span />
          )}
          {action}
        </header>
      )}
      <div className="px-4 py-3 font-body-sm text-body-sm text-on-surface">{children}</div>
    </section>
  );
}
