#!/usr/bin/env bash
# Named architecture CI gates. Invokes existing tests only.
# Usage:
#   bash scripts/ci-architecture-gates.sh <gate>
#   bash scripts/ci-architecture-gates.sh reverse <gate>
# Gates:
#   api-no-credentials
#   config-no-direct
#   advanced-off
#   core-sha256
#   dns-noleak
#   ui-no-runtime-yaml
#   no-metacubex
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

text_tmp=""
fixture_path=""
fake_bin=""

cleanup() {
  if [[ -n "$text_tmp" ]]; then
    rm -f "$text_tmp"
  fi
  if [[ -n "$fixture_path" ]]; then
    rm -f "$fixture_path"
  fi
  if [[ -n "$fake_bin" ]]; then
    rm -rf "$fake_bin"
  fi
}
trap cleanup EXIT

usage() {
  echo "usage: bash scripts/ci-architecture-gates.sh [reverse] <gate>" >&2
  exit 2
}

require_passed_text() {
  local text_file=$1
  shift
  local name
  for name in "$@"; do
    if grep -F -- "--- SKIP: ${name}" "$text_file" >/dev/null; then
      echo "required test was skipped: ${name}" >&2
      return 1
    fi
    if grep -F -- "--- FAIL: ${name}" "$text_file" >/dev/null; then
      echo "required test failed: ${name}" >&2
      return 1
    fi
    if ! grep -E -- "--- PASS: ${name}( |$)" "$text_file" >/dev/null; then
      echo "required test did not pass: ${name}" >&2
      return 1
    fi
  done
  echo "required tests passed: $*"
}

run_logged() {
  text_tmp="$(mktemp)"
  local status=0
  "$@" >"$text_tmp" 2>&1 || status=$?
  cat "$text_tmp"
  return "$status"
}

run_go_tests() {
  local pkg=$1
  shift
  local tests=("$@")
  local joined
  joined="$(IFS='|'; echo "${tests[*]}")"
  local run="^(${joined})$"
  local status=0
  run_logged go test -count=1 -timeout 10m -v "$pkg" -run "$run" || status=$?
  local chk=0
  require_passed_text "$text_tmp" "${tests[@]}" || chk=$?
  if [[ $status -ne 0 || $chk -ne 0 ]]; then
    echo "gate tests failed in ${pkg}" >&2
    return 1
  fi
}

run_e2e_tests() {
  local tests=("$@")
  local joined
  joined="$(IFS='|'; echo "${tests[*]}")"
  local run="^(${joined})$"
  local status=0
  run_logged bash scripts/e2e-run.sh -count=1 -timeout=12m -v -run "$run" || status=$?
  local chk=0
  require_passed_text "$text_tmp" "${tests[@]}" || chk=$?
  if [[ $status -ne 0 || $chk -ne 0 ]]; then
    echo "gate e2e tests failed" >&2
    return 1
  fi
}

ensure_ui_deps() {
  if [[ ! -d ui/desktop/node_modules ]]; then
    (cd ui/desktop && npm ci)
  fi
}

run_ui_script() {
  local script=$1
  ensure_ui_deps
  (cd ui/desktop && node "$script")
}

gate_api_no_credentials() {
  run_go_tests ./internal/api \
    TestExitRedactsRawAuthNodePasswordAndSubscriptionURL \
    TestExitWriteErrScrubsSecretURL \
    TestExitPlaintextCopyEndpointsAndDeniedPaths \
    TestExitRedactKeepsPublicUpdateAndMaskedStatusURLs \
    TestStatusInitProfilesNeverLeakLocalProxyAuth \
    TestConnectionsAPINeverLeaksProxyAuth \
    TestStatusSourcesNodesNeverLeakNodeUsername
  run_go_tests ./internal/store \
    TestRedactNodeMasksImportedSecretFields \
    TestRedactSecretURLsMasksTokens
  run_ui_script scripts/check-secret-links.mjs
}

