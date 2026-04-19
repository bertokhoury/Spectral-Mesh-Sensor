# spectral-edge: capacity and load notes

There is no substitute for measuring your own policy and hardware. The points below set expectations and point at **repeatable** checks in this repository.

## Memory and buffering

- Each request buffers the body up to **`-max-body`** (default 4 MiB) for scanning. Concurrent requests scale memory roughly with **concurrency × min(body size, max-body)**.
- Response scanning (**`-scan-responses`**) buffers eligible upstream responses up to the same **`-max-body`** limit per request.

## CPU

- Matching uses the shared **Aho–Corasick** engine; cost grows with **buffer size** and **pattern set**, not only raw pattern count.
- Gzip request bodies (**`Content-Encoding: gzip`**) add decompression work; see metric **`spectral_edge_request_body_gunzip_total`**.

## In-repo checks

**Micro-benchmark (in-process, no network I/O to a real remote):**

```bash
go test ./cmd/spectral-edge/... -bench=BenchmarkEdgeProxyThroughput -benchmem -count=5
```

This exercises **policy scan + reverse proxy** to a local `httptest` server.

**Optional HTTP load tool** (install [`hey`](https://github.com/rakyll/hey) or similar), with `spectral-edge` listening on loopback and **`-upstream`** pointed at a stable test origin (see [`EDGE.md`](EDGE.md) httpbin example):

```bash
hey -n 5000 -c 50 -m POST -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"Project Ethos smoke"}]}' \
  http://127.0.0.1:8080/v1/chat/completions
```

Watch **`spectral_edge_http_request_duration_seconds`**, **`spectral_edge_policy_scan_duration_seconds`**, and **`spectral_edge_upstream_roundtrip_duration_seconds`** on Prometheus while you increase **`-c`** and **`-n`**.

## Production guidance

- Terminate TLS and enforce authentication **in front** of the edge where possible; use **`-trusted-proxy-cidrs`** for correct **client IP** attribution.
- Set **`-read-timeout`** / **`-write-timeout`** / **`-idle-timeout`** appropriate for your LLM latency.
- Use **`-metrics-listen`** on an internal bind for Prometheus when **`-api-key`** protects the main listener.
