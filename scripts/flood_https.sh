#!/usr/bin/env bash
# Outbound HTTPS flood with curl — no API key (general spectral-mesh / OpenSSL testing).
#
# Be polite: public endpoints; keep COUNT reasonable. httpbin may rate-limit heavy abuse.
#
# TLS: on "curl: (60) SSL certificate problem", install ca-certificates or set e.g.
#   CURL_CA_BUNDLE=/etc/pki/tls/certs/ca-bundle.crt
# Lab-only workaround: CURL_INSECURE=1 (curl -k)
#
#   ./scripts/flood_https.sh
#   COUNT=80 CONCURRENCY=10 ./scripts/flood_https.sh
#
# Env: COUNT (50), CONCURRENCY (5), MODE (get|post), URL, TRIGGER_SAMPLE_POLICY (0|1),
#      CURL_CA_BUNDLE, CURL_INSECURE (0|1)

set -euo pipefail

COUNT="${COUNT:-50}"
CONCURRENCY="${CONCURRENCY:-5}"
MODE="${MODE:-get}"
TRIGGER_SAMPLE_POLICY="${TRIGGER_SAMPLE_POLICY:-0}"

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
		if [[ "$TRIGGER_SAMPLE_POLICY" == "1" ]]; then
			body=$(printf '{"spectral_mesh_test":%s,"note":"Project Ethos sample for policy match"}' "$i")
		else
			body=$(printf '{"spectral_mesh_flood":%s}' "$i")
		fi
		curl -fsS --max-time 45 "${tls[@]}" \
			-X POST "$URL" \
			-H "Content-Type: application/json" \
			-d "$body" \
			-o /dev/null
		return
	fi
	curl -fsS --max-time 30 "${tls[@]}" -o /dev/null "$URL"
}

export -f run_one
export URL MODE TRIGGER_SAMPLE_POLICY

echo "flood_https: COUNT=$COUNT CONCURRENCY=$CONCURRENCY MODE=$MODE URL=$URL" >&2
if [[ "$SPECTRAL_MESH_CURL_INSECURE" == "1" ]]; then
	echo "flood_https: warning: CURL_INSECURE=1 — TLS verification disabled" >&2
elif [[ -n "$SPECTRAL_MESH_CURL_CACERT" ]]; then
	echo "flood_https: CA bundle: $SPECTRAL_MESH_CURL_CACERT" >&2
else
	echo "flood_https: no CA bundle detected; if curl (60), set CURL_CA_BUNDLE or: sudo dnf install -y ca-certificates" >&2
fi
if [[ "$MODE" == "post" ]]; then
	echo "flood_https: TRIGGER_SAMPLE_POLICY=$TRIGGER_SAMPLE_POLICY (1 = body may match built-in policy)" >&2
fi
echo "flood_https: starting in 2s (Ctrl+C to cancel)" >&2
sleep 2

seq 1 "$COUNT" | xargs -P "$CONCURRENCY" -n1 bash -euo pipefail -c 'run_one "$1"' _

echo "flood_https: done" >&2
