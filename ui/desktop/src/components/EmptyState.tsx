import type { ReactNode } from "react";

export function EmptyState({
  title,
  description,
  actions,
  icon,
}: {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  icon?: string;
}) {
  return (
    <section className="pc-empty">
      {icon ? (
        <div className="mb-3 text-on-surface-variant">
          <span className="material-symbols-outlined text-[28px]">{icon}</span>
        </div>
      ) : null}
      <h2 className="font-title-lg text-title-lg text-on-surface">{title}</h2>
      {description ? (
        <p className="mx-auto mt-1.5 max-w-md font-body-sm text-body-sm text-on-surface-variant">{description}</p>
      ) : null}
      {actions ? <div className="mt-5 flex flex-wrap items-center justify-center gap-2.5">{actions}</div> : null}
    </section>
  );
}

export function InfoBanner({
  children,
  tone = "info",
}: {
  children: ReactNode;
  tone?: "info" | "warn" | "fail";
}) {
  const extra =
    tone === "fail"
      ? "border-danger/30 bg-danger-container text-on-surface"
      : tone === "warn"
        ? "border-warning/30 bg-warning-container text-on-surface"
        : "";
  return <aside className={["pc-banner", extra].filter(Boolean).join(" ")}>{children}</aside>;
}
