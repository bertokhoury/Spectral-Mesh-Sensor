# spectral-mesh: extended operations runbook

This document augments **[`RUNBOOK.md`](RUNBOOK.md)** with topics enterprise operators ask about: **kernel/BTF**, **BPF verifier**, **upgrades**, and **Kubernetes** constraints.

## Kernel, BTF, and builds

- **BTF** (`/sys/kernel/btf/vmlinux`) is required for typical **CO-RE**-style builds. Regenerate **`bpf/vmlinux.h`** when the kernel changes (`bpftool btf dump ...` — see [`README.md`](../README.md)).  
- **Kernel upgrades:** After a worker OS upgrade, **reload** or **redeploy** the sensor and watch **`bpf_load_failed`** / **`verifier`** messages in logs.  
- **Instruction limits:** Complex block rules can fail **verifier** load; reduce **block** pattern count/size per [`PACKAGING.md`](PACKAGING.md).

## BPF load and verifier failures

| Symptom | Actions |
|---------|---------|
| **`bpf_load_failed`** / verifier log | Reduce **`-enable-bpf-blocking`** complexity; shorten block patterns; confirm **clang/llvm** match CI. |
| **Load works on A kernel, fails on B** | Verifier limits differ; treat **kernel matrix** as a support dimension ([`ENTERPRISE_SUPPORT.md`](ENTERPRISE_SUPPORT.md)). |

## Ring buffer and backpressure

Covered in [`RUNBOOK.md`](RUNBOOK.md) — enterprise summary:

- **`spectral_mesh_ringbuf_reserve_drops_total`** increasing → increase **`-ringbuf-bytes`**, scale out workloads, or reduce event rate.  
- Correlate with **CPU** on the node and **Prometheus** scrape interval (avoid over-aggressive alerts during incidents).

## Uprobe attach failures

- **`spectral_mesh_uprobe_attach_open_errors_total`** — wrong **chroot** paths in containers, **missing libssl** on mapped path, or **permission** denied reading **`/proc`**.  
- Ensure **DaemonSet** uses **`hostPID: true`** and sees **host `/proc`** for targets ([`RUNBOOK.md`](RUNBOOK.md)).

## Upgrades (DaemonSet)

1. **Pin** image by **digest** or immutable tag in production.  
2. **`kubectl rollout status daemonset/... -n NAMESPACE`**  
3. Post-upgrade: **`spectral_mesh_uprobe_hooks_ok`** / attach counters nonzero; **`policy_alert`** test with [`scripts/simulate_mesh.sh`](../scripts/simulate_mesh.sh) if allowed.  
4. **Policy file:** if mounted from **ConfigMap**, bump resource version and rely on **SIGHUP** or **pod restart** per your process.

## Policy reload and BPF sync

- **SIGHUP** reloads userspace policy and re-syncs **block** maps when **`-enable-bpf-blocking`** is on.  
- If **`policy_reload_bpf_block_sync_failed`** appears, the process may retain **previous** block maps—treat as **incident**-level until resolved ([`RUNBOOK.md`](RUNBOOK.md)).

## Kubernetes and OpenShift

- **Privileged** DaemonSet — not compatible with every **Pod Security** baseline; see **[`ENTERPRISE_SELF_HOSTED.md`](ENTERPRISE_SELF_HOSTED.md)**.  
- **OpenShift:** See **[`openshift/README.md`](../openshift/README.md)** for SCC and namespace layout.

## Legal / workforce monitoring

Deploy only where **authorized**. This runbook does not cover **HR/legal** approval—see [`INFOSEC_SUMMARY.md`](INFOSEC_SUMMARY.md).
