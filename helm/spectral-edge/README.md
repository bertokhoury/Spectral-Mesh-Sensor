# spectral-edge Helm chart

Deploys **`spectral-edge`** as a **Deployment** with a **LoadBalancer** `Service` (cloud-specific annotations via values).

## Chart versioning

| Field | Meaning |
|-------|---------|
| **`Chart.yaml` `version`** | Chart package version — bump when **templates or default values** change incompatibly. |
| **`Chart.yaml` `appVersion`** | Default app version label — informational; **image tag** usually comes from **`values.yaml` `image.tag`**. |

**Upgrade:** `helm upgrade spectral-edge . -n NAMESPACE -f your-values.yaml` — pin **`image.tag`** to a tested release (not `latest` in production).

## Value files

| File | Use |
|------|-----|
| **`values.yaml`** | Defaults (includes AWS-oriented LB annotations). |
| **`values-gcp.yaml`** | Internal load balancer on **GKE**. |
| **`values-azure.yaml`** | Internal load balancer on **AKS**. |
| **`values-enterprise.yaml`** | Example **replicas**, **PDB**, **resources**, **extraArgs**. |

## Enterprise self-hosted

See **[`docs/ENTERPRISE_SELF_HOSTED.md`](../../docs/ENTERPRISE_SELF_HOSTED.md)** and cloud guides under **`docs/DEPLOY_*.md`**.
