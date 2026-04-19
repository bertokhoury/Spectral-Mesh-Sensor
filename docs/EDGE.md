# Network edge (`spectral-edge`)

The host sensor (`spectral-mesh`) sees TLS plaintext via eBPF on **OpenSSL** `SSL_write`. **`spectral-edge`** applies the **same policy JSON** and **Aho–Corasick** matching to **HTTP request bodies** after TLS has been terminated elsewhere (reverse proxy, load balancer, or service mesh).

**Policy parity and running both:** **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)**. **Production patterns (auth, trusted proxies, rate limits):** **[`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)**.

## When to use it

- You already terminate TLS in front of the app (NGINX, Envoy, cloud LB) and can route HTTP to an internal hop.
- You want **substring / policy_alert** parity with the Linux agent for **API-style** traffic (JSON bodies to LLM endpoints).
- You do **not** need kernel hooks; **CGO is not required** (`CGO_ENABLED=0`).

## Limitations

- Only data that **passes through** this process is scanned. Traffic that bypasses the edge (direct internet, other regions) is not seen.
- Bodies larger than **`-max-body`** are rejected with `413` (no streaming scan in this version).
- **`sensor_kind: edge`** appears in `policy_alert` logs; **`bpf_blocking_enabled`** is always **false** at the edge. Use **`-reject-on-block-rule`** to return **403** when a rule has `action: block` instead of forwarding.
- **Response bodies** are scanned only when **`-upstream`** and **`-scan-responses`** are set (observe-only; JSON/XML/text-like `Content-Type`; same **`-max-body`** buffer limit).

## Build and run

```bash
make edge
# or
CGO_ENABLED=0 go build -o spectral-edge ./cmd/spectral-edge
```

### AWS EKS + API Gateway (VPC Link)

For **internal NLB** + **Amazon API Gateway** HTTP API, see **[`DEPLOY_AWS_EKS_API_GATEWAY.md`](DEPLOY_AWS_EKS_API_GATEWAY.md)** and the **[`helm/spectral-edge`](../helm/spectral-edge/)** chart.

### Google GKE + internal load balancer

For **GKE** with an **internal** load balancer Service, Artifact Registry, and **`values-gcp.yaml`**, see **[`DEPLOY_GCP_GKE.md`](DEPLOY_GCP_GKE.md)** and **[`deploy/gcp`](../deploy/gcp/)**.

### Azure AKS + internal load balancer

For **AKS** with an **internal** Azure load balancer, ACR, and **`values-azure.yaml`**, see **[`DEPLOY_AZURE_AKS.md`](DEPLOY_AZURE_AKS.md)** and **[`deploy/azure`](../deploy/azure/)**.

### Container image (edge-only)

The repository root **`Dockerfile`** builds **spectral-mesh** (eBPF). For **`spectral-edge`** alone, use **`Dockerfile.edge`** (static binary, **distroless** runtime):

```bash
make edge-docker
# or
docker build -f Dockerfile.edge -t spectral-edge:local .
docker run --rm -p 8080:8080 spectral-edge:local -listen :8080
```

### Release binaries and CI

Pushing a **version tag** `v*` runs **[`.github/workflows/release-edge.yml`](../.github/workflows/release-edge.yml)**: it publishes **tarballs** (`linux-amd64`, `linux-arm64`, `darwin-amd64`, `darwin-arm64`), **`checksums.txt`**, **`spectral-edge_buildinfo.txt`** (`go version -m`), and pushes a **GHCR** image `ghcr.io/<owner>/<repo>/spectral-edge:<tag>`. To build the same artifacts locally: [`scripts/build_spectral_edge_release.sh`](../scripts/build_spectral_edge_release.sh).

### Documentation for reviewers

- **Threat model and data flow:** [`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)
- **Edge vs host sensor:** [`EDGE_VS_MESH.md`](EDGE_VS_MESH.md)
- **Capacity / load hints:** [`EDGE_CAPACITY.md`](EDGE_CAPACITY.md)

### Example commands to start `spectral-edge`

