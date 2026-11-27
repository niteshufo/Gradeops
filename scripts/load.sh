#!/usr/bin/env bash
# Send sample traffic. Usage: scripts/load.sh [url] [count]
set -euo pipefail
URL="${1:-http://127.0.0.1:8080}"
N="${2:-200}"
DIR="$(cd "$(dirname "$0")/.." && pwd)"
for i in $(seq 1 "$N"); do
  curl -s -o /dev/null -X POST "$URL/api/sgpa" -d @"$DIR/samples/request.json"
  if [ $((i % 10)) -eq 0 ]; then
    curl -s -o /dev/null -X POST "$URL/api/sgpa" -d '{"courses":[]}'
  fi
  sleep 0.05
done
echo "sent $N valid requests and $((N / 10)) invalid ones to $URL"
