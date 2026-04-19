# GCP deployment (GKE)

- **Helm:** [`../../helm/spectral-edge`](../../helm/spectral-edge/) — use **[`values-gcp.yaml`](../../helm/spectral-edge/values-gcp.yaml)** for an **internal** load balancer on GKE.
- **Terraform:** [`terraform/`](terraform/) — optional **Artifact Registry** Docker repository (this repo does **not** create GKE or VPC).
- **Guide:** [`../../docs/DEPLOY_GCP_GKE.md`](../../docs/DEPLOY_GCP_GKE.md)

Bring your own GKE cluster, firewall rules, and (if needed) Apigee / Cloud Armor / external HTTPS load balancer in front of the internal endpoint.
