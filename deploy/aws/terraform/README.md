# Terraform: API Gateway HTTP API → VPC Link → internal NLB (spectral-edge)

This module creates **only** the API Gateway side: **HTTP API**, **VPC Link v2**, and a **catch-all route** `ANY /{proxy+}` to your **existing** NLB listener (created by the Kubernetes `LoadBalancer` Service from `helm/spectral-edge`).

Prerequisites:

1. **EKS** cluster in a VPC.
2. **Helm** release exposing **spectral-edge** on an **internal NLB** (see `helm/spectral-edge` defaults).
3. **NLB listener ARN** — from AWS Console (EC2 → Load Balancers → *your NLB* → Listeners) or:

   ```bash
   aws elbv2 describe-listeners --load-balancer-arn <NLB_ARN> --query 'Listeners[0].ListenerArn' --output text
   ```

4. **Subnets + security groups** for the VPC Link:
   - Subnets: private subnets in the same VPC (often the same subnets EKS workers use).
   - Security group: allow **egress** to the NLB on the **target port** (e.g. TCP **8080**), and ensure the **NLB’s target group** allows traffic from the VPC Link’s SG or VPC CIDR (your environment may already allow this via the default NLB rules).

## Apply

```bash
cd deploy/aws/terraform
cp terraform.tfvars.example terraform.tfvars
# Edit terraform.tfvars

terraform init
terraform plan
terraform apply
```

## Invoke URL

After apply, use `terraform output api_gateway_invoke_url` and call e.g.:

`POST https://<api-id>.execute-api.<region>.amazonaws.com/v1/chat/completions`

(Custom domain + ACM is optional and not included here.)
