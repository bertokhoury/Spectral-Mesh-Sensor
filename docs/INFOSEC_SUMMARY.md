# Information security summary (one page)

For **procurement and InfoSec reviews**: what this software is, what data leaves the host, and where to read more.

## What Spectral Mesh is

- **`spectral-mesh` (host sensor):** Linux eBPF + userspace policy on **outbound TLS plaintext** from processes using dynamic **OpenSSL `libssl`** (`SSL_write` uprobes). Optional kernel-side buffer actions when blocking is enabled.
- **`spectral-edge` (HTTP edge):** Same policy engine on **HTTP request bodies** after TLS is terminated elsewhere (reverse proxy, ingress, API gateway).

## What leaves the host

| Channel | Content |
|---------|---------|
| **Logs (stdout)** | JSON operational logs; **`policy_alert`** lines with rule metadata, optional **redacted** substring previews; no full raw payload by default. |
| **Metrics** | Prometheus counters/histograms—**aggregates only**, not raw TLS bodies. |
| **Blocking (optional, mesh)** | eBPF may **overwrite bytes** in the target process’s outbound buffer when configured—high privilege; see [`SECURITY.md`](SECURITY.md) and [`DATA_HANDLING.md`](DATA_HANDLING.md). |

**Detail:** [`DATA_HANDLING.md`](DATA_HANDLING.md).

## TLS / library coverage

Inspection targets **OpenSSL `libssl`** as mapped in process memory. **Non-OpenSSL or statically linked TLS** may not be visible—document **limitations** for reviewers ([`README.md`](../README.md), [`EDGE_VS_MESH.md`](EDGE_VS_MESH.md)).

## Vulnerability reporting

**[`docs/SECURITY.md`](SECURITY.md)** — private reporting, supported versions, **SBOM** locations for releases.

## Deployment and legal use

Monitoring TLS plaintext may be restricted by **law, contract, and workplace policy**. Deploy only where authorized. This repository does not provide legal advice—see [`SECURITY.md`](SECURITY.md) scope notes.

## Related

- [`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md) — edge trust boundaries  
- [`ENTERPRISE_SELF_HOSTED.md`](ENTERPRISE_SELF_HOSTED.md) — enterprise self-hosted checklist  
- [`PACKAGING.md`](PACKAGING.md) — privileges and systemd/Kubernetes  
