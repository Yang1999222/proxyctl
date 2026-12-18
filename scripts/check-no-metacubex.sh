#!/usr/bin/env bash
# L1: main module must not depend on MetaCubeX / mihomo Go packages.
set -euo pipefail
cd "$(dirname "$0")/.."
deps="$(go list -deps ./...)"
out="$(grep -i metacubex <<<"$deps" || true)"
if [[ -n "$out" ]]; then
  echo "GPL boundary violated — metacubex deps found:" >&2
  echo "$out" >&2
  exit 1
fi
echo "OK: no metacubex dependencies"
