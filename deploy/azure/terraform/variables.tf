variable "resource_group_name" {
  type        = string
  description = "Existing resource group that will hold the registry."
}

variable "acr_name" {
  type        = string
  description = "Globally unique Azure Container Registry name (alphanumeric only, 5–50 chars)."
}

variable "sku" {
  type        = string
  description = "ACR SKU: Basic, Standard, or Premium."
  default     = "Basic"
}
