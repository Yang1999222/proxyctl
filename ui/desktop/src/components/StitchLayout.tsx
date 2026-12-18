import type { ReactNode } from "react";

/** Notion-style page chrome (sidebar lives in AppShell). */
export function StitchLayout({
  icon,
  title,
  subtitle,
  actions,
  children,
}: {
  icon: string;
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <>
      <PageHeader icon={icon} title={title} subtitle={subtitle} actions={actions} />
      {children}
    </>
  );
}

export function PageHeader({
  icon,
  title,
  subtitle,
  actions,
}: {
  icon: string;
  title: string;
  subtitle?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <header className="mb-8">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="mb-2 text-on-surface-variant">
            <span className="material-symbols-outlined text-[28px]">{icon}</span>
          </div>
          <h1 className="font-headline-lg text-headline-lg text-on-surface">{title}</h1>
          {subtitle && (
            <p className="mt-2 max-w-2xl font-body-sm text-body-sm text-on-surface-variant">{subtitle}</p>
          )}
        </div>
        {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
      </div>
    </header>
  );
}

export function PropertyRow({
  icon,
  label,
  children,
}: {
  icon: string;
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="flex items-center py-3">
      <div className="flex w-32 shrink-0 items-center gap-2 font-body-sm text-body-sm text-outline">
        <span className="material-symbols-outlined text-[16px]">{icon}</span>
        <span>{label}</span>
      </div>
      <div className="flex-1">{children}</div>
    </div>
  );
}

export function PropertyBlock({ children }: { children: ReactNode }) {
  return (
    <section className="mb-10 divide-y divide-outline-variant/60 border-y border-outline-variant/60">
      {children}
    </section>
  );
}