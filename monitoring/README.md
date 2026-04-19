# Prometheus + Grafana (local observability)

Docker Compose runs **Prometheus** (scrapes **spectral-mesh** and **spectral-edge** on the host) and **Grafana** (dashboards provisioned from this folder).

## Ports

| Service     | Default URL | Notes |
|-------------|-------------|--------|
| **spectral-mesh** | `http://127.0.0.1:9090/metrics` | Run **on the host** (not in this compose file). Metrics bind to `-metrics-addr` (e.g. `:9090`). |
| **spectral-edge** | `http://127.0.0.1:8080/metrics` | Same port as **`-listen`** (default `:8080`) **unless** you set **`-metrics-listen`** — then **`/metrics`** is only on that address (plain HTTP). If the main listener uses **HTTPS** (`-tls-cert` / `-tls-key`), use **`https://`** for that scrape or scrape **`-metrics-listen`** over HTTP on loopback. |
| **Prometheus**  | `http://127.0.0.1:9091` | UI, targets, alerts. |
| **Grafana**     | `http://127.0.0.1:3000` | Default login `admin` / `admin` unless overridden. |

Prometheus listens on **9091** on the host so it does not collide with the sensor’s default **9090** metrics port. **spectral-edge** defaults to **8080** so it does not collide with either.

### spectral-edge auth and scraping

If you set **`-api-key`** (or **`SPECTRAL_EDGE_API_KEY`**), **`/metrics`** requires the same credential as other protected routes (**`X-Api-Key`** or **`Authorization: Bearer`**). **`/healthz`** and **`/readyz`** stay unauthenticated for Kubernetes-style probes.

Options:

- Omit **`-api-key`** in lab setups so Prometheus can scrape **`http://host:8080/metrics`** without extra configuration.
- Add a **`bearer_token`** (or equivalent **`authorization`** block) to the **`spectral-edge` scrape job** in **`prometheus.yml`** so Prometheus sends a **`Bearer`** token matching your **`-api-key`**. Match your Prometheus version’s scrape schema.
- Terminate TLS and auth on a **reverse proxy** in front of edge, and scrape only from a trusted network.

See **[`docs/EDGE.md`](../docs/EDGE.md)** for edge flags.

Example **Prometheus alert rules** for edge (upstream errors, latency, alert rate, 413s): [`prometheus/spectral-edge-rules.yml`](prometheus/spectral-edge-rules.yml). To use them, add a **`rule_files:`** entry (or equivalent) in your Prometheus config and reload; the Compose file mounts only [`prometheus/prometheus.yml`](prometheus/prometheus.yml), so merge rules there or add a second volume.

## Quick start

1. **Start the sensor** on the same machine (metrics on `:9090`):

   ```bash
   sudo ./spectral-mesh -metrics-addr :9090
   ```

2. **Optional — spectral-edge** (HTTP + `/metrics` on the same address by default):

   ```bash
   make edge
   ./spectral-edge -listen 127.0.0.1:8080
   ```

   If you use **`-metrics-listen 127.0.0.1:9092`**, add a second scrape job (or change targets) so Prometheus hits **`:9092`** for **`/metrics`**, not **`-listen`**.

   For a quick smoke test without the full mesh, drive edge only (see **[`scripts/simulate_edge.sh`](../scripts/simulate_edge.sh)**). Optional load: **[`scripts/load_edge_smoke.sh`](../scripts/load_edge_smoke.sh)**. For **Grafana** time series, **[`scripts/simulate_edge_grafana.sh`](../scripts/simulate_edge_grafana.sh)** sends **proxy-path** traffic (not only **`/v1/scan`**) so **`spectral_edge_http_requests_total`** updates.

   If you use another port, TLS, or a **GHCR** image from **[`release-edge`](../.github/workflows/release-edge.yml)**, edit **[`prometheus/prometheus.yml`](prometheus/prometheus.yml)** under the `spectral-edge` job (`targets`, `scheme`, `tls_config`, etc.).

3. **Start Prometheus + Grafana** from this directory:

   ```bash
   cd monitoring
   docker compose up -d
   ```

4. Open **Grafana** → **Dashboards** → folder **Spectral Mesh** → **Spectral mesh** (host sensor) and **Spectral edge** (HTTP edge), or search by title.

5. In **Prometheus** (`http://localhost:9091/targets`), confirm **`spectral-mesh`** is **UP**; **`spectral-edge`** is **UP** when the edge binary is listening on the scraped port (otherwise **DOWN** until you start it).

### Optional: Grafana admin password

```bash
GRAFANA_ADMIN_PASSWORD='your-secret' docker compose up -d
```

## Scrape configuration

[`prometheus/prometheus.yml`](prometheus/prometheus.yml) uses target `host.docker.internal:9090` (mesh) and `host.docker.internal:8080` (edge) so the Prometheus container can reach the host’s listeners. `docker-compose.yml` sets `extra_hosts: host.docker.internal:host-gateway` (works on Docker 20.10+ Linux).

If scraping stays **DOWN**:

- **spectral-mesh:** `curl -sS http://127.0.0.1:9090/metrics | head`
- **spectral-edge:** `curl -sS http://127.0.0.1:8080/metrics | head` (adjust port / scheme to match **`-listen`** and TLS)
- On older setups without `host-gateway`, replace targets with your Docker bridge gateway IP (often `172.17.0.1:9090` and `:8080`) or run Prometheus with `network_mode: host` (advanced).

## Dashboards

[`grafana/dashboards/spectral-mesh.json`](grafana/dashboards/spectral-mesh.json) (host sensor) and [`grafana/dashboards/spectral-edge.json`](grafana/dashboards/spectral-edge.json) (edge, including latency panels) are provisioned automatically. Re-import manually after edits: **Dashboards → New → Import → Upload JSON**.

**Edge metrics** include counters (requests, alerts, truncations, allowlist/dedupe/rate-limit suppressions, policy reloads, upstream errors, gzip decode, generated **X-Request-Id**, response-scan alerts when enabled) and histograms (request duration by handler, policy scan duration, upstream round-trip). The **Spectral edge** Grafana dashboard charts throughput, **optional features** (gunzip, request IDs, response policy alerts), p50/p95 latency, suppression rates, upstream errors, and SIGHUP reload activity. See **[`docs/EDGE.md`](../docs/EDGE.md)**.

## Stopping

```bash
docker compose down
```

Data is kept in Docker volumes `prometheus-data` and `grafana-data` until you remove them (`docker compose down -v`).
