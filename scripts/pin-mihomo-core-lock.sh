#!/usr/bin/env bash
# Pin repository root core.lock to a mihomo release (linux-amd64).
# Usage: bash scripts/pin-mihomo-core-lock.sh v1.19.34
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${1:-}"
if [[ -z "$VERSION" ]]; then
  echo "用法: pin-mihomo-core-lock.sh <tag>   例: v1.19.34" >&2
  exit 2
fi
LOCK="${ROOT}/core.lock"
TMP_BIN="$(mktemp)"
trap 'rm -f "$TMP_BIN" "${TMP_BIN}.gz"' EXIT

ASSET="mihomo-linux-amd64-${VERSION}.gz"
URL="https://github.com/MetaCubeX/mihomo/releases/download/${VERSION}/${ASSET}"
curl -fsSL -o "${TMP_BIN}.gz" "$URL"
gzip -dc "${TMP_BIN}.gz" >"$TMP_BIN"
chmod +x "$TMP_BIN"

SHA="$(sha256sum "$TMP_BIN" | awk '{print $1}')"
VER_OUT=""
{ read -r VER_OUT || true; } < <("$TMP_BIN" -v 2>&1)

cat >"$LOCK" <<EOF
{
  "name": "mihomo",
  "version": "${VERSION}",
  "platform": "linux-amd64",
  "sha256": "${SHA}",
  "source": "https://github.com/MetaCubeX/mihomo/releases/tag/${VERSION}",
  "note": "Pinned by scripts/pin-mihomo-core-lock.sh. Install matching binary locally; P0 does not bundle the core."
}
EOF

echo "Wrote ${LOCK}"
echo "sha256=${SHA}"
echo "mihomo -v: ${VER_OUT}"
echo "下一步: 将同版本 mihomo 安装到 PROXYCTL_CORE 或 ~/.local/share/proxyctl/bin/mihomo，然后 proxyctl core verify"