# spectral-edge: production patterns

This runbook complements **[`EDGE.md`](EDGE.md)** (full flags) and **[`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md)** (shared policy with `spectral-mesh`).

## Placement

- Terminate TLS **in front** of `spectral-edge` (cloud LB, NGINX, Envoy, API Gateway). Bind the edge to **loopback** or a private interface and front it with your edge proxy, or serve HTTPS directly with **`-tls-cert` / `-tls-key`**.
- Prefer **`-listen 127.0.0.1:8080`** (or a Unix socket if you add a wrapper) so the process is not exposed on all interfaces by default.

## Authentication

| Pattern | How |
|--------|-----|
| **Shared API key** | **`-api-key`** or **`SPECTRAL_EDGE_API_KEY`**; clients send **`X-Api-Key`** or **`Authorization: Bearer`**. **`/healthz`** and **`/readyz`** stay unauthenticated for probes. |
| **Metrics without the app key** | **`-metrics-listen :9091`** so **`/metrics`** is only on that address while the main **`-listen`** stays key-protected. |
| **Mutual TLS** | **`-tls-cert`**, **`-tls-key`**, and **`-tls-client-ca`** to require client certificates from callers. |

## Client IP and `X-Forwarded-For`

- Set **`-trusted-proxy-cidrs`** to the CIDRs of your **immediate** reverse proxies (e.g. load balancer subnets). Only then are **`X-Forwarded-For`** / **`X-Real-Ip`** honored for **`client_ip`** in **`policy_alert`** and rate limiting.
- Leaving trusted CIDRs **empty** keeps legacy behavior (first **`X-Forwarded-For`** hop), which is easier to spoof—avoid in production.

## Rate limiting (two layers)

1. **HTTP request rate limit (per client IP):** **`-http-ratelimit-rps`** with optional **`-http-ratelimit-burst`** (burst defaults from RPS if unset). Applies **before** API-key auth; **`/healthz`** and **`/readyz`** are exempt. Replies with **429**; metric **`spectral_edge_http_requests_rate_limited_total`**.
2. **Policy alert rate limits:** **`-alert-max-per-window`**, **`-alert-max-per-client-per-window`**, **`-alert-window`**—these cap **`policy_alert`** volume, not raw HTTP traffic.

For heavy abuse protection, also rate-limit at your **ingress** (NGINX, Envoy, WAF).

## Suggested starting points (tune to your SLOs)

These are **examples**, not universal defaults:

| Concern | Example flags |
|--------|----------------|
| Timeouts | **`-read-header-timeout 10s`**, **`-read-timeout 60s`**, **`-write-timeout 120s`** (defaults in binary are already in this ballpark). |
| Body size | **`-max-body`** aligned with largest expected JSON payload (default 4 MiB). |
| Edge HTTP throttle | **`-http-ratelimit-rps 50`** (or stricter) once **`-trusted-proxy-cidrs`** is correct. |
| Observability | **`-access-log`**, **`-generate-request-id`**, scrape **`/metrics`** (or **`-metrics-listen`**). |
| Upstream | Set **`-upstream`** and monitor **`spectral_edge_upstream_errors_total`** and upstream latency histograms. |

See **[`EDGE_CAPACITY.md`](EDGE_CAPACITY.md)** for load and sizing notes.

## Alerts

Merge **[`monitoring/prometheus/spectral-edge-rules.yml`](../monitoring/prometheus/spectral-edge-rules.yml)** into your Prometheus rule set, or use them as templates.

## Related

- Threat model: **[`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md)**
- AWS EKS + API Gateway: **[`DEPLOY_AWS_EKS_API_GATEWAY.md`](DEPLOY_AWS_EKS_API_GATEWAY.md)**
