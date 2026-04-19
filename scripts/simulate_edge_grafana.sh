#!/usr/bin/env bash
# Drive spectral-edge with traffic tailored for the Grafana "Spectral edge" dashboard
# (Prometheus job must scrape the edge, e.g. monitoring/docker-compose + edge on :8080).
#
# Important: spectral_edge_http_requests_total only increments on the *proxy* path (any path
# except /healthz, /readyz, /version, /metrics, /v1/scan). So we default PATH_SUFFIX to
# /v1/chat/completions. Hitting only /v1/scan moves scan duration metrics but not that counter.
#
# Usage:
#   ./spectral-edge -listen 127.0.0.1:8080 &
#   cd monitoring && docker compose up -d   # Prometheus + Grafana on :9091 / :3000
#   ./scripts/simulate_edge_grafana.sh
#
# Env:
#   EDGE_URL          (default http://127.0.0.1:8080)
#   PATH_SUFFIX       (default /v1/chat/completions)  — proxy path for ReqCounter + policy_alert
#   SCAN_COUNT        (default 30)  — POSTs to /v1/scan (handler=scan on latency panel)
#   PROXY_COUNT       (default 120) — POSTs to PATH_SUFFIX (throughput + alerts)
#   BENIGN_COUNT      (default 40)  — POSTs with no policy match (requests up, alerts low)
#   CONCURRENCY       (default 8)
#
set -euo pipefail

EDGE_URL="${EDGE_URL:-http://127.0.0.1:8080}"
PATH_SUFFIX="${PATH_SUFFIX:-/v1/chat/completions}"
SCAN_COUNT="${SCAN_COUNT:-30}"
PROXY_COUNT="${PROXY_COUNT:-120}"
BENIGN_COUNT="${BENIGN_COUNT:-40}"
CONCURRENCY="${CONCURRENCY:-8}"

BASE="${EDGE_URL%/}"
PROXY_URL="${BASE}${PATH_SUFFIX}"
SCAN_URL="${BASE}/v1/scan"

BODY_MATCH='{"model":"gpt-4o-mini","messages":[{"role":"user","content":"Project Ethos grafana demo — policy match"}]}'
BODY_BENIGN='{"model":"gpt-4o-mini","messages":[{"role":"user","content":"hello world no sensitive tokens here"}]}'
SCAN_BODY='Project Ethos scan-api path for handler label'

echo "simulate_edge_grafana: EDGE_URL=$EDGE_URL" >&2
echo "simulate_edge_grafana: PROXY_URL=$PROXY_URL (spectral_edge_http_requests_total + policy alerts)" >&2
echo "simulate_edge_grafana: SCAN_URL=$SCAN_URL (spectral_edge_http_request_duration_seconds{handler=scan})" >&2

run_pool() {
	local count=$1
	local url=$2
	local body=$3
	local label=$4
	local ctype="${5:-application/json}"
	echo "simulate_edge_grafana: $label ($count requests, concurrency $CONCURRENCY)..." >&2
	seq 1 "$count" | xargs -P "$CONCURRENCY" -n1 bash -euo pipefail -c \
		'curl -fsS -o /dev/null -X POST "$1" -H "Content-Type: $3" --data-binary "$2" || true' \
		_ "$url" "$body" "$ctype"
}

# 1) Proxy path: matches built-in policy → policy_alerts_total + http_requests_total + proxy handler latency
run_pool "$PROXY_COUNT" "$PROXY_URL" "$BODY_MATCH" "proxy path (matches)"

# 2) Proxy path: no match → requests up, fewer new alerts (still scans)
run_pool "$BENIGN_COUNT" "$PROXY_URL" "$BODY_BENIGN" "proxy path (benign)"

# 3) Scan API only: moves handler=scan on request duration histogram (not http_requests_total)
run_pool "$SCAN_COUNT" "$SCAN_URL" "$SCAN_BODY" "POST /v1/scan" "text/plain; charset=utf-8"

echo "simulate_edge_grafana: done. Open Grafana → Spectral Mesh → Spectral edge (refresh ~10s)." >&2
echo "simulate_edge_grafana: Prometheus targets: http://127.0.0.1:9091/targets (spectral-edge should be UP)" >&2
