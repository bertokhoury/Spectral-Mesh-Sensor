# spectral-edge: threat model and data flow

This document summarizes **what the process touches**, **what can be spoofed**, and **what leaves the host** in logs. It is aimed at security reviewers and operators.

## Role

`spectral-edge` is an HTTP server that **buffers request bodies** (up to **`-max-body`**), runs **policy substring matching** (same JSON as `spectral-mesh`), optionally **reverse-proxies** to **`-upstream`**, and may **scan selected upstream response bodies** when **`-scan-responses`** is set.

## Data flow (happy path)

```mermaid
flowchart LR
  Client([Client / mesh / LB])
  Edge[spectral-edge]
  Up[Upstream API]
  Logs[(stdout logs)]
  Prom[(Prometheus scrape)]

  Client -->|HTTP(S)| Edge
  Edge -->|optional proxy| Up
  Edge --> Logs
  Edge --> Prom
```

1. **Ingress:** TLS may be terminated in front of `spectral-edge` (common) or on the process (**`-tls-cert`** / **`-tls-key`**). The body is read into memory for scanning.
2. **Policy:** Matching uses the configured policy engine; **no** kernel hooks.
3. **Egress:** If **`-upstream`** is set, the (possibly replaced) body is forwarded; responses are streamed back except when response scanning buffers a copy.
4. **Telemetry:** Prometheus metrics on **`/metrics`** (or **`-metrics-listen`** only). Structured JSON logs on **stdout** (`policy_alert`, optional `http_access`).

## Trust boundaries

| Topic | Risk | Mitigations |
|--------|------|-------------|
| **Client IP for alerts / rate limits** | `X-Forwarded-For` can be spoofed if trusted blindly. | Set **`-trusted-proxy-cidrs`** so only hops behind your known reverse proxies influence **`client_ip`**. If unset, legacy behavior trusts `X-Forwarded-For` (weaker). |
| **API authentication** | Open routes if no **`-api-key`**. | Set **`-api-key`** (or front with mTLS via **`-tls-client-ca`**). Note **`/healthz`** and **`/readyz`** stay unauthenticated by design for probes. |
| **Metrics exposure** | **`/metrics`** can leak operational detail. | Put metrics on a loopback-only **`-metrics-listen`**, or protect **`/listen`** with **`-api-key`** and scrape the metrics port separately. |
| **Secrets in bodies** | Full body may be hashed or redacted in logs depending on flags. | Use defaults that minimize payload in logs; avoid **`-log-payload-sha256`** unless needed; tune **`-log-redacted-preview`**. |
| **Upstream** | Process forwards scanned bytes to **`-upstream`**; TLS to upstream uses system roots. | Pin expectations in your architecture review; use private networking where possible. |

## What is *not* guaranteed

- **Coverage:** Only traffic **routed through** this process is inspected. Side channels, other regions, or clients that bypass the edge are invisible.
- **Streaming:** Bodies larger than **`-max-body`** are rejected (**413**); there is no incremental/streaming matcher for arbitrary-sized bodies in this version.
- **Non-HTTP protocols:** WebSockets, raw TCP, and gRPC over non-HTTP frontends are out of scope unless framed as HTTP bodies through this hop.

## Related

- Operational sizing notes: [`EDGE_CAPACITY.md`](EDGE_CAPACITY.md)
- Comparison to the host sensor: [`EDGE_VS_MESH.md`](EDGE_VS_MESH.md)