**Local development (listen on loopback only — preferred over default `:8080`, which binds all interfaces):**

```bash
make edge
./spectral-edge -listen 127.0.0.1:8080
```

**With an explicit policy file:**

```bash
./spectral-edge -listen 127.0.0.1:8080 -policy /path/to/policy.json
```

**Scan-only smoke test** (uses built-in default patterns if you omit `-policy`):

```bash
./spectral-edge -listen 127.0.0.1:8080
curl -sS -X POST http://127.0.0.1:8080/v1/scan -d 'test Project Ethos'
```

**Reverse proxy** (scan the body, then forward to the origin):

Use your real LLM or API base URL. Hostnames like **`api.example.com`** are documentation placeholders and often **do not resolve**, which produces logs such as `lookup api.example.com: no such host` after a successful scan.

```bash
./spectral-edge -listen 127.0.0.1:8080 -upstream https://api.openai.com
```

Quick echo test (reachable host; pair with `PATH_SUFFIX=/post` when using [`scripts/simulate_edge.sh`](../scripts/simulate_edge.sh), since httpbin serves **`/post`** rather than OpenAI-style paths):

```bash
./spectral-edge -listen 127.0.0.1:8080 -upstream https://httpbin.org
PATH_SUFFIX=/post ./scripts/simulate_edge.sh
```

**With a shared API key** (clients and Prometheus must send `X-Api-Key` or `Authorization: Bearer`; `/healthz` and `/readyz` stay open):

```bash
./spectral-edge -listen 127.0.0.1:8080 -api-key "${SPECTRAL_EDGE_API_KEY}"
```

Place the process **behind** your TLS terminator and configure **`-upstream`** to match your provider. For production, bind **`127.0.0.1`** (or a Unix socket behind a reverse proxy), put auth in front, and ship `policy_alert` JSON like the host sensor.

## Flags (selected)

| Flag | Meaning |
|------|---------|
| `-listen` | HTTP listen address (default `:8080`). |
| `-policy` | Policy JSON path; omit for built-in defaults. |
| `-upstream` | If set, reverse-proxy to this origin after scanning. |
| `-max-body` | Max bytes buffered per request (default 4 MiB). |
| `-tls-cert` / `-tls-key` | If both set, serve HTTPS instead of plain HTTP. |
| `-api-key` | If set (or env `SPECTRAL_EDGE_API_KEY`), require `X-Api-Key` or `Authorization: Bearer` for all routes **except** `/healthz` and `/readyz`. |
| `-trusted-proxy-cidrs` | Comma-separated CIDRs. `X-Forwarded-For` / `X-Real-Ip` are used only when the direct client IP (`RemoteAddr`) falls in these nets. Empty keeps **legacy** behavior (first `X-Forwarded-For` hop), which is easier to spoof—set CIDRs in production. |
| `-http-ratelimit-rps` | Max sustained **HTTP** requests per client IP per second (0 = off). Runs **before** API-key auth; **`/healthz`** and **`/readyz`** exempt. Responds **429**; see metric `spectral_edge_http_requests_rate_limited_total`. |
| `-http-ratelimit-burst` | Token-bucket burst per IP for `-http-ratelimit-rps`; **0** = auto from RPS. |
| `-allowlist` | JSON allowlist: `user_agent_prefixes` skips **edge** `policy_alert` logs for matching User-Agents; `comm_prefixes` is used by the host sensor only. |
| `-alert-dedupe-window` | Suppress duplicate alerts for the same **client IP + rule id** within this duration (`0` = off). |
| `-alert-max-per-window` / `-alert-max-per-client-per-window` / `-alert-window` | Global and per–client-IP alert caps over a sliding window (`0` = unlimited). |
| `-scan-path` | Path for POST scan API (default `/v1/scan`). |
| `-proxy-mount-path` | If set (e.g. `/v1`), only paths under this prefix are scanned and proxied; control paths stay at repo root (`/healthz`, …). |
| `-read-header-timeout` / `-read-timeout` / `-write-timeout` / `-idle-timeout` | `http.Server` timeouts (see Go docs). |
| `-shutdown-timeout` | Graceful shutdown timeout (default `8s`). |
| `-metrics-listen` | If set, expose **`/metrics` only** on this address (not on `-listen`). Use when the main listen port is protected by `-api-key` but Prometheus should scrape without the key. |
| `-generate-request-id` | If the request has no **`X-Request-Id`**, generate one (32 hex chars) and echo it on the response. |
| `-access-log` | Structured **`http_access`** logs (method, path, status, duration); skips `/healthz` and `/readyz`. |
| `-scan-responses` | With **`-upstream`**, scan upstream **response** bodies for policy matches (requires 2xx; same content-type heuristics as typical text/JSON/XML). |
| `-tls-client-ca` | PEM CA bundle for **mutual TLS**: require and verify client certificates (**requires** `-tls-cert` / `-tls-key`). |

