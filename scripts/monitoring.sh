#!/usr/bin/env bash
# Install Prometheus, Loki and Alloy. Run after install.sh.
source "$(dirname "$0")/lib.sh"
cm() { # cm <name> <files...>
  local name=$1; shift
  local args=()
  for f in "$@"; do args+=("--from-file=$ROOT/monitoring/$f"); done
  $KUBECTL -n monitoring create configmap "$name" "${args[@]}" --dry-run=client -o yaml |
    $KUBECTL apply -f -
}
cm prometheus-config prometheus.yml alerts.yml
cm loki-config loki.yml
cm alloy-config config.alloy
$KUBECTL apply -f "$ROOT/k8s/monitoring/"
for d in prometheus loki alloy; do
  $KUBECTL -n monitoring rollout status "deployment/$d" --timeout=180s
done
