#!/usr/bin/env bash
# Load smoke against a running spectral-edge. Prefers `hey`; otherwise parallel curl (same idea as simulate_edge.sh).
# Example:
#   ./spectral-edge -listen 127.0.0.1:8080 &
#   ./scripts/load_edge_smoke.sh http://127.0.0.1:8080/v1/scan
#
# Env: N (default 2000), C (default 40 concurrency for hey / xargs -P).
# Optional: brew install hey   # macOS — better latency stats from hey
set -euo pipefail
URL="${1:-http://127.0.0.1:8080/v1/scan}"
N="${N:-2000}"
C="${C:-40}"
BODY='{"messages":[{"role":"user","content":"Project Ethos load smoke"}]}'

if command -v hey >/dev/null 2>&1; then
	echo "load_edge_smoke: hey -n $N -c $C POST $URL" >&2
	hey -n "$N" -c "$C" -m POST -H "Content-Type: application/json" -d "$BODY" "$URL"
else
	echo "load_edge_smoke: hey not found; using parallel curl (xargs -P $C). For timing stats: brew install hey  # macOS" >&2
	seq 1 "$N" | xargs -P "$C" -n1 bash -euo pipefail -c \
		'curl -fsS -o /dev/null -X POST "$1" -H "Content-Type: application/json" -d "$2" || true' \
		_ "$URL" "$BODY"
	echo "load_edge_smoke: done $N requests (concurrency $C)" >&2
fi
