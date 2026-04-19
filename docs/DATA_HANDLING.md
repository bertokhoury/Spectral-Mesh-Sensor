# Data handling

**One-page summary for reviewers:** [`INFOSEC_SUMMARY.md`](INFOSEC_SUMMARY.md).

This note summarizes **what leaves the host process** when you run Spectral Mesh, for security and privacy reviews.

## Logs (stdout, JSON)

- **Operational events:** discovery, uprobe attach, policy reload, shutdown, errors.
- **`policy_alert`:** metadata (`rule_id`, `severity`, `action`, `comm`, `pid`, `schema_version`, BPF blocking flags). Optionally **`redacted_preview`** (masked plaintext) and **`payload_sha256`** of the rolling buffer when enabled.
- **Version:** startup log includes **`version`**, **`git_commit`**, **`build_time`** when built with the Makefile (see `-version` / `GET /version`).

Alerts can contain sensitive substrings in **`redacted_preview`**; use **`-log-redacted-preview=false`** and avoid **`-log-payload-sha256`** in strict environments.

## Metrics (Prometheus)

Counters and gauges are **numeric aggregates** (counts, rates): no raw TLS payload in metrics. Examples: ringbuf events, alert counts, uprobe attach outcomes, kernel-side block/wipe totals when blocking is enabled.

## Kernel / BPF

- With **`-enable-bpf-blocking`**, matching **`action: block`** rules can cause the eBPF program to **overwrite outbound user buffer bytes** in the target process (see `docs/PACKAGING.md` and `README.md`).
- Without blocking, the kernel path does not wipe; userspace still evaluates policy for logging.

## Files read

- **`-policy`** JSON (optional), **`-allowlist`** JSON (optional). Paths are local to the process; container deployments should mount ConfigMaps or secrets read-only.
