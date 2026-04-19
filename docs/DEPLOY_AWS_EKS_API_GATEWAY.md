# Deploy spectral-edge on AWS EKS + Amazon API Gateway (VPC Link)

**Other clouds:** **[`DEPLOY_GCP_GKE.md`](DEPLOY_GCP_GKE.md)** (GKE), **[`DEPLOY_AZURE_AKS.md`](DEPLOY_AZURE_AKS.md)** (AKS).

This guide wires the **VPC-managed** pattern: **`spectral-edge` runs in the customer EKS cluster**; **Amazon API Gateway (HTTP API)** is the front door; a **VPC Link** connects API Gateway to an **internal NLB** that targets the Helm deployment.

## Architecture

```text
Client → API Gateway (HTTP API) → VPC Link v2 → internal NLB → Service → spectral-edge pods
```

- **API Gateway**: throttling, API keys, JWT/IAM authorizers, WAF (optional).
- **spectral-edge**: policy scan on HTTP bodies, `policy_alert` logs, optional `-upstream` to the LLM provider.

## Prerequisites

- EKS cluster and `kubectl` configured.
- IAM to create load balancers (AWS Load Balancer Controller or in-tree cloud provider — EKS default works for `Service` type `LoadBalancer`).
- Terraform ≥ 1.5 (for `deploy/aws/terraform`) or use the console to mirror the same resources.

## 1. Build or pull the image

Use **`Dockerfile.edge`** (see [`EDGE.md`](EDGE.md)). Push to **ECR** in the account (recommended):

```bash
aws ecr create-repository --repository-name spectral-edge --region "$AWS_REGION"  # once
docker build -f Dockerfile.edge -t "$ACCOUNT.dkr.ecr.$AWS_REGION.amazonaws.com/spectral-edge:v1" .
docker push "$ACCOUNT.dkr.ecr.$AWS_REGION.amazonaws.com/spectral-edge:v1"
```

## 2. Install the Helm chart

From the repo root:

```bash
helm upgrade --install spectral-edge ./helm/spectral-edge \
  --namespace spectral-system --create-namespace \
  --set image.repository="$ACCOUNT.dkr.ecr.$AWS_REGION.amazonaws.com/spectral-edge" \
  --set image.tag=v1 \
  --set metrics.listenPort=9090
```

Setting **`metrics.listenPort=9090`** moves **`/metrics`** off the main listener so API Gateway traffic only hits the app port (**8080**). Prometheus scrapes the **`spectral-edge-metrics`** `ClusterIP` Service.

Optional: **`--set upstream.enabled=true --set upstream.url=https://api.openai.com`** (or your provider) to reverse-proxy after scanning.

## 3. Get the NLB listener ARN

After the `LoadBalancer` Service gets an **internal** hostname:

```bash
kubectl get svc -n spectral-system spectral-edge-spectral-edge -o wide
```

In **EC2 → Load Balancers**, open the **network** load balancer, open **Listeners**, copy the **Listener ARN** for **TCP :8080** (or the port you set in `service.port`).

CLI:

```bash
NLB_ARN=$(aws elbv2 describe-load-balancers --query "LoadBalancers[?contains(LoadBalancerName, 'k8s-spectral')].LoadBalancerArn" --output text | head -1)
aws elbv2 describe-listeners --load-balancer-arn "$NLB_ARN" --query 'Listeners[0].ListenerArn' --output text
```

(Exact filter varies; use the console if unsure.)

## 4. Network for the VPC Link

API Gateway creates ENIs in **subnets** you pass to the VPC Link. Those ENIs must be able to reach the **NLB targets** (same VPC routing is usually enough).

Create or reuse a **security group** that:

- Allows **outbound** TCP to the NLB listener port (e.g. **8080**) toward the NLB / worker security groups.
- Is attached to the **VPC Link** (Terraform variable `vpc_link_security_group_ids`).

If health checks fail, verify **node security groups** allow traffic from the VPC Link SG on the **target port**.

## 5. Apply Terraform (API Gateway + VPC Link)

```bash
cd deploy/aws/terraform
cp terraform.tfvars.example terraform.tfvars
# Set region, subnets, SGs, nlb_listener_arn

terraform init && terraform apply
```

Outputs include **`api_gateway_invoke_url`**. Example request:

```bash
API=$(terraform output -raw api_gateway_invoke_url)
curl -sS -o /dev/null -w "%{http_code}\n" -X POST "$API/v1/chat/completions" \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"Project Ethos demo"}]}'
```

You should see **`policy_alert`** JSON on **spectral-edge** pod logs (`kubectl logs -n spectral-system -l app.kubernetes.io/name=spectral-edge`).

## 6. Custom domain (optional)

Attach **API Gateway custom domain name** + **ACM** certificate in the same region as the API; CNAME to the API Gateway domain. Not included in the Terraform snippet here.

## Limits

- **API Gateway HTTP API** payload limit (~10 MB) and **`spectral-edge`** **`-max-body`** should be aligned for your LLM payloads.
- **Streaming / SSE** may need different fronting (validate for your provider).

## References

- Helm chart: [`helm/spectral-edge`](../helm/spectral-edge/)
- Terraform: [`deploy/aws/terraform`](../deploy/aws/terraform/)
- Operations: [`EDGE.md`](EDGE.md)
