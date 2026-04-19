# Optional: Docker Artifact Registry for spectral-edge images.
# This does not create GKE, VPC, or firewall rules.

resource "google_artifact_registry_repository" "spectral_edge" {
  location      = var.region
  repository_id = var.repository_id
  description   = "spectral-edge container images (see docs/DEPLOY_GCP_GKE.md)"
  format        = "DOCKER"
}
