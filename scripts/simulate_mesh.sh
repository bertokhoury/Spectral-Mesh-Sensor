#!/usr/bin/env bash
# Outbound HTTPS with curl (OpenSSL) — generates TLS plaintext for spectral-mesh eBPF (SSL_write).
# Increments spectral_mesh_ringbuf_*; with TRIGGER_POLICY_MATCH=1, bodies can match the built-in policy
# (e.g. "Project Ethos") and bump spectral_mesh_policy_alerts_*.
#
# spectral-mesh runs on Linux with privileges; curl must use the same OpenSSL/libssl the sensor attaches to.
#
#   sudo ./spectral-mesh -metrics-addr :9090 &
#   ./scripts/simulate_mesh.sh
#
#   COUNT=40 CONCURRENCY=8 MODE=get ./scripts/simulate_mesh.sh
#   TRIGGER_POLICY_MATCH=1 COUNT=20 ./scripts/simulate_mesh.sh
#
# Env:
#   MODE (get|post)              Default post (JSON body); get hits a URL with no body.
#   URL                          post default https://httpbin.org/post; get default https://example.com
#   COUNT (10), CONCURRENCY (3)
#   TRIGGER_POLICY_MATCH (0|1)   1 = include "Project Ethos" in POST JSON (matches default embedded policy)
#   CURL_CA_BUNDLE, CURL_INSECURE (0|1)
#
# See also: scripts/flood_https.sh (higher-volume flood), scripts/flood_openai.sh (real API TLS).

set -euo pipefail

COUNT="${COUNT:-10}"
CONCURRENCY="${CONCURRENCY:-3}"
MODE="${MODE:-post}"
TRIGGER_POLICY_MATCH="${TRIGGER_POLICY_MATCH:-1}"

SPECTRAL_MESH_CURL_INSECURE="${CURL_INSECURE:-0}"
SPECTRAL_MESH_CURL_CACERT="${CURL_CA_BUNDLE:-}"
if [[ "$SPECTRAL_MESH_CURL_INSECURE" != "1" && -z "$SPECTRAL_MESH_CURL_CACERT" ]]; then
	for f in /etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/cert.pem; do
		if [[ -r "$f" ]]; then
			SPECTRAL_MESH_CURL_CACERT="$f"
			break
		fi
	done
fi
export SPECTRAL_MESH_CURL_INSECURE SPECTRAL_MESH_CURL_CACERT

case "$MODE" in
get)
	URL="${URL:-https://example.com}"
	;;
post)
	URL="${URL:-https://httpbin.org/post}"
	;;
*)
	echo "error: MODE must be get or post (got $MODE)" >&2
	exit 1
	;;
esac

run_one() {
	local i="$1"
	local tls=()
	if [[ "$SPECTRAL_MESH_CURL_INSECURE" == "1" ]]; then
		tls+=( -k )
	elif [[ -n "$SPECTRAL_MESH_CURL_CACERT" && -r "$SPECTRAL_MESH_CURL_CACERT" ]]; then
		tls+=( --cacert "$SPECTRAL_MESH_CURL_CACERT" )
	fi

	if [[ "$MODE" == "post" ]]; then
		local body
		if [[ "$TRIGGER_POLICY_MATCH" == "1" ]]; then
			body=$(printf "%s" "{\"spectral_mesh_sim\":%s,\"note\":\"spectral-mesh simulate — Project Ethos policy check\"}" "$i")
		else
			body=$(printf '{"spectral_mesh_sim":%s,"note":"neutral body"}' "$i")
		fi
		curl -fsS --max-time 45 "${tls[@]}" \
			-X POST "$URL" \
			-H "Content-Type: application/json" \
			-d "$body" \
			-o /dev/null \
			-w "sim-${i} HTTP %{http_code}\n" || true
		return
	fi
	curl -fsS --max-time 30 "${tls[@]}" -o /dev/null "$URL" \
		-w "sim-${i} HTTP %{http_code}\n" || true
}

export -f run_one
export URL MODE TRIGGER_POLICY_MATCH

echo "simulate_mesh: COUNT=$COUNT CONCURRENCY=$CONCURRENCY MODE=$MODE URL=$URL TRIGGER_POLICY_MATCH=$TRIGGER_POLICY_MATCH" >&2
if [[ "$SPECTRAL_MESH_CURL_INSECURE" == "1" ]]; then
	echo "simulate_mesh: warning: CURL_INSECURE=1 — TLS verification disabled" >&2
elif [[ -n "$SPECTRAL_MESH_CURL_CACERT" ]]; then
	echo "simulate_mesh: CA bundle: $SPECTRAL_MESH_CURL_CACERT" >&2
else
	echo "simulate_mesh: no CA bundle detected; if curl (60), set CURL_CA_BUNDLE or install ca-certificates" >&2
fi

seq 1 "$COUNT" | xargs -P "$CONCURRENCY" -n1 bash -euo pipefail -c 'run_one "$1"' _

echo "simulate_mesh: done (check spectral-mesh logs / http://127.0.0.1:9090/metrics)" >&2
