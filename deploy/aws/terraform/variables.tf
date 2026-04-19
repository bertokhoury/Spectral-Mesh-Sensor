variable "aws_region" {
  type        = string
  description = "Region where API Gateway and the VPC link live (same as EKS / NLB)."
}

variable "name_prefix" {
  type        = string
  description = "Prefix for API name and VPC link name."
  default     = "spectral-edge"
}

# VPC Link (v2) — subnets must belong to the VPC where the NLB ENIs / targets live.
variable "vpc_link_subnet_ids" {
  type        = list(string)
  description = "Private subnets for API Gateway VPC Link ENIs (typically same AZs as EKS workers / NLB)."
}

variable "vpc_link_security_group_ids" {
  type        = list(string)
  description = "Security groups for the VPC Link ENIs. Must allow egress to the NLB listener port (e.g. TCP 8080)."
}

# Private integration — NLB listener created by Kubernetes LoadBalancer Service (Helm chart).
variable "nlb_listener_arn" {
  type        = string
  description = "ARN of the NLB listener fronting spectral-edge (from EC2 console or `aws elbv2 describe-listeners`)."
}

variable "payload_format_version" {
  type        = string
  description = "API Gateway HTTP API payload format (1.0 or 2.0)."
  default     = "2.0"
}
