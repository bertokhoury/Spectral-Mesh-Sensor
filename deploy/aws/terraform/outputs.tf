output "api_gateway_invoke_url" {
  description = "Base URL for the HTTP API (add path, e.g. /v1/chat/completions)."
  value       = aws_apigatewayv2_api.edge.api_endpoint
}

output "api_gateway_id" {
  value = aws_apigatewayv2_api.edge.id
}

output "vpc_link_id" {
  value = aws_apigatewayv2_vpc_link.edge.id
}
