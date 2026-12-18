#!/usr/bin/env bash
# Build ui/desktop and sync into desktop/frontend/dist for Wails embed / dev.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
npm ci --prefix ui/desktop
npm --prefix ui/desktop run build
rm -rf desktop/frontend/dist
mkdir -p desktop/frontend/dist
cp -a ui/desktop/dist/. desktop/frontend/dist/
echo "Synced ui/desktop/dist -> desktop/frontend/dist ($(find desktop/frontend/dist -type f | wc -l) files)"