import type { ButtonHTMLAttributes } from "react";

const variants = {
  primary: "pc-btn pc-btn-primary",
  secondary: "pc-btn pc-btn-secondary",
  danger: "pc-btn pc-btn-danger",
};

export function buttonClass(variant: keyof typeof variants = "secondary", className = "") {
  return [variants[variant], className].filter(Boolean).join(" ");
}

export function Button({
  variant = "secondary",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: keyof typeof variants;
}) {
  return <button type="button" className={buttonClass(variant, className)} {...props} />;
}
