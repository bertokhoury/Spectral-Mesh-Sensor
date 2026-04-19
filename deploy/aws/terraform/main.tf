# HTTP API + VPC Link v2 + private integration to an existing internal NLB listener (spectral-edge Helm Service).
# Apply after: EKS + Helm install; copy NLB listener ARN from AWS console or CLI.

resource "aws_apigatewayv2_api" "edge" {
  name          = "${var.name_prefix}-http"
  protocol_type = "HTTP"
}

resource "aws_apigatewayv2_vpc_link" "edge" {
  name               = "${var.name_prefix}-vpc-link"
  security_group_ids = var.vpc_link_security_group_ids
  subnet_ids         = var.vpc_link_subnet_ids
}

resource "aws_apigatewayv2_integration" "nlb" {
  api_id = aws_apigatewayv2_api.edge.id

  integration_type       = "HTTP_PROXY"
  integration_method     = "ANY"
  integration_uri        = var.nlb_listener_arn
  connection_type        = "VPC_LINK"
  connection_id          = aws_apigatewayv2_vpc_link.edge.id
  payload_format_version = var.payload_format_version
}

resource "aws_apigatewayv2_route" "proxy" {
  api_id    = aws_apigatewayv2_api.edge.id
  route_key = "ANY /{proxy+}"
  target    = "integrations/${aws_apigatewayv2_integration.nlb.id}"
}

resource "aws_apigatewayv2_stage" "default" {
  api_id      = aws_apigatewayv2_api.edge.id
  name        = "$default"
  auto_deploy = true
}
