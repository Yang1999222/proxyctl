#!/usr/bin/env bash
# CI: validate wails packaging script (no full GUI link on runner).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

bash -n "$ROOT/scripts/build-wails-desktop.sh"
bash -n "$ROOT/scripts/package-wails-desktop.sh"
bash -n "$ROOT/scripts/sync-wails-ui.sh"

if ! grep -Fq '"build:tags"' "$ROOT/desktop/wails.json"; then
	echo "desktop/wails.json missing build:tags" >&2
	exit 1
fi

GOBIN="$(go env GOPATH)/bin"
export PATH="$GOBIN:$PATH"
if ! command -v wails >/dev/null 2>&1; then
	go install github.com/wailsapp/wails/v2/cmd/wails@v2.13.0
fi
WAILS="$(command -v wails)"
if [[ -z "$WAILS" || ! -x "$WAILS" ]]; then
	echo "wails CLI not found after install (GOPATH/bin)" >&2
	exit 1
fi

cd "$ROOT/desktop"
"$WAILS" build -dryrun -tags wails -skipbindings -s -nopackage

VER_WAILS="$(python3 -c "import json; print(json.load(open('$ROOT/desktop/wails.json'))['info']['productVersion'])")"
VER_MAN="$(python3 -c "import json; print(json.load(open('$ROOT/desktop/update-manifest.json'))['latest']['version'])")"
if [[ "$VER_WAILS" != "$VER_MAN" ]]; then
	echo "desktop/wails.json productVersion ($VER_WAILS) != update-manifest.json latest.version ($VER_MAN)" >&2
	exit 1
fi

echo "check-wails-build: ok"