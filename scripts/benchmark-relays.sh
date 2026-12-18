#!/usr/bin/env bash
# Dev benchmark: POST /api/benchmark/relays (needs proxyctl serve + init + optional running core).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ADDR="${PROXYCTL_SERVE_ADDR:-127.0.0.1:8765}"
TOKEN="${PROXYCTL_SERVE_TOKEN:-}"
SCOPE="${BENCHMARK_SCOPE:-all}"
LIMIT="${BENCHMARK_LIMIT:-20}"
HOP="${BENCHMARK_RESIDENTIAL_HOP:-1}"
TOP_BW="${BENCHMARK_TOP_BANDWIDTH_N:-0}"

if [[ -z "$TOKEN" && -f "$HOME/.config/proxyctl/serve.token" ]]; then
	TOKEN="$(tr -d '\n' <"$HOME/.config/proxyctl/serve.token")"
fi
if [[ -z "$TOKEN" ]]; then
	echo "Set PROXYCTL_SERVE_TOKEN or start: go run ./cmd/proxyctl serve (logs token)" >&2
	exit 1
fi

BODY=$(printf '{"scope":"%s","limit":%s,"residential_hop":%s,"max_per_source":3,"top_bandwidth_n":%s}' "$SCOPE" "$LIMIT" "$HOP" "$TOP_BW")

echo "POST http://$ADDR/api/benchmark/relays scope=$SCOPE limit=$LIMIT hop=$HOP top_bandwidth_n=$TOP_BW" >&2
curl -fsS -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
	-d "$BODY" "http://$ADDR/api/benchmark/relays" | "${JQ:-jq}"