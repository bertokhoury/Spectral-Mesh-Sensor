# Operations runbook

**Enterprise / mesh-focused topics** (kernel upgrades, verifier, DaemonSet upgrades): **[`MESH_RUNBOOK.md`](MESH_RUNBOOK.md)**.

## Quick checks

| Symptom | What to check |
|---------|----------------|
| No `uprobe_attached` logs | Host `/proc` visible? `HOST_PROC` correct? Processes use dynamic `libssl.so`? See [No uprobes after startup](#no-uprobes-after-startup). |
| No `policy_alert` but traffic exists | Policy patterns match plaintext? Try HTTP/1.1 for larger TLS records. OpenSSL in use (not static BoringSSL)? |
| High `spectral_mesh_ringbuf_reserve_drops_total` | See [High ringbuf drops](#high-ringbuf-drops). |
| High `spectral_mesh_uprobe_attach_open_errors_total` | Container path vs host path for `libssl`; permissions on `/proc/PID/root`. |
| `policy_reload_failed` / `policy_reload_build_failed` | See [Policy reload failures](#policy-reload-failures). |
| Memory growth | Rolling buffers prune exited PIDs every ~10s; confirm `roll_prune_failed` is not spamming (bad `HOST_PROC`). |

## No uprobes after startup

1. Confirm **`discover_start`** appears in logs with the expected `proc_root` (default `/proc`, or `HOST_PROC`).
2. On **Kubernetes/containers**, the process must see the **host** PID namespace and **`/proc`** for real workloads (often `hostPID: true` and host mounts). A default bridge container usually cannot see host PIDs.
3. Ensure target processes map **`libssl.so`** (check `/proc/<pid>/maps`). Statically linked TLS (e.g. some BoringSSL builds) will not show `libssl.so`.
4. Turn **`LOG_LEVEL=debug`** and look for `uprobe_open_failed` / `uprobe_attach_failed` with paths—often **wrong path** inside container vs host `root` prefix.
5. **`spectral_mesh_uprobe_attach_success_total`** stuck at 0 while errors increase → path or permission issue, not policy.

## High ringbuf drops

1. **`spectral_mesh_ringbuf_reserve_drops_total`** rising means the kernel could not reserve space in the BPF ring buffer (backpressure).
2. Increase **`-ringbuf-bytes`** (power of two, page-aligned; default 16 MiB when `0`).
3. Reduce producer rate or shard work across nodes if possible.
4. Correlate with **`spectral_mesh_ringbuf_events_total`**—if events are high and drops grow, sizing is the likely fix.

## Policy reload failures

Reload applies only when **`-policy`** points at a **file** (not built-in defaults).

1. **`policy_reload_failed`** — JSON invalid, file missing, or validation error (duplicate rule IDs, bad severity, block pattern too long, etc.). Fix the file; the process keeps the **previous** policy.
2. **`policy_reload_bpf_block_sync_failed`** — policy parsed but updating BPF block maps failed; previous policy remains for matching; check **`bpf_load_failed`**-class issues (permissions, verifier).
3. Send **`kill -HUP $(pidof spectral-mesh)`** after fixing the file.

## Health and version endpoints

If `-metrics-addr` is set:

- **`GET /healthz`** — process is up (liveness).
- **`GET /readyz`** — sensor loop has started (readiness).
- **`GET /metrics`** — Prometheus metrics.
- **`GET /version`** — JSON: `version`, `git_commit`, `build_time` (set when built with `make` / Makefile `LDFLAGS`).

CLI: **`./spectral-mesh -version`** prints the same identifiers to stdout.

## Policy reload

With `-policy /path/to/file.json`, send **SIGHUP** to reload policy (rules/patterns) and, when `-enable-bpf-blocking` is set, re-sync kernel block maps without restarting:

```bash
kill -HUP "$(pidof spectral-mesh)"
```

Reload is ignored if `-policy` was not set (built-in defaults only).

## Rate limits

- `-alert-max-per-window` — cap alerts per `-alert-window` globally.
- `-alert-max-per-pid-per-window` — per-PID cap.
- `0` = unlimited.

Use `-log-redacted-preview=false` to log `comm` and `pid` only (no redacted body field). See [`docs/DATA_HANDLING.md`](DATA_HANDLING.md) for what appears in logs and metrics.

## Graceful shutdown

SIGINT/SIGTERM closes the ring buffer reader, shuts down the metrics HTTP server (if enabled), then exits.
