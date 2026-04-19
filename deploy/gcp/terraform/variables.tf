variable "project_id" {
  type        = string
  description = "GCP project ID for Artifact Registry."
}

variable "region" {
  type        = string
  description = "Region for the Artifact Registry repository (e.g. us-central1)."
}

variable "repository_id" {
  type        = string
  description = "Artifact Registry repository id (Docker)."
  default     = "spectral-edge"
}
