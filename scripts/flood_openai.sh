#!/usr/bin/env bash
# Flood OpenAI Chat Completions API with curl — generates outbound TLS for spectral-mesh testing.
#
# WARNING: Uses your API key and incurs real billing. You may see HTTP 429 if CONCURRENCY is high.
#
#   export OPENAI_API_KEY=sk-...
#   ./scripts/flood_openai.sh
#   COUNT=100 CONCURRENCY=10 ./scripts/flood_openai.sh
#
# Env:
#   OPENAI_API_KEY       API key (required unless OPENAI_API_KEY_FILE is set)
#   OPENAI_API_KEY_FILE  Path to a file whose first line is the key (chmod 600 recommended)
#   COUNT (50), CONCURRENCY (5), MODEL (gpt-4o-mini), MAX_TOKENS (5), BASE_URL

set -euo pipefail

if [[ -z "${OPENAI_API_KEY:-}" && -n "${OPENAI_API_KEY_FILE:-}" ]]; then
	if [[ ! -f "$OPENAI_API_KEY_FILE" ]]; then
		echo "error: OPENAI_API_KEY_FILE is not a readable file: $OPENAI_API_KEY_FILE" >&2
		exit 1
	fi
	OPENAI_API_KEY="$(head -n1 "$OPENAI_API_KEY_FILE" | tr -d '\r' | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
fi

if [[ -z "${OPENAI_API_KEY:-}" ]]; then
	cat >&2 <<'EOF'
error: no OpenAI API key configured.

  Option A — export in the shell (session only):

    export OPENAI_API_KEY='sk-...'
    ./scripts/flood_openai.sh

  Option B — key file (first line = key, keep permissions tight):

    printf '%s\n' 'sk-...' > "${HOME}/.openai_api_key"
    chmod 600 "${HOME}/.openai_api_key"
    OPENAI_API_KEY_FILE="${HOME}/.openai_api_key" ./scripts/flood_openai.sh

Get a key: https://platform.openai.com/api-keys
EOF
	exit 1
fi

COUNT="${COUNT:-50}"
CONCURRENCY="${CONCURRENCY:-5}"
MODEL="${MODEL:-gpt-4o-mini}"
MAX_TOKENS="${MAX_TOKENS:-5}"
BASE_URL="${BASE_URL:-https://api.openai.com/v1/chat/completions}"

export OPENAI_API_KEY MODEL MAX_TOKENS BASE_URL

echo "flood_openai: COUNT=$COUNT CONCURRENCY=$CONCURRENCY MODEL=$MODEL MAX_TOKENS=$MAX_TOKENS" >&2
echo "flood_openai: OpenAI charges apply — sleep 3s (Ctrl+C to cancel)" >&2
sleep 3

# xargs passes each line of seq as $1 to bash -c
seq 1 "$COUNT" | xargs -P "$CONCURRENCY" -n1 bash -euo pipefail -c '
i="$1"
body=$(printf "%s" "{\"model\":\"${MODEL}\",\"messages\":[{\"role\":\"user\",\"content\":\"spectral-mesh flood ${i}\"}],\"max_tokens\":${MAX_TOKENS}}")
curl -fsS --max-time 90 \
	-X POST "${BASE_URL}" \
	-H "Authorization: Bearer ${OPENAI_API_KEY}" \
	-H "Content-Type: application/json" \
	-d "${body}" \
	-o /dev/null
' _

echo "flood_openai: done" >&2
