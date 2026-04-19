# Terraform: Azure Container Registry (optional)

Creates an **Azure Container Registry** in an **existing** resource group. It does **not** create AKS or networking.

## Usage

```bash
cp terraform.tfvars.example terraform.tfvars
# Set resource_group_name (must exist) and a globally unique acr_name

terraform init
terraform apply
```

Attach AKS to ACR and push images per **[`../../docs/DEPLOY_AZURE_AKS.md`](../../docs/DEPLOY_AZURE_AKS.md)**.