gate_config_no_direct() {
  run_go_tests ./internal/compiler \
    TestCompileEmptyRouteReject \
    TestCompileRejectsDirectMode \
    TestCompileNoRouteKeepsMatchRejectInGlobalMode \
    TestCompileGlobalModeNeverDirect \
    TestCompileAdvancedOffOmitsSavedTunDirectResidential \
    TestCompileAdvancedOffEmptyRouteMatchReject \
    TestBuildRulesAdvancedOffOmitsDirectWhitelist \
    TestAssertConfigNoDirectLeakRejectsUnsafeListeners \
    TestCompileRejectsProxyGroupMemberDirect \
    TestCompileRejectsLiteralDirectDialerProxy
  run_go_tests ./internal/api \
    TestAdvancedOffOmitsCompiledTunDirectResidential \
    TestUnlockProbeCompileSnapshotHasNoDirectFallback \
    TestSourceEditRouteFailureDoesNotDirectFetch \
    TestSourcesRefreshAllRouteFailureDoesNotDirectFetch \
    TestSourceUpdateRetryDoesNotDirectFetch \
    TestRulesApplyRejectsDirectMode
  run_e2e_tests \
    TestDirectNoleak_FreshInitApplyYAML \
    TestDirectNoleak_EmptyRouteReject \
    TestDirectNoleak_BrokenChainNoDirectHits \
    TestAdvancedRuntimeOmitsSavedFeaturesWhenOff \
    TestR1_BrokenChainNoDirect \
    TestR4_EmptyRouteReject
}

gate_advanced_off() {
  run_go_tests ./internal/api \
    TestAdvancedOffTunAndResidentialRefuseAndProbeZero \
    TestTunCapabilitiesRejectedWhenAdvancedOff \
    TestAdvancedOffOmitsCompiledTunDirectResidential \
    TestAdvancedOffDoesNotEnableTun \
    TestResidentialEndpointsRejectedWhenAdvancedOff \
    TestTunAndDirectDomainsRejectedWhenAdvancedOff \
    TestAdvancedOffKeepsTunDirectResidentialForbidden \
    TestProbeResidentialHopNoDialWhenAdvancedOff \
    TestBenchmarkIgnoresResidentialHopWhenAdvancedOff
  run_go_tests ./internal/compiler \
    TestCompileAdvancedOffOmitsSavedTunDirectResidential \
    TestCompileAdvancedOffEmptyRouteMatchReject \
    TestCompileAdvancedToggleRestoresSavedRuntime \
    TestBuildRulesAdvancedOffOmitsDirectWhitelist \
    TestTunBlockRequiresAdvanced
  run_ui_script scripts/check-speedtest-page.mjs
  run_ui_script scripts/check-residential-slots-page.mjs
  run_ui_script scripts/check-diagnostics-page.mjs
  run_ui_script scripts/check-routes-page.mjs
  run_ui_script scripts/check-rules-dns-page.mjs
  run_e2e_tests TestAdvancedRuntimeOmitsSavedFeaturesWhenOff
}

gate_core_sha256() {
  run_go_tests ./internal/api \
    TestAPIStartRefusesMismatchedCoreWithHint \
    TestAPIApplyRefusesMismatchedCoreWithoutExecuting \
    TestAPIApplyReloadRefusesMismatchedCore \
    TestAPIApplyDoesNotFallBackToUnverifiedPATHCore
  run_go_tests ./internal/core \
    TestTestConfigRefusesMismatchedCoreWithoutExecuting \
    TestTestConfigMatchingSHA256ReachesPrecheck \
    TestTestConfigDoesNotFallBackToUnverifiedPATHCore \
    TestVerifyResolvedMismatchExplainsEachSource \
    TestVerifyResolvedDigestAcceptsMatchingCore
  run_go_tests ./internal/cli \
    TestCLIStartAndVerifyRefuseMismatchedCore
}

gate_dns_noleak() {
  run_go_tests ./internal/compiler \
    TestDefaultCompiledDNSEnableFalse \
    TestCompiledDNSListenOffLoopbackRejected \
    TestCompilePoliciesNeverOpenNonLoopbackDNSListen
  run_e2e_tests \
    TestDNSNoLeak_DefaultRuntimeDNSDisabled \
    TestDNSNoLeak_Socks5hTargetNameNoHostUDP53 \
    TestDNSNoLeak_MixedPortUnauthNotDNSPath
}

gate_ui_no_runtime_yaml() {
  run_ui_script scripts/check-no-runtime-yaml-write.mjs
}

gate_no_metacubex() {
  bash scripts/check-no-metacubex.sh
}

run_gate() {
  case "$1" in
    api-no-credentials) gate_api_no_credentials ;;
    config-no-direct) gate_config_no_direct ;;
    advanced-off) gate_advanced_off ;;
    core-sha256) gate_core_sha256 ;;
    dns-noleak) gate_dns_noleak ;;
    ui-no-runtime-yaml) gate_ui_no_runtime_yaml ;;
    no-metacubex) gate_no_metacubex ;;
    *) usage ;;
  esac
}

expect_fail() {
  local label=$1
  shift
  local status=0
  "$@" || status=$?
  if [[ $status -eq 0 ]]; then
    echo "reverse failed: ${label} succeeded while a negative fixture was present" >&2
    return 1
  fi
  echo "reverse ok: ${label} failed as required (exit ${status})"
}

reverse_missing_tests() {
  local pkg=$1
  local required=$2
  local status=0
  run_logged go test -count=1 -timeout 2m -v "$pkg" -run '^TestCIArchitectureGateMissingFixture$' || status=$?
  local chk=0
  require_passed_text "$text_tmp" "$required" || chk=$?
  if [[ $chk -eq 0 ]]; then
    echo "reverse failed: missing-test fixture was treated as a pass in ${pkg}" >&2
    return 1
  fi
  echo "reverse ok: missing required test fails the gate checker (go exit ${status})"
}

reverse_e2e_skipped() {
  local test_name=$1
  local status=0
  run_logged env PROXYCTL_E2E= go test ./test/e2e -count=1 -timeout 2m -v -run "^${test_name}$" || status=$?
  local chk=0
  require_passed_text "$text_tmp" "$test_name" || chk=$?
  if [[ $chk -eq 0 ]]; then
    echo "reverse failed: skipped e2e fixture ${test_name} was treated as a pass" >&2
    return 1
  fi
  echo "reverse ok: skipped e2e fixture fails the gate checker (go exit ${status})"
}

reverse_ui_runtime_yaml() {
  ensure_ui_deps
  fixture_path="ui/desktop/src/_ci_architecture_gate_negative.js"
  cat >"$fixture_path" <<'EOF'
import { writeFileSync } from "node:fs";
writeFileSync("config.yaml", "mixed-port: 1\n");
EOF
  expect_fail "UI runtime YAML write fixture" \
    bash -c 'cd ui/desktop && node scripts/check-no-runtime-yaml-write.mjs'
  rm -f "$fixture_path"
  fixture_path=""
}

reverse_api_credentials() {
  # The existing exit-redact tests already feed raw auth, node passwords, and
  # subscription URLs through writeJSON. A missing required test must also fail.
  reverse_missing_tests ./internal/api TestExitRedactsRawAuthNodePasswordAndSubscriptionURL
}

reverse_config_no_direct() {
  reverse_missing_tests ./internal/compiler TestCompileEmptyRouteReject
  reverse_e2e_skipped TestDirectNoleak_FreshInitApplyYAML
}

reverse_advanced_off() {
  reverse_missing_tests ./internal/api TestAdvancedOffTunAndResidentialRefuseAndProbeZero
  reverse_e2e_skipped TestAdvancedRuntimeOmitsSavedFeaturesWhenOff
}

reverse_core_sha256() {
  reverse_missing_tests ./internal/api TestAPIStartRefusesMismatchedCoreWithHint
  reverse_missing_tests ./internal/core TestTestConfigRefusesMismatchedCoreWithoutExecuting
}

reverse_dns_noleak() {
  reverse_missing_tests ./internal/compiler TestCompiledDNSListenOffLoopbackRejected
  reverse_e2e_skipped TestDNSNoLeak_DefaultRuntimeDNSDisabled
}

reverse_no_metacubex() {
  fake_bin="$(mktemp -d)"
  cat >"$fake_bin/go" <<'EOF'
#!/usr/bin/env bash
if [[ "${1:-}" == "list" ]]; then
  echo "github.com/metacubex/mihomo"
  exit 0
fi
exit 1
EOF
  chmod +x "$fake_bin/go"
  expect_fail "no-metacubex metacubex dependency fixture" \
    env PATH="$fake_bin:$PATH" bash scripts/check-no-metacubex.sh
  rm -rf "$fake_bin"
  fake_bin=""
}

run_reverse() {
  case "$1" in
    api-no-credentials) reverse_api_credentials ;;
    config-no-direct) reverse_config_no_direct ;;
    advanced-off) reverse_advanced_off ;;
    core-sha256) reverse_core_sha256 ;;
    dns-noleak) reverse_dns_noleak ;;
    ui-no-runtime-yaml) reverse_ui_runtime_yaml ;;
    no-metacubex) reverse_no_metacubex ;;
    *) usage ;;
  esac
}

if [[ ${1:-} == "" ]]; then
  usage
fi

if [[ "$1" == "reverse" ]]; then
  if [[ ${2:-} == "" ]]; then
    usage
  fi
  echo "architecture gate reverse: $2"
  run_reverse "$2"
  echo "OK: architecture gate reverse $2"
  exit 0
fi

echo "architecture gate: $1"
run_gate "$1"
echo "OK: architecture gate $1"
