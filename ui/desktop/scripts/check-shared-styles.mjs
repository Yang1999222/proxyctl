/**
 * Shared style tokens: spacing, type, buttons, status chips, empty states.
 */
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const css = readFileSync(resolve(root, "src/index.css"), "utf8");
const button = readFileSync(resolve(root, "src/components/Button.tsx"), "utf8");
const badge = readFileSync(resolve(root, "src/components/StatusBadge.tsx"), "utf8");
const empty = readFileSync(resolve(root, "src/components/EmptyState.tsx"), "utf8");
const shell = readFileSync(resolve(root, "src/components/AppShell.tsx"), "utf8");
const header = readFileSync(resolve(root, "src/components/StitchLayout.tsx"), "utf8");

const requiredCss = [
  "--pc-sidebar-width",
  "--pc-page-x",
  "--pc-page-y",
  "--pc-space-4",
  "--color-danger",
  "--color-warning",
  "font-headline-lg",
  "font-body-sm",
  ".pc-btn-primary",
  ".pc-btn-secondary",
  ".pc-chip-ok",
  ".pc-chip-warn",
  ".pc-chip-fail",
  ".pc-empty",
  ".pc-banner",
  ".pc-nav-item",
];
for (const needle of requiredCss) {
  if (!css.includes(needle)) throw new Error(`shared styles missing ${needle}`);
}

if (!button.includes("pc-btn-primary") || !button.includes("pc-btn-secondary")) {
  throw new Error("Button must use shared pc-btn tokens");
}
if (button.includes("--color-notion-")) {
  throw new Error("Button still depends on legacy notion CSS variables");
}
if (!badge.includes("pc-chip") || !badge.includes("pc-chip-fail")) {
  throw new Error("StatusBadge must use shared chip tokens");
}
if (!empty.includes("pc-empty") || !empty.includes("export function EmptyState")) {
  throw new Error("EmptyState shared component missing");
}
if (!shell.includes("pc-sidebar") && !shell.includes("pc-main") && !shell.includes("pc-page")) {
  throw new Error("AppShell must use shared page spacing");
}
if (!header.includes("font-headline-lg")) {
  throw new Error("page header must keep shared title type");
}
if (css.includes("github.com/metacubex")) {
  throw new Error("shared styles must not reference metacubex");
}

console.log("shared spacing, type, buttons, chips, and empty states are in place");
