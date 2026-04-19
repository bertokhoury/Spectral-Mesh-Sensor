output "artifact_registry_repository" {
  description = "Docker image path prefix (repository id = image name before tag)."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.spectral_edge.repository_id}"
}

output "docker_push_example" {
  description = "Example image reference after docker build / push."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.spectral_edge.repository_id}/spectral-edge:v1"
}
