#!/usr/bin/env bash
# Build installable Linux desktop artifacts (.deb / AppImage when host tools allow).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export WAILS_NOPACKAGE=0
exec bash "$ROOT/scripts/build-wails-desktop.sh" "$@"