#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
JSON="$ROOT/ui/desktop/stitch/obsidian-proxy-dark.tokens.json"
MAP="$ROOT/ui/desktop/src/theme/stitchObsidian.ts"
PALETTE="$ROOT/ui/desktop/src/theme/tokens.ts"

if ! command -v jq >/dev/null 2>&1; then
  echo "jq required for check-stitch-tokens" >&2
  exit 1
fi

jq -e '.colors.accent == "#4edea3" and .colors.background == "#131313"' "$JSON" >/dev/null

if ! grep -Fq "obsidian-proxy-dark.tokens.json" "$MAP"; then
  echo "stitchObsidian.ts must import obsidian-proxy-dark.tokens.json" >&2
  exit 1
fi

if ! grep -Fq "obsidianProxyDarkThemeTokens()" "$PALETTE"; then
  echo "cage palette must use obsidianProxyDarkThemeTokens()" >&2
  exit 1
fi

for f in nodes sources routes connections diagnostics; do
  test -s "$ROOT/ui/desktop/stitch/dark/$f.html" || {
    echo "missing stitch/dark/$f.html" >&2
    exit 1
  }
done

echo "check-stitch-tokens: ok"