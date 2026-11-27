#!/usr/bin/env bash
# Build the image without pulling a base image. Usage: scripts/build-local.sh <version>
set -euo pipefail
cd "$(dirname "$0")/.."
V="${1:?usage: build-local.sh <version>}"
(cd app && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$V" -o ../dist/gradeops .)
docker build -f Dockerfile.local -t "gradeops:$V" .
