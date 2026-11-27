#!/usr/bin/env bash
# First-time install of both colours. Run "terraform apply" before this.
# Usage: scripts/install.sh <image>
source "$(dirname "$0")/lib.sh"
IMAGE="${1:?usage: install.sh <image>}"
if k get service gradeops >/dev/null 2>&1; then
  echo "Already installed. Use scripts/deploy.sh for new releases." >&2
  exit 1
fi
for f in "$ROOT"/k8s/base/*.yaml; do
  sed "s|IMAGE_PLACEHOLDER|$IMAGE|" "$f" | $KUBECTL apply -f -
done
for c in blue green; do k rollout status "deployment/gradeops-$c" --timeout=120s; done
smoke gradeops 18080 blue
log "Installed. Live colour: blue"
