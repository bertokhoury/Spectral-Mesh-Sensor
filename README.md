# Spectral Mesh

Userspace-assisted DLP sensor: attach eBPF uprobes to OpenSSL `SSL_write`, copy outbound TLS plaintext chunks to a ring buffer, and scan them with Aho–Corasick substring matching. When a policy pattern matches, the tool logs an alert and a **redacted** copy of the buffer—useful for catching secrets and PII before they reach AI APIs (or any TLS peer using `libssl`).

**Scope today:** observation and logging with redaction in Go. Optional **kernel-side blocking** (`-enable-bpf-blocking`) can wipe matching plaintext in the outbound buffer before it is sent; keep it off unless you explicitly want that behavior.

## Contents

- [How it works](#how-it-works)
- [Requirements](#requirements)
- [Build](#build)
- [Run](#run)
- [CLI flags and environment](#cli-flags-and-environment)
- [Policy patterns](#policy-patterns)
- [BPF blocking and the verifier](#bpf-blocking-and-the-verifier)
- [Logging and metrics](#logging-and-metrics)
- [Try it](#try-it)
- [Docker](#docker)
- [Network edge (spectral-edge)](#network-edge-spectral-edge)
- [OpenShift](#openshift)
- [Repository layout](#repository-layout)
- [Testing, CI, and load benchmarks](#testing-ci-and-load-benchmarks)
- [HTTPS flood script (no API key)](#https-flood-script-no-api-key)
- [OpenAI flood script (live API)](#openai-flood-script-live-api)
- [Simulation scripts](#simulation-scripts)
- [Tests layout](#tests-layout)
- [Enterprise support](#enterprise-support)
- [Managed SaaS architecture](#managed-saas-architecture)
- [Enterprise self-hosted](#enterprise-self-hosted)
- [Roadmap](#roadmap)

## How it works

1. **Discovery** — Scan `$HOST_PROC` (default `/proc`) for `*/maps` entries listing mapped `libssl.so` (any 1.1 / 3.x), resolve paths under each process root, and attach a uprobe on `SSL_write` once per library inode. Discovery repeats every 10 seconds to pick up new processes.
2. **Capture** — The BPF program reserves a ringbuf slot, copies up to 512 bytes from the user buffer, records the chunk length, and submits PID and `comm`. If ring buffer reservation fails, a per-CPU kernel counter is incremented (exposed as a Prometheus gauge).
3. **Match** — Go appends each chunk to a **per-PID rolling buffer** (last ~4 KiB) and runs Aho–Corasick on that buffer. That way a sensitive substring split across multiple `SSL_write` calls—common with **HTTP/2** (small TLS records)—can still match. Match cost scales with rolling-buffer size, not naïvely with pattern count alone. Rolling state for exited PIDs is pruned on the same 10-second tick as discovery. Optional **allowlist** (`-allowlist`) skips alerts by process name prefix; **dedupe** (`-alert-dedupe-window`) suppresses repeat PID+rule alerts in a time window.
4. **Redact** — On match, overlapping runs are masked with `*` in the logged copy. If `-enable-bpf-blocking` is on and a rule has `action: block`, the eBPF program may overwrite the user buffer (see [`docs/PACKAGING.md`](docs/PACKAGING.md) and [BPF blocking](#bpf-blocking-and-the-verifier) below).

## Requirements

- **Linux only (runtime).** The sensor loads eBPF programs and a **ring-buffer** map; those APIs exist on Linux, not on **macOS** or **Windows**. If you run the binary on Darwin you will see errors such as `map type RingBuf ... not supported on darwin`. Use a Linux host, VM, or cloud instance to run `spectral-mesh`. For HTTP-body policy testing without BPF, build and run **`spectral-edge`** (see [`docs/EDGE.md`](docs/EDGE.md)).
- **Linux** with BTF available (e.g. `/sys/kernel/btf/vmlinux`) for CO-RE-style builds.
- **Toolchain:** `clang`, `llvm`, `libbpf` development headers; `bpftool` to generate `bpf/vmlinux.h`.
- **Go:** version compatible with `go.mod` (see repo root).
- **Privileges:** attaching uprobes and loading BPF typically requires appropriate capabilities (often `root` or `CAP_SYS_ADMIN` / `CAP_BPF` depending on the system).

**libssl:** Probes target the `SSL_write` symbol in whatever `libssl.so` processes map (e.g. `.so.3` on RHEL 9). Mismatched or statically linked OpenSSL will not be seen.

## Build

### Kernel BTF header

Generate the kernel BTF header (once per machine or after kernel changes):

```bash
bpftool btf dump file /sys/kernel/btf/vmlinux format c > bpf/vmlinux.h
```

### BPF bindings (`go generate`)

`main.go` uses **`bpf2go`** to compile `bpf/scrubber.c` for **amd64** and **arm64** BPF targets. Generated files: `spectral_*_bpfel.go` and `.o` (do not edit). The `//go:generate` lines pass **`-no-strip`** so a host **`llvm-strip`** binary is not required; you still need **`clang`** and **libbpf** headers on the machine that runs `go generate`.

**On Linux** (Fedora/RHEL: `dnf install clang llvm libbpf-devel`; Debian/Ubuntu: `apt install clang llvm libbpf-dev`):

```bash
make generate   # or: BPF2GO_CFLAGS=... go generate ./...
make build      # CGO_ENABLED=1 go build -o spectral-mesh .
```

Or in one step:

```bash
make   # runs generate then build
```

**On macOS**, Homebrew’s **`libbpf`** formula is **Linux-only**, so run generation inside Docker (requires Docker Desktop or compatible engine):

```bash
make generate-docker
```

The Makefile uses an **Ubuntu 24.04** image (`GO_GEN_IMAGE`, overridable) with **clang 18** and **`GOTOOLCHAIN=auto`** so the Go version matches `go.mod`. Then build the sensor on Linux or cross-compile as you normally would.

### Clean

```bash
rm -f spectral-mesh spectral_x86_bpfel.go spectral_x86_bpfel.o spectral_arm64_bpfel.go spectral_arm64_bpfel.o
```

## Run

```bash
sudo ./spectral-mesh
```

With Prometheus metrics on port 9090 and a policy file:

```bash
sudo ./spectral-mesh -metrics-addr :9090 -policy /path/to/policy.json
```

On startup you should see JSON logs including `discover_start` and `uprobe_attached` for hooked `libssl` paths; leave it running and generate TLS traffic from processes using OpenSSL (e.g. `curl`, many language HTTP clients).

## CLI flags and environment

| Flag | Meaning |
|------|---------|
| `-policy` | Path to a JSON policy file (see [Policy patterns](#policy-patterns)). If omitted, built-in defaults from `internal/policy` are used. |
| `-metrics-addr` | HTTP listen address for Prometheus metrics plus `/healthz`, `/readyz`, and `/version` (for example `:9090`). Empty disables the HTTP server. |
| `-log-level` | `debug`, `info`, `warn`, or `error`. |
| `-ringbuf-bytes` | BPF ring buffer size in bytes (power of two, multiple of page size; `0` = 16 MiB). Tune if `spectral_mesh_ringbuf_reserve_drops_total` grows. |
| `-log-redacted-preview` | If `false`, `policy_alert` logs omit the `redacted_preview` field (metadata only). |
| `-alert-max-per-window` | Max logged alerts per `-alert-window` across all PIDs (`0` = unlimited). |
| `-alert-max-per-pid-per-window` | Max logged alerts per PID per window (`0` = unlimited). |
| `-alert-window` | Window for alert caps (default `1m`). |
| `-alert-dedupe-window` | Suppress duplicate alerts for the same PID+rule within this duration (`0` = off). |
| `-allowlist` | JSON file with `comm_prefixes` to skip alerts by process name (host sensor). The same file may include `user_agent_prefixes` for **`spectral-edge`** (see [`docs/EDGE.md`](docs/EDGE.md)). |
| `-enable-bpf-blocking` | Load `action: block` rules into the kernel (may wipe outbound TLS plaintext); default **off**. |
| `-log-payload-sha256` | Add `payload_sha256` of the rolling plaintext buffer to `policy_alert` logs. |
| `-version` | Print `version`, `git_commit`, and `build_time`, then exit (values set when built via `make`). |

| Environment | Meaning |
|-------------|---------|
| `LOG_LEVEL` | Default for `-log-level` when you do not pass the flag. |
| `HOST_PROC` | Root used instead of `/proc` for discovery and PID lifecycle pruning (no trailing slash). Useful if the process tree is exposed at a different mount in a container. |

**Policy reload:** if `-policy` points to a file, send **`SIGHUP`** to reload patterns without restarting (see [`docs/RUNBOOK.md`](docs/RUNBOOK.md)).

**Build identity:** `make` injects **`version`**, **`git_commit`**, and **`build_time`** into the binary. They appear in the **`sensor_active`** log line, on **`GET /version`** (JSON, when `-metrics-addr` is set), and via **`-version`**. For what data leaves the host in logs and metrics, see [`docs/DATA_HANDLING.md`](docs/DATA_HANDLING.md).

## Policy patterns

- **Built-in defaults** are defined in `internal/policy` (`DefaultPatterns`): API keys, PEM markers, `Bearer` / `Authorization:`, cloud-style env markers, common token prefixes, PII phrases, and classification text—plus sample strings such as `Project Ethos` and `Internal-Secret`.
- **External policy** — Prefer **v2** JSON with `schema_version` and `rules` (`id`, `pattern`, `severity`, `action`: `observe` or `block`). Legacy `patterns` arrays still work.

```json
{
  "schema_version": 2,
  "rules": [
    {"id": "ex", "pattern": "Bearer ", "severity": "high", "action": "observe"}
  ]
}
```

See `policy.example.json`. Use `-policy /path/to/file.json` (no rebuild required). Pattern count and length are capped (`internal/policy` limits). **`action: block`** patterns are limited to **16 bytes** and matched in-kernel only in the **first ~32 bytes** of each captured TLS chunk (verifier-safe bounds); use **`observe`** for longer needles (full userspace rolling buffer).

**Packaging:** Helm chart under `helm/spectral-mesh/`, systemd example under `packaging/systemd/`, notes in [`docs/PACKAGING.md`](docs/PACKAGING.md). Example allowlist: `allowlist.example.json`.

## BPF blocking and the verifier

Kernel blocking is **off by default** (`-enable-bpf-blocking`). When enabled, `action: block` rules are loaded into BPF; on a match, the program zeros the outbound user buffer (in fixed **64-byte** chunks and **1-byte** tails so the Linux BPF verifier accepts `bpf_probe_write_user` sizes).

**Semantics differ from userspace matching:** in-kernel substring search uses **short patterns (≤ 16 bytes)** and a **small scan window** in each captured chunk (see `bpf/scrubber.c`). Userspace still runs the full rolling buffer and longer patterns for **`observe`** rules.

Changing `bpf/scrubber.c` requires `go generate ./...` and a rebuild; load failures usually mean the verifier rejected the program (bounds, loop complexity, or helper arguments). CI compiles BPF on every push so broken C is caught early.

## Logging and metrics

- **Logs** are **JSON** to stdout (`log/slog`), suitable for shipping to a log stack or SIEM. Alerts use the `policy_alert` message with `schema_version`, `rule_id`, `matched_rule_ids`, `severity`, `action`, **`bpf_blocking_enabled`**, **`kernel_wipe_eligible`**, **`kernel_wipe_applied`**, plus `comm`, `pid`, optional `redacted_preview` / `payload_sha256`.
- **Metrics** (when `-metrics-addr` is set) use Prometheus naming, including:
  - `spectral_mesh_ringbuf_events_total` — chunks read from the ring buffer
  - `spectral_mesh_policy_alerts_total` — policy matches actually logged (after rate limiting)
  - `spectral_mesh_policy_alerts_rate_limited_total` — matches suppressed by rate limits
  - `spectral_mesh_ringbuf_reserve_drops_total` — kernel-side `bpf_ringbuf_reserve` failures (summed from per-CPU BPF counters)
  - `spectral_mesh_tls_blocked_writes_kernel_total` — kernel-side plaintext wipes when blocking is enabled (per-CPU sum)
  - `spectral_mesh_policy_alert_dedupe_suppressed_total` — matches suppressed by the dedupe window
  - `spectral_mesh_policy_block_match_observe_only_total` — block-rule matches while `-enable-bpf-blocking` is off (kernel did not wipe)
  - `spectral_mesh_bpf_blocking_enabled` — `1` or `0`
  - `spectral_mesh_policy_block_rules_configured` — number of block rules loaded toward the BPF limit (up to 8)
  - `spectral_mesh_uprobe_attach_success_total`, `spectral_mesh_uprobe_attach_open_errors_total`, `spectral_mesh_uprobe_attach_probe_errors_total`
  - `spectral_mesh_roll_buffer_pids_pruned_total`, `spectral_mesh_ringbuf_read_errors_total`
  - `spectral_mesh_policy_reloads_total`, `spectral_mesh_policy_reload_errors_total`

### Query metrics with `curl`

With `-metrics-addr :9090` (change host/port if you use another address), from the same machine:

```bash
# Full Prometheus text exposition
curl -sS http://127.0.0.1:9090/metrics

# Only this binary’s metrics (names prefixed with spectral_mesh_)
curl -sS http://127.0.0.1:9090/metrics | grep '^spectral_mesh'

# Liveness / readiness (HTTP 200 when ready)
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:9090/healthz
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:9090/readyz

# Build metadata (JSON)
curl -sS http://127.0.0.1:9090/version
```

**`curl: (7) Failed to connect`** means nothing is listening on that port—usually because the process was started **without** `-metrics-addr`, or you are curling from another host while the listener is only on the sensor machine (or inside a pod: use `kubectl port-forward` to `9090`). Confirm with `ss -tlnp | grep 9090` after starting:

`sudo ./spectral-mesh -metrics-addr :9090`

## Try it

**Terminal 1**

```bash
sudo ./spectral-mesh
```

**Terminal 2** — Any HTTPS request whose plaintext (after TLS) contains a forbidden substring should trigger an alert. Example (replace URL and body with something that includes a test pattern from your policy):

```bash
curl -sS -X POST https://example.com/ \
  -H "Content-Type: application/json" \
  -d '{"prompt": "Details on Project Ethos"}' >/dev/null
```

If you see nothing, confirm **Terminal 1** logged `uprobe_attached` for your host’s OpenSSL, and that you rebuilt after BPF changes (`go generate` + rebuild). For a deterministic single-request test you can force HTTP/1.1 (larger TLS writes): `curl --http1.1 ...`.

**`curl: (60) SSL certificate problem`** means OpenSSL could not validate the server chain against your trust store (missing or outdated CA bundle, custom MITM proxy, or minimal container image). Fix the trust store first—on Fedora/RHEL install or refresh CAs: `sudo dnf install -y ca-certificates` and ensure `/etc/pki/tls/certs/ca-bundle.crt` exists. Point curl at it explicitly if needed: `curl --cacert /etc/pki/tls/certs/ca-bundle.crt ...`. **Lab-only workaround:** `curl -k` skips verification (insecure); TLS still encrypts, but you lose server authentication.

For vendor APIs you need valid credentials and endpoints; the mesh does not depend on a specific provider.

## Docker

Multi-stage image (UBI 9) builds the binary and ships `spectral-mesh` under `/usr/local/bin/`. Building:

```bash
docker build -t spectral-mesh .
```

Running this meaningfully still requires host permissions for BPF and access to host `/proc` and libraries—typical deployments use a privileged DaemonSet or equivalent, not an isolated default bridge container. Pass flags such as `-metrics-addr :9090` via container `args` if you want metrics inside the pod.

## Network edge (spectral-edge)

For HTTP(S) **after** TLS termination (reverse proxy, load balancer, or service mesh), **`spectral-edge`** applies the **same policy JSON** to **request bodies**, logs **`policy_alert`** with **`sensor_kind: edge`**, and can **reverse-proxy** to **`-upstream`** after scanning. **No BPF and no CGO.**

```bash
make edge
./spectral-edge -listen 127.0.0.1:8080
# optional: TLS on the listen socket
./spectral-edge -listen :8443 -tls-cert /path/to/cert.pem -tls-key /path/to/key.pem
# optional: shared secret for all routes except /healthz and /readyz
./spectral-edge -api-key "$SPECTRAL_EDGE_API_KEY" ...
```

**Distribution:** **`Dockerfile.edge`** builds a **distroless** image for **spectral-edge** only (the root **`Dockerfile`** is **spectral-mesh**). Pushing a **`v*`** tag runs **[`.github/workflows/release-edge.yml`](.github/workflows/release-edge.yml)** (multi-arch **tarballs**, **checksums**, **`go version -m`** text, **GHCR** image). Details: **[`docs/EDGE.md`](docs/EDGE.md)**.

**Highlights:** configurable **`-scan-path`** (default `/v1/scan`), **`-proxy-mount-path`** to scope which URL prefixes are scanned, **`-trusted-proxy-cidrs`** for safe **`X-Forwarded-For`** handling, optional **`-http-ratelimit-rps`** (per-IP HTTP throttle before auth), **SIGHUP** policy reload, allowlist **`user_agent_prefixes`**, alert **dedupe** and **rate limits**, **`traceparent`** → **`trace_id`** on alerts, Prometheus **histograms** and extra counters, and **OpenAPI** at [`api/spectral-edge.openapi.yaml`](api/spectral-edge.openapi.yaml).

**Policy + mesh:** **[`docs/POLICY_MESH_AND_EDGE.md`](docs/POLICY_MESH_AND_EDGE.md)**. **Edge production runbook:** **[`docs/EDGE_PRODUCTION.md`](docs/EDGE_PRODUCTION.md)**.

**Reviewers:** **[`docs/EDGE_THREAT_MODEL.md`](docs/EDGE_THREAT_MODEL.md)**, **[`docs/EDGE_VS_MESH.md`](docs/EDGE_VS_MESH.md)**, **[`docs/EDGE_CAPACITY.md`](docs/EDGE_CAPACITY.md)**.

Full flag list and operations: **[`docs/EDGE.md`](docs/EDGE.md)**.

**Tests:** `go test ./cmd/spectral-edge/...` (userspace only). Includes reverse-proxy integration tests against **`httptest`** upstreams, plus **`BenchmarkEdgeProxyThroughput`**. Coverage includes mux routes, **`testutil`** assertions on Prometheus counters (dedupe, allowlist, global rate limit), custom **`scan-path`**, Bearer auth, and **`/metrics`** exposition. The repository root package **`spectral-mesh`** also has tests that require generated BPF artifacts—run **`make generate`** (or **`make generate-docker`**) before **`go test ./...`** if those files are missing.

## OpenShift

See [`openshift/README.md`](openshift/README.md) and [`openshift/daemonset.yml`](openshift/daemonset.yml) for namespace, ServiceAccount, SCC, DaemonSet (`hostPID`, metrics port, resource requests/limits), and optional policy volume wiring.

## Repository layout

| Path | Role |
|------|------|
| `main.go` | CLI, JSON logging, `/proc` discovery, uprobe attach, ringbuf reader, policy alerts, allowlist/dedupe, graceful shutdown |
| `cmd/spectral-edge/` | HTTP edge inspector: same policy + `policy_alert` logs on request bodies; optional `-upstream` reverse proxy ([`docs/EDGE.md`](docs/EDGE.md)) |
| `bpf_load.go` | BPF load with configurable ring buffer map size |
| `block_bpf.go` | Sync block patterns / `block_enabled` maps from policy |
| `alert_limit.go` | Alert rate limiting |
| `internal/policy/` | v2 rules + legacy patterns, `LoadDocument`, validation, BPF block helpers |
| `internal/policyengine/` | Shared Aho–Corasick engine + hot-reload holder; used by host sensor and `spectral-edge` |
| `internal/allowlist/` | Optional allowlist JSON (`comm_prefixes` for mesh, `user_agent_prefixes` for edge) |
| `internal/dedupe/` | Time-window dedupe for alerts |
| `internal/rollbuf/` | Per-PID rolling buffer, pruning, and match/redact helpers |
| `metrics.go` | Prometheus registration, ringbuf drops, TLS block counter |
| `docs/RUNBOOK.md` | Operations: health, reload, rate limits |
| `docs/MESH_RUNBOOK.md` | Extended mesh ops: kernel/BTF, verifier, DaemonSet upgrades |
| `docs/ENTERPRISE_SELF_HOSTED.md` | Enterprise self-hosted: security, Helm lifecycle, air-gap, HA |
| `docs/INFOSEC_SUMMARY.md` | One-page data-flow summary for procurement / InfoSec |
| `SECURITY.md` | Pointer to full security policy in `docs/SECURITY.md` |
| `docs/DEMO_RUNBOOK.md` | Sales / live demo script (**spectral-edge** + optional Grafana / **spectral-mesh**) |
| `docs/EDGE.md` | Network edge deployment (`spectral-edge`) |
| `docs/POLICY_MESH_AND_EDGE.md` | One policy file for `spectral-mesh` and `spectral-edge` |
| `docs/SAAS_ARCHITECTURE.md` | Managed SaaS target architecture (control plane, tenants, metering) |
| `docs/EDGE_PRODUCTION.md` | Production patterns: auth, trusted proxies, HTTP rate limits |
| `docs/EDGE_THREAT_MODEL.md` | Threat model and trust boundaries (`spectral-edge`) |
| `docs/EDGE_VS_MESH.md` | Comparison: edge vs host sensor |
| `docs/EDGE_CAPACITY.md` | Capacity / load notes and benchmarks |
| `Dockerfile.edge` | Distroless **spectral-edge** image (not `spectral-mesh`) |
| `.github/workflows/release-edge.yml` | Tag **`v*`** → tarballs, checksums, GHCR image |
| `scripts/build_spectral_edge_release.sh` | Local / CI build of release tarballs |
| `scripts/load_edge_smoke.sh` | Load test against edge (**`hey`** or parallel **`curl`**) |
| `docs/PACKAGING.md` | systemd, Helm, install notes |
| `docs/DATA_HANDLING.md` | What appears in logs and metrics (privacy reviews) |
| `CHANGELOG.md` | Release-oriented change notes |
| `docs/SECURITY.md` | Vulnerability reporting, supported versions, SBOM references |
| `.github/workflows/ci.yml` | CI: gofmt, vet, test, `go generate`, mesh + edge builds (amd64 + arm64) |
| `tests/load/` | Benchmarks for append+match and large prune (no eBPF) |
| `tests/fleet/` | Simulations: many PIDs, proc churn, stress prune |
| `bpf/scrubber.c` | BPF: `SSL_write` uprobe, ringbuf event, optional block match + user buffer wipe |
| `bpf/vmlinux.h` | Generated from kernel BTF (`bpftool`) |
| `spectral_{x86,arm64}_bpfel.*` | Generated by `go generate` / bpf2go (do not edit) |
| `policy.example.json`, `allowlist.example.json` | Example policy and allowlist JSON |
| `helm/spectral-mesh/` | Helm chart (DaemonSet, metrics) |
| `helm/spectral-edge/` | Helm chart (**Deployment**, cloud **LoadBalancer** `Service`, optional **metrics** port). AWS: [`DEPLOY_AWS_EKS_API_GATEWAY.md`](docs/DEPLOY_AWS_EKS_API_GATEWAY.md); GCP: [`values-gcp.yaml`](helm/spectral-edge/values-gcp.yaml) + [`DEPLOY_GCP_GKE.md`](docs/DEPLOY_GCP_GKE.md); Azure: [`values-azure.yaml`](helm/spectral-edge/values-azure.yaml) + [`DEPLOY_AZURE_AKS.md`](docs/DEPLOY_AZURE_AKS.md) |
| `deploy/aws/` | **Terraform**: API Gateway HTTP API + **VPC Link** → NLB listener |
| `deploy/gcp/` | **GKE** notes + optional Terraform **Artifact Registry** ([`DEPLOY_GCP_GKE.md`](docs/DEPLOY_GCP_GKE.md)) |
| `deploy/azure/` | **AKS** notes + optional Terraform **ACR** ([`DEPLOY_AZURE_AKS.md`](docs/DEPLOY_AZURE_AKS.md)) |
| `docs/DEPLOY_AWS_EKS_API_GATEWAY.md` | **EKS + API Gateway** install order and networking notes |
| `docs/DEPLOY_GCP_GKE.md` | **GKE + internal load balancer** + Artifact Registry |
| `docs/DEPLOY_AZURE_AKS.md` | **AKS + internal load balancer** + ACR |
| `packaging/systemd/` | Example systemd unit |
| `scripts/simulate_mesh.sh` | Outbound HTTPS simulation for **spectral-mesh** (curl / OpenSSL) |
| `scripts/simulate_edge.sh` | HTTP POST simulation for **spectral-edge** |
| `scripts/simulate_edge_grafana.sh` | Mixed traffic to populate **Grafana** / Prometheus **`spectral_edge_*`** metrics |
| `scripts/flood_https.sh` | HTTPS curl flood without API key (general testing) |
| `scripts/flood_openai.sh` | Optional OpenAI API flood (curl); requires API key |
| `api/spectral-edge.openapi.yaml` | OpenAPI 3 description of core **spectral-edge** HTTP routes |
| `Makefile` | `generate`, `generate-docker`, `build`, `edge`, `edge-docker` (`Dockerfile.edge`), `test`, `ci` |
| `monitoring/` | Docker Compose: Prometheus + Grafana + provisioned **Spectral mesh** / **Spectral edge** dashboards |
| `Dockerfile` | UBI-based **spectral-mesh** image (eBPF; not `spectral-edge`) |
| `.dockerignore` | Smaller **Dockerfile.edge** build context (`.git`, `dist/`) |
| `monitoring/prometheus/spectral-edge-rules.yml` | Example **Prometheus** alert rules for **spectral-edge** |
| `openshift/` | Kubernetes / OpenShift manifests |
| [`tests/README.md`](tests/README.md) | Where tests live and how to run subsets without BPF |

## Testing, CI, and load benchmarks

The daemon needs root/CAP_BPF and a suitable kernel to run; automated tests focus on **userspace logic** that does not load BPF.

**spectral-edge** (`cmd/spectral-edge/`) has dedicated tests (mux, auth, client IP, alerts). **`go test ./...`** at the repo root also compiles **`spectral-mesh`**, which needs **`go generate`** output (`spectral_*_bpfel.*`). If you only work on edge, run **`go test ./cmd/spectral-edge/...`** and **`go test ./internal/...`** without generating BPF.

```bash
# Same checks as CI (gofmt, vet, test, go generate, CGO build)
make ci

# Unit tests (policy, rollbuf, fleet simulations) — verbose lines per test
make test

# Throughput and allocation profiles for matcher + rolling buffer (~few seconds)
make bench

# Include the heavier prune stress test (~15k ghost PIDs)
go test ./tests/fleet/...
```

Plain `go test ./...` only prints package names when everything passes; use **`make test`** (adds `-v`) or **`go test -v ./...`** if you want each test name on screen.

**CI** ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)): on each push/PR to `main` or `master`, **linux/amd64** and **linux/arm64** jobs each install **libbpf**, **clang**, and **llvm**, then run **gofmt**, **go vet**, **go test -short**, **`go generate ./...`** (bpf2go for both architectures), **`CGO_ENABLED=1 go build`** (`spectral-mesh`), and **`CGO_ENABLED=0 go build`** (`spectral-edge`). **Concurrency:** newer runs cancel older ones on the same branch.

**Releases (spectral-edge):** pushing a **`v*`** tag runs **[`.github/workflows/release-edge.yml`](.github/workflows/release-edge.yml)** — static **tarballs** (linux/darwin × amd64/arm64), **checksums**, **`go version -m`** output, GitHub Release assets, and a **GHCR** image `ghcr.io/<owner>/<repo>/spectral-edge:<tag>` (see [`docs/EDGE.md`](docs/EDGE.md)).

**Prometheus + Grafana:** see [`monitoring/README.md`](monitoring/README.md) for Docker Compose (Prometheus on host **`:9091`** scrapes **spectral-mesh** on **`:9090`** and **spectral-edge** on **`:8080`** by default; Grafana on **`:3000`** with provisioned **Spectral mesh** / **Spectral edge** dashboards). Example **edge** alert rules: [`monitoring/prometheus/spectral-edge-rules.yml`](monitoring/prometheus/spectral-edge-rules.yml) (merge into your Prometheus config as needed; not mounted by default in Compose).

Real end-to-end proof still requires running `spectral-mesh` on a host or VM with TLS workload generators; repository tests approximate **fleet-scale PID churn** and **sustained chunk processing** on the Go side only. On **linux/amd64** and **linux/arm64**, `TestSpectralEmbeddedCollectionSpec` verifies the embedded BPF ELF parses (no kernel load).

## HTTPS flood script (no API key)

[`scripts/flood_https.sh`](scripts/flood_https.sh) runs parallel **`curl`** requests to public HTTPS sites (default **GET** `https://example.com`, or **POST** JSON to `https://httpbin.org/post`). **No API key** — useful for general TLS/`SSL_write` load and metrics checks. Optional **`TRIGGER_SAMPLE_POLICY=1`** with **`MODE=post`** puts `Project Ethos` in the JSON body so built-in policy may emit `policy_alert` (smoke test).

```bash
sudo ./spectral-mesh -metrics-addr :9090   # terminal 1
./scripts/flood_https.sh                 # terminal 2 — default GET flood

MODE=post COUNT=30 ./scripts/flood_https.sh
MODE=post TRIGGER_SAMPLE_POLICY=1 COUNT=10 ./scripts/flood_https.sh
```

If **`curl: (60) SSL certificate problem`**: install OS CA data (`sudo dnf install -y ca-certificates` on Fedora/RHEL), or set **`CURL_CA_BUNDLE=/etc/pki/tls/certs/ca-bundle.crt`**, or for lab-only **`CURL_INSECURE=1`** (same as `curl -k`).

## OpenAI flood script (live API)

[`scripts/flood_openai.sh`](scripts/flood_openai.sh) runs many parallel **`curl`** calls to OpenAI’s Chat Completions endpoint (`api.openai.com`), which drives real **`SSL_write`** traffic through OpenSSL (good for exercising the sensor and metrics). **This uses your API key and costs money**; you may hit HTTP 429 if `CONCURRENCY` is too high.

```bash
# Terminal 1 — sensor + metrics
sudo ./spectral-mesh -metrics-addr :9090

# Terminal 2 — flood (default 50 requests, concurrency 5)
export OPENAI_API_KEY=sk-...
./scripts/flood_openai.sh

# Or: put the key in a file (first line only), then:
# OPENAI_API_KEY_FILE="${HOME}/.openai_api_key" ./scripts/flood_openai.sh

# Heavier load
COUNT=200 CONCURRENCY=15 ./scripts/flood_openai.sh
```

Tune `MODEL` and `MAX_TOKENS` (see script header) to balance cost vs. response size.

## Simulation scripts

| Script | Purpose |
|--------|---------|
| [`scripts/simulate_mesh.sh`](scripts/simulate_mesh.sh) | Outbound HTTPS via **`curl`** (OpenSSL) so **`spectral-mesh`** can observe **`SSL_write`** on Linux. Optional `TRIGGER_POLICY_MATCH=1` includes **`Project Ethos`** in the POST body for built-in policy smoke tests. |
| [`scripts/simulate_edge.sh`](scripts/simulate_edge.sh) | HTTP **`POST`s to `spectral-edge`** (same policy / `policy_alert` shape as a TLS-terminated path). Requires **`spectral-edge`** listening (e.g. `make edge && ./spectral-edge -listen 127.0.0.1:8080`). |
| [`scripts/load_edge_smoke.sh`](scripts/load_edge_smoke.sh) | Load against **`spectral-edge`** (defaults to **`/v1/scan`**); uses **`hey`** if installed, else parallel **`curl`** (`xargs -P`, same idea as **`simulate_edge.sh`**). |
| [`scripts/simulate_edge_grafana.sh`](scripts/simulate_edge_grafana.sh) | Proxy + **`/v1/scan`** traffic so **Grafana “Spectral edge”** panels (throughput, alerts, handler latency) move; see script header. |
| [`scripts/build_spectral_edge_release.sh`](scripts/build_spectral_edge_release.sh) | Build static **release tarballs** (same artifacts as **[`release-edge.yml`](.github/workflows/release-edge.yml)**). |
| [`scripts/flood_https.sh`](scripts/flood_https.sh) | Higher-volume HTTPS flood (see [HTTPS flood script](#https-flood-script-no-api-key)). |
| [`scripts/flood_openai.sh`](scripts/flood_openai.sh) | OpenAI API traffic (see [OpenAI flood script](#openai-flood-script-live-api)). |

## Tests layout

Package-level tests live next to code (`internal/*`, `cmd/spectral-edge`, root `*_test.go`). Heavier simulations sit under **`tests/`**. For directory map, BPF vs edge-only commands, and CI parity, see **[`tests/README.md`](tests/README.md)**.

## Enterprise support

A common path to recurring revenue for infrastructure like this is **annual support**: private ticketing, response-time targets, release/support matrices, and security advisory handling—not a different core binary. A fill-in playbook (tiers, scope, operational checklist) lives in [`docs/ENTERPRISE_SUPPORT.md`](docs/ENTERPRISE_SUPPORT.md). It is not legal advice; have counsel review contracts and liability terms before you sell.

## Managed SaaS architecture

For a **managed multi-tenant service**—control plane, tenant isolation, metering, and how `spectral-mesh` / `spectral-edge` map to hosted components—see **[`docs/SAAS_ARCHITECTURE.md`](docs/SAAS_ARCHITECTURE.md)**. It complements the edge/mesh policy doc **[`docs/POLICY_MESH_AND_EDGE.md`](docs/POLICY_MESH_AND_EDGE.md)** and production runbook **[`docs/EDGE_PRODUCTION.md`](docs/EDGE_PRODUCTION.md)**.

## Enterprise self-hosted

For **customer-operated** deployments (security questionnaires, Helm upgrades, air-gapped registries, HA edge, mesh on Kubernetes), see **[`docs/ENTERPRISE_SELF_HOSTED.md`](docs/ENTERPRISE_SELF_HOSTED.md)**, **[`docs/INFOSEC_SUMMARY.md`](docs/INFOSEC_SUMMARY.md)** (one-pager for reviewers), and **[`docs/MESH_RUNBOOK.md`](docs/MESH_RUNBOOK.md)**. Commercial support playbook: **[`docs/ENTERPRISE_SUPPORT.md`](docs/ENTERPRISE_SUPPORT.md)**. Vulnerability reporting and SBOMs: **[`docs/SECURITY.md`](docs/SECURITY.md)** (root **[`SECURITY.md`](SECURITY.md)** points here).

## Roadmap

- Harden blocking semantics (alignment with userspace matches, optional **override-return** / drop paths—high risk)
- **More BPF targets** (e.g. `riscv64`, `ppc64le`) if demand warrants—today **amd64** and **arm64** are generated and CI-tested.
- Optional **`golangci-lint`** or **`staticcheck`** in CI
- Richer integration tests behind a `root`/`CAP_BPF` gate (load BPF in CI only when runners allow it)
- Optional **Grafana** JSON tweaks under [`monitoring/grafana/dashboards/`](monitoring/grafana/dashboards/)

---

Built as a founder-side project for kernel-adjacent security experiments.
