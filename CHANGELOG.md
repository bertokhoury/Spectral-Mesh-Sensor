# Changelog

## Unreleased

- **Enterprise self-hosted:** [`docs/ENTERPRISE_SELF_HOSTED.md`](docs/ENTERPRISE_SELF_HOSTED.md), [`docs/INFOSEC_SUMMARY.md`](docs/INFOSEC_SUMMARY.md), [`docs/MESH_RUNBOOK.md`](docs/MESH_RUNBOOK.md); Helm **[`README.md`](helm/spectral-mesh/README.md)** / **[`README.md`](helm/spectral-edge/README.md)** and **[`values-enterprise.yaml`](helm/spectral-edge/values-enterprise.yaml)**; root **[`SECURITY.md`](SECURITY.md)**; **`spectral-edge` GitHub Releases** ship a **CycloneDX** Go dependency SBOM (`spectral-edge-<tag>-sbom.cdx.json`). Chart **`version`** / **`appVersion`** bumped to **0.2.0**; **`spectral-edge`** default **PodDisruptionBudget** enabled.
- **Network edge:** `cmd/spectral-edge` — HTTP server that scans request bodies with the same policy as the host sensor; **`POST /v1/scan`**, optional **`-upstream`** reverse proxy, **`policy_alert`** with **`sensor_kind: edge`**. Shared **`internal/policyengine`** (refactor from in-tree policy state). See **`docs/EDGE.md`**. **`make edge`** / CI builds with **`CGO_ENABLED=0`**.
- Build metadata: **`-version`**, **`GET /version`**, **`sensor_active`** fields (`version`, `git_commit`, `build_time` via Makefile `LDFLAGS`).
- Metrics: **`spectral_mesh_policy_block_match_observe_only_total`**, **`spectral_mesh_bpf_blocking_enabled`**, **`spectral_mesh_policy_block_rules_configured`**; richer **`policy_alert`** fields (`bpf_blocking_enabled`, `kernel_wipe_eligible`, `kernel_wipe_applied`).
- Docs: expanded **`docs/RUNBOOK.md`**, **`docs/DATA_HANDLING.md`**, packaging/PSA/ServiceMonitor notes; **`internal/allowlist`** tests; Helm **ServiceMonitor** (optional).
- **Multi-arch BPF**: `go generate` emits **amd64** and **arm64** bpf2go objects; **`bpf/user_pt_regs_arm64.h`** completes **`struct user_pt_regs`** for arm64 cross-compiles; CI **linux/arm64** runs **gofmt**, **vet**, **test**, **`go generate`**, and **CGO build** (parity with amd64). Linux test **`TestSpectralEmbeddedCollectionSpec`** checks embedded BPF ELF parses without loading into the kernel.
- **`monitoring/`**: Docker Compose (**Prometheus** on host port **9091**, **Grafana** on **3000**) scraping spectral-mesh on **:9090**; provisioned **Spectral mesh** and **Spectral edge** Grafana dashboard JSON.

- Policy v2 with `rules` (`id`, `pattern`, `severity`, `action`: `observe` | `block`). Legacy `patterns` JSON remains supported.
- Optional BPF blocking: sync block rules into the scrubber and increment `spectral_mesh_tls_blocked_writes_kernel_total` when the kernel wipes a write buffer.
- Allowlist by process `comm` prefix; alert deduplication window (`-alert-dedupe-window`); richer `policy_alert` logs (`schema_version`, `rule_id`, `matched_rule_ids`, `severity`, `action`, optional `payload_sha256`).
- Helm chart (`helm/spectral-mesh/`), example systemd unit (`packaging/systemd/spectral-mesh.service`), and packaging notes (`docs/PACKAGING.md`).
