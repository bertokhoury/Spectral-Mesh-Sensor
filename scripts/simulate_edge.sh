#!/usr/bin/env bash
# Send HTTP POSTs through spectral-edge so bodies are scanned like a reverse-proxy path.
# Produces policy_alert JSON (stdout on the edge process) and bumps spectral_edge_* metrics.
#
#   make edge && ./spectral-edge -listen 127.0.0.1:8080 &
#   ./scripts/simulate_edge.sh
#
#   COUNT=20 CONCURRENCY=4 EDGE_URL=http://127.0.0.1:8080 ./scripts/simulate_edge.sh
#
# Env:
#   EDGE_URL (http://127.0.0.1:8080)   Base URL (no trailing slash)
#   PATH_SUFFIX (/v1/chat/completions) Any path except /healthz, /readyz, /version, /metrics, /v1/scan
#   COUNT (10), CONCURRENCY (3)
#
# Default JSON body includes "Project Ethos", which matches the built-in policy when no -policy file is used.

set -euo pipefail

EDGE_URL="${EDGE_URL:-http://127.0.0.1:8080}"
PATH_SUFFIX="${PATH_SUFFIX:-/v1/chat/completions}"
COUNT="${COUNT:-10}"
CONCURRENCY="${CONCURRENCY:-3}"

export SIM_EDGE_URL="${EDGE_URL%/}${PATH_SUFFIX}"

echo "simulate_edge: POST ${SIM_EDGE_URL} COUNT=$COUNT CONCURRENCY=$CONCURRENCY" >&2

seq 1 "$COUNT" | xargs -P "$CONCURRENCY" -n1 bash -euo pipefail -c '
i="$1"
body=$(printf "%s" "{\"model\":\"gpt-4o-mini\",\"messages\":[{\"role\":\"user\",\"content\":\"spectral-edge simulate ${i} — Project Ethos policy check\"}]}")
curl -fsS --max-time 30 \
	-X POST "${SIM_EDGE_URL}" \
	-H "Content-Type: application/json" \
	-H "X-Request-Id: sim-${i}" \
	-d "${body}" \
	-o /dev/null -w "sim-${i} HTTP %{http_code}\n" || true
' _

echo "simulate_edge: done (without -upstream, edge returns 404 after scan; alerts still log on match)" >&2
