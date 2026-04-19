# spectral-mesh Helm chart

Deploys **`spectral-mesh`** as a **DaemonSet** (host **PID** namespace, **privileged** container for eBPF).

## Chart versioning

| Field | Meaning |
|-------|---------|
| **`Chart.yaml` `version`** | Chart package version — bump when templates or defaults change. |
| **`Chart.yaml` `appVersion`** | Default app version label; **image tag** from **`values.yaml` `image.tag`**. |

**Upgrade:** `helm upgrade spectral-mesh . -n NAMESPACE -f your-values.yaml` — rolling update **per node**; confirm **metrics** and **uprobe** counters after rollout ([`docs/MESH_RUNBOOK.md`](../../docs/MESH_RUNBOOK.md)).

## Compatibility

- **Privileged** **`securityContext`** is required — incompatible with some **Pod Security** baselines and **GKE Autopilot**. Use **Standard** clusters or **OpenShift** with appropriate **SCC** ([`docs/ENTERPRISE_SELF_HOSTED.md`](../../docs/ENTERPRISE_SELF_HOSTED.md), **[`openshift/README.md`](../../openshift/README.md)**).

## Enterprise self-hosted

See **[`docs/ENTERPRISE_SELF_HOSTED.md`](../../docs/ENTERPRISE_SELF_HOSTED.md)** and **[`docs/MESH_RUNBOOK.md`](../../docs/MESH_RUNBOOK.md)**.
