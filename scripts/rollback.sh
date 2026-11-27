#!/usr/bin/env bash
# Send traffic back to the standby colour after checking that it is healthy.
source "$(dirname "$0")/lib.sh"
LIVE=$(active_color)
STANDBY=$(other_color "$LIVE")
k rollout status "deployment/gradeops-$STANDBY" --timeout=60s
smoke "gradeops-$STANDBY" 18081 "$STANDBY"
switch_to "$STANDBY"
smoke gradeops 18080 "$STANDBY"
log "Rolled back: $LIVE -> $STANDBY"
