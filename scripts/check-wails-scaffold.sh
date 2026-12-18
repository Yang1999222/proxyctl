#!/usr/bin/env bash
# D1: ensure Wails scaffold files exist (no GUI build in CI).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
test -f "$ROOT/desktop/wails.json"
test -f "$ROOT/desktop/frontend/dist/index.html"
test -f "$ROOT/cmd/proxyctl-desktop/stub.go"
go test ./internal/desktop/... -count=1