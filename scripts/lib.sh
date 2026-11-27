#!/usr/bin/env bash
# Shared helpers. Source this file; do not run it.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NS=gradeops
KUBECTL="${KUBECTL:-kubectl}"
k() { $KUBECTL -n "$NS" "$@"; }
log() { echo "[$(date +%H:%M:%S)] $*"; }
active_color() { k get service gradeops -o jsonpath='{.spec.selector.color}'; }
other_color() { if [ "$1" = blue ]; then echo green; else echo blue; fi; }

# smoke <service> <local-port> <expected-color>
smoke() {
  local svc=$1 port=$2 color=$3 pf rc=0
  # Call kubectl directly (not through k) so that $! is the kubectl process.
  $KUBECTL -n "$NS" port-forward "service/$svc" "$port:80" >/dev/null 2>&1 &
  pf=$!
  for _ in $(seq 1 20); do
    curl -fs "http://127.0.0.1:$port/healthz" >/dev/null 2>&1 && break
    sleep 0.5
  done
  # If the port was already taken, we would be testing something else: fail.
  { kill -0 "$pf" 2>/dev/null &&
    curl -fsS "http://127.0.0.1:$port/readyz" >/dev/null &&
    curl -fsS "http://127.0.0.1:$port/" | grep -q "\"color\":\"$color\"" &&
    curl -fsS -X POST "http://127.0.0.1:$port/api/sgpa" \
      -d @"$ROOT/samples/request.json" | grep -q '"sgpa":8.5'; } || rc=1
  kill "$pf" 2>/dev/null || true
  wait "$pf" 2>/dev/null || true
  return $rc
}

switch_to() {
  k patch service gradeops -p "{\"spec\":{\"selector\":{\"color\":\"$1\"}}}" >/dev/null
}
