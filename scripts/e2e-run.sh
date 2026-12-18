#!/usr/bin/env bash
# PLAN §9 step 7: e2e harness (ACCEPTANCE.md).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

if [[ ! -x test/e2e/testdata/mihomo ]]; then
  bash scripts/ci-fetch-mihomo.sh
fi

export PROXYCTL_E2E=1
export PROXYCTL_CORE="$ROOT/test/e2e/testdata/mihomo"
export PROXYCTL_CORE_LOCK="$ROOT/test/e2e/testdata/core.lock"

# Clean stale mihomo listeners from previous runs.
bash scripts/kill-listeners.sh 18388 18389 18080 17890

run_tests() {
  go test ./test/e2e -count=1 -timeout=12m -v "$@"
}

setup_veth_host() {
  if grep -Fq '10.200.0.1/' <<<"$(ip -4 addr show dev veth-e2e 2>/dev/null)"; then
    return
  fi
  sudo ip link add veth-e2e type veth peer name veth-e2e-peer 2>/dev/null || true
  sudo ip addr add 10.200.0.1/24 dev veth-e2e 2>/dev/null || sudo ip addr replace 10.200.0.1/24 dev veth-e2e
  sudo ip link set veth-e2e up
  sudo ip link set veth-e2e-peer up
}

try_unshare() {
  unshare -rn bash -c '
    set -euo pipefail
    if ! ip link add dummy0 type dummy 2>/dev/null; then
      exit 2
    fi
    ip addr add 10.200.0.1/24 dev dummy0
    ip link set dummy0 up
    grep -q hop-only.invalid /etc/hosts 2>/dev/null || echo "10.200.0.1 hop-only.invalid" >> /etc/hosts
    cd "'"$ROOT"'"
    exec go test ./test/e2e -count=1 -timeout=12m -v "$@"
  ' _ "$@"
}

mode="${PROXYCTL_E2E_NET:-auto}"
if [[ "$mode" == "host" ]]; then
  setup_veth_host
  run_tests "$@"
elif [[ "$mode" == "unshare" ]]; then
  try_unshare "$@"
else
  if try_unshare "$@" 2>/dev/null; then
    exit 0
  fi
  echo "unshare+dummy unavailable; falling back to host veth (10.200.0.1)" >&2
  setup_veth_host
  run_tests "$@"
fi