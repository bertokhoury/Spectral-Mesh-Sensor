# Packaging

## Binary

Build from the repository root (`make` or `CGO_ENABLED=1 go build -o spectral-mesh .`). Install the binary to a path such as `/usr/local/bin/spectral-mesh`.

## Policy and allowlist

- Policy JSON: see `policy.example.json` (v2 `rules` or legacy `patterns`).
- Optional allowlist: `allowlist.example.json`; pass `-allowlist /path/to/file.json`.

## systemd

Example unit: `packaging/systemd/spectral-mesh.service`. Adjust `ExecStart`, paths, and capabilities.

**Capabilities (typical):** loading BPF and attaching uprobes usually requires **root** or a tuned set such as **`CAP_SYS_ADMIN`**, **`CAP_BPF`**, **`CAP_PERFMON`** (exact set varies by kernel and distribution). The example unit uses **`AmbientCapabilities`** for a subset—on **Fedora** / **RHEL**, `CapabilityBoundingSet` + `AmbientCapabilities` behave as documented in `systemd.exec(5)`. On **Ubuntu**, verify **`AmbientCapabilities`** is supported for your systemd version; if in doubt, run as **root** first, then tighten.

Reload policy without restarting: `kill -HUP` to the main process when `-policy` points at a file.

## Kubernetes / Helm

Chart: `helm/spectral-mesh/`. Typical usage:

1. Build and push a container image that contains `spectral-mesh` and required libraries.
2. Create a `ConfigMap` with key `policy.json` (or adjust `policy.subPath` in values).
3. Install: `helm install spectral-mesh ./helm/spectral-mesh -f values.local.yaml`

The DaemonSet uses `hostPID: true` and a privileged container so the agent can attach uprobes to host processes and read `/proc` from the node. Tune `tolerations` and `affinity` for your cluster.

**Pod Security / PSA:** this workload needs **privileged** (or equivalent) access to the host PID namespace and BPF; it will not fit **restricted** Pod Security Standards as-is. Use a **privileged**-friendly namespace or policy exceptions where your platform requires them.

**Prometheus Operator:** set **`serviceMonitor.enabled: true`** in chart values after installing the **ServiceMonitor** CRD; the chart wires port `metrics` and path `/metrics`.

**Local stack:** [`monitoring/README.md`](../monitoring/README.md) describes Docker Compose Prometheus + Grafana and a prebuilt dashboard for development.

## Safety

Kernel-side blocking (`-enable-bpf-blocking`) can wipe outbound TLS plaintext when a block rule matches. Keep it off unless you explicitly accept that behavior.
