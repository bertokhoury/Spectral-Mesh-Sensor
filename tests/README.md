# Tests layout

Automated tests focus on **userspace logic** that does not load eBPF into the kernel. Running the full **`spectral-mesh`** binary still requires **Linux**, privileges, and a suitable kernel.

## Directories

| Location | Purpose |
|----------|---------|
| [`../internal/policy/`](../internal/policy/) | Unit tests for JSON policy loading and validation |
| [`../internal/rollbuf/`](../internal/rollbuf/) | Unit tests for rolling buffer, prune, redaction |
| [`../internal/allowlist/`](../internal/allowlist/) | Allowlist JSON (`comm_prefixes`, `user_agent_prefixes`) |
| [`../cmd/spectral-edge/`](../cmd/spectral-edge/) | HTTP mux, auth, client IP, scan API, alert logging; [`advanced_test.go`](../cmd/spectral-edge/advanced_test.go) (dedupe, allowlist, rate limits, paths, `/metrics`); [`proxy_integration_test.go`](../cmd/spectral-edge/proxy_integration_test.go) (reverse proxy to **`httptest`** upstream, 413, gzip scan); **`BenchmarkEdgeProxyThroughput`** for scan+proxy throughput (see [`docs/EDGE_CAPACITY.md`](../docs/EDGE_CAPACITY.md)) |
| `load/` | **Benchmarks** — default policy + rolling buffer throughput (no BPF) |
| `fleet/` | **Simulations** — many PIDs, `/proc` churn, large prune stress |

The root Go package (**`spectral-mesh`**) includes tests that parse embedded BPF objects; those objects are produced by **`go generate`** / **`bpf2go`**. If **`spectral_*_bpfel.*`** files are missing, run **`make generate`** (on Linux with clang + libbpf) or **`make generate-docker`** (from macOS or any host with Docker) before **`go test ./...`**.

## Commands

```bash
make test    # echoes the go command, runs tests with -v
make bench   # runs load benchmarks (~3s) with -benchtime=500ms -count=1

# Edge and library tests only (no BPF generation required)
go test ./cmd/spectral-edge/... ./internal/... -short

go test ./... -short
go test ./tests/fleet/...          # include TestLargeFleetPruneStress
go test ./tests/load/... -bench=. -benchmem
```

`go test` is quiet unless you pass **`-v`** or there are failures. The Makefile’s `test` and `bench` targets print a banner line first so you always see that the recipe ran.

## CI parity

**`make ci`** runs gofmt, vet, tests, **`go generate`**, **`CGO_ENABLED=1`** build (**`spectral-mesh`**), and **`CGO_ENABLED=0`** build (**`spectral-edge`**); see root **[`README.md`](../README.md)** and **[`.github/workflows/ci.yml`](../.github/workflows/ci.yml)**. CI runs duplicate jobs on **linux/amd64** and **linux/arm64** with **`libbpf`**, **clang**, and **llvm** installed.

**Tag releases (edge only):** **`v*`** triggers **[`.github/workflows/release-edge.yml`](../.github/workflows/release-edge.yml)** (tarballs + GHCR image); not part of **`make ci`**.