**Policy reload:** send **`SIGHUP`** to reload **`-policy`** from disk (same as `spectral-mesh`). Reloading **`-allowlist`** from the same path is supported on SIGHUP. Built-in default policy (no `-policy` file) cannot be reloaded via SIGHUP.

## Observability

- **`traceparent`:** If present, the W3C trace id is copied into `policy_alert` as **`trace_id`** (32 hex chars).
- **OpenAPI:** [`api/spectral-edge.openapi.yaml`](../api/spectral-edge.openapi.yaml) documents core HTTP routes.

## Prometheus and Grafana

`/metrics` is served on the **same** HTTP address as the edge (`-listen`, default **`:8080`**), unless **`-metrics-listen`** is set (then metrics live only on that address). Counters include `spectral_edge_http_requests_total`, `spectral_edge_http_requests_rate_limited_total` (when **`-http-ratelimit-rps`** is set), `spectral_edge_policy_alerts_total`, `spectral_edge_body_truncated_total`, `spectral_edge_policy_alerts_allowlist_skipped_total`, `spectral_edge_policy_alerts_dedupe_suppressed_total`, `spectral_edge_policy_alerts_rate_limited_total`, `spectral_edge_policy_reloads_total`, `spectral_edge_policy_reload_errors_total`, `spectral_edge_upstream_errors_total`, `spectral_edge_request_body_gunzip_total` (gzip **Content-Encoding** on requests), `spectral_edge_request_id_generated_total`, `spectral_edge_response_policy_alerts_total` (when **`-scan-responses`**). Histograms: `spectral_edge_http_request_duration_seconds`, `spectral_edge_policy_scan_duration_seconds`, `spectral_edge_upstream_roundtrip_duration_seconds`.

Local Docker Compose under [`monitoring/`](../monitoring/README.md) scrapes **`host.docker.internal:8080`** for the `spectral-edge` job; adjust `monitoring/prometheus/prometheus.yml` if you change the listen port or scrape **`-metrics-listen`** separately. Grafana provisions a **Spectral edge** dashboard (folder **Spectral Mesh**) with throughput, **optional features** (gunzip, generated request IDs, response-scan alerts), cumulative stats, **p50/p95 latency** (request handler, policy scan, upstream RTT), **suppression pipeline** (allowlist / dedupe / rate limit rates), **upstream transport errors**, and **policy reload** (success vs error rates).

Example **Prometheus alert rules** (copy or merge into your rule files): [`monitoring/prometheus/spectral-edge-rules.yml`](../monitoring/prometheus/spectral-edge-rules.yml).

## Shared components

See also **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)** for one policy file across mesh and edge.

- **`internal/policy`** — load and validate policy documents.
- **`internal/policyengine`** — matcher + **`Scan`** used by both `spectral-mesh` and `spectral-edge`.
- **`internal/rollbuf`** — **MatchRuleIndices** / redaction helpers used inside **`policyengine.Engine`**.
- **`internal/dedupe`** — optional dedupe window for edge alerts.
- **`internal/allowlist`** — `user_agent_prefixes` for edge; `comm_prefixes` for mesh.
