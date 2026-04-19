# Optional: Azure Container Registry for spectral-edge images.
# This does not create AKS, VNets, or NSGs.

data "azurerm_resource_group" "main" {
  name = var.resource_group_name
}

resource "azurerm_container_registry" "spectral_edge" {
  name                = var.acr_name
  resource_group_name = data.azurerm_resource_group.main.name
  location            = data.azurerm_resource_group.main.location
  sku                 = var.sku
  admin_enabled       = false
}
