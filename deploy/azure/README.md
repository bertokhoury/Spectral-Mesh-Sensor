# Azure deployment (AKS)

- **Helm:** [`../../helm/spectral-edge`](../../helm/spectral-edge/) — use **[`values-azure.yaml`](../../helm/spectral-edge/values-azure.yaml)** for an **internal** load balancer on AKS.
- **Terraform:** [`terraform/`](terraform/) — optional **Azure Container Registry** (this repo does **not** create AKS or VNets).
- **Guide:** [`../../docs/DEPLOY_AZURE_AKS.md`](../../docs/DEPLOY_AZURE_AKS.md)

Bring your own AKS cluster, NSGs, and optional API Management / Application Gateway integration.
