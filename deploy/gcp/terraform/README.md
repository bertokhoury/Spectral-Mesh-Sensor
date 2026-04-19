# Terraform: GCP Artifact Registry (optional)

Creates a **Docker** repository in **Artifact Registry** for **`spectral-edge`** images. It does **not** create GKE, networking, or IAM beyond what the Google provider needs.

## Usage

```bash
cp terraform.tfvars.example terraform.tfvars
# Edit project_id and region

terraform init
terraform apply
```

Configure Docker and push (see **[`../../docs/DEPLOY_GCP_GKE.md`](../../docs/DEPLOY_GCP_GKE.md)**):

```bash
gcloud auth configure-docker REGION-docker.pkg.dev
```

Then install Helm on GKE using **`values-gcp.yaml`**.
