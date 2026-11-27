#!/usr/bin/env bash
# Blue-green release: update the idle colour, test it, then switch traffic.
# Usage: scripts/deploy.sh <image>
#        FAIL_READY=true scripts/deploy.sh <image>   (simulate a bad release)
source "$(dirname "$0")/lib.sh"
IMAGE="${1:?usage: deploy.sh <image>}"
LIVE=$(active_color)
IDLE=$(other_color "$LIVE")
log "Live: $LIVE. Deploying $IMAGE to $IDLE"

PREVIOUS=$(k get "deployment/gradeops-$IDLE" -o jsonpath='{.spec.template.spec.containers[0].image}')
restore_idle() {
  log "Release failed. Traffic stays on $LIVE. Restoring $IDLE to $PREVIOUS"
  k set env "deployment/gradeops-$IDLE" FAIL_READY=false >/dev/null
  k set image "deployment/gradeops-$IDLE" "gradeops=$PREVIOUS" >/dev/null
  k rollout status "deployment/gradeops-$IDLE" --timeout=120s
}

k set env "deployment/gradeops-$IDLE" "FAIL_READY=${FAIL_READY:-false}" >/dev/null
k set image "deployment/gradeops-$IDLE" "gradeops=$IMAGE" >/dev/null
if ! k rollout status "deployment/gradeops-$IDLE" --timeout="${ROLLOUT_TIMEOUT:-120s}"; then
  restore_idle
  exit 1
fi
if ! smoke "gradeops-$IDLE" 18081 "$IDLE"; then
  restore_idle
  exit 1
fi
log "Smoke test passed on $IDLE. Switching traffic"
switch_to "$IDLE"
if ! smoke gradeops 18080 "$IDLE"; then
  log "Post-switch check failed. Switching back to $LIVE"
  switch_to "$LIVE"
  exit 1
fi
log "Done. Live: $IDLE. Standby for rollback: $LIVE"
