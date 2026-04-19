output "login_server" {
  description = "ACR login server hostname."
  value       = azurerm_container_registry.spectral_edge.login_server
}

output "docker_push_example" {
  description = "Example image reference after docker build."
  value       = "${azurerm_container_registry.spectral_edge.login_server}/spectral-edge:v1"
}
