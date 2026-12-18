#!/usr/bin/env bash
# Build installable proxyctl desktop (Linux): sync UI + wails build.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

bash "$ROOT/scripts/sync-wails-ui.sh"

WAILS_BIN="${WAILS_BIN:-}"
if [[ -z "$WAILS_BIN" ]]; then
	if command -v wails >/dev/null 2>&1; then
		WAILS_BIN="$(command -v wails)"
	else
		echo "wails CLI not found; installing github.com/wailsapp/wails/v2/cmd/wails@v2.13.0" >&2
		go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
		WAILS_BIN="$(go env GOPATH)/bin/wails"
	fi
fi

VER="$(python3 -c "import json; print(json.load(open('$ROOT/desktop/wails.json'))['info']['productVersion'])")"
LDFLAGS="-X github.com/Yang1999222/proxyctl/internal/buildinfo.AppVersion=${VER}"

PACK=()
if [[ "${WAILS_NOPACKAGE:-}" == "1" ]]; then
	PACK=(-nopackage)
fi

cd "$ROOT/desktop"
# -skipbindings: SPA uses AssetServer only (no generated wailsjs).
# -s: frontend already synced; avoid duplicate npm in wails frontend hook.
# Default: platform packaging (.deb / AppImage when nfpm/linuxdeploy available). WAILS_NOPACKAGE=1 for binary only.
exec "$WAILS_BIN" build -clean -tags wails -skipbindings -s -ldflags "$LDFLAGS" "${PACK[@]}" "$@"