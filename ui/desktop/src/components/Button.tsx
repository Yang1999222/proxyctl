import type { ButtonHTMLAttributes } from "react";

const variants = {
  primary:
    "bg-[var(--color-notion-text)] text-white hover:bg-[#2f2e2b] disabled:opacity-40",
  secondary:
    "border border-[var(--color-notion-border)] bg-white hover:bg-[var(--color-notion-hover)] disabled:opacity-40",
  danger:
    "border border-red-200 bg-red-50 text-red-800 hover:bg-red-100 disabled:opacity-40",
};

export function Button({
  variant = "secondary",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: keyof typeof variants;
}) {
  return (
    <button
      type="button"
      className={[
        "inline-flex items-center justify-center rounded-md px-3 py-1.5 text-sm font-medium transition-colors",
        variants[variant],
        className,
      ].join(" ")}
      {...props}
    />
  );
}