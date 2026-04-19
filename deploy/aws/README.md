# AWS deployment (EKS + API Gateway)

- **Helm (EKS):** [`helm/spectral-edge`](../../helm/spectral-edge/) — Deployment, internal **NLB** `Service`, optional split **metrics** port, HPA/PDB.
- **Terraform (API Gateway):** [`terraform/`](terraform/) — **HTTP API**, **VPC Link v2**, private integration to the **NLB listener** created by Helm.
- **End-to-end guide:** [`docs/DEPLOY_AWS_EKS_API_GATEWAY.md`](../../docs/DEPLOY_AWS_EKS_API_GATEWAY.md)

This repo does **not** create the EKS cluster or VPC; bring your own networking and wire subnets/security groups to match your standards.
