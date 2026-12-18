#!/usr/bin/env bash
# Kill processes listening on TCP ports (e2e cleanup).
set -euo pipefail
for port in "$@"; do
  if command -v fuser >/dev/null 2>&1; then
    fuser -k "${port}/tcp" 2>/dev/null || true
    continue
  fi
  python3 - "$port" <<'PY'
import os, re, signal, subprocess, sys
port = sys.argv[1]
try:
    out = subprocess.check_output(["ss", "-ltnp"], text=True, stderr=subprocess.DEVNULL)
except Exception:
    sys.exit(0)
needle = f":{port} "
pids = set()
for line in out.splitlines():
    if needle not in line:
        continue
    m = re.search(r"pid=(\d+)", line)
    if m:
        pids.add(int(m.group(1)))
for pid in pids:
    try:
        os.kill(pid, signal.SIGKILL)
    except OSError:
        pass
PY
done