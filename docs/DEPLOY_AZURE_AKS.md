# Deploy spectral-edge on Azure Kubernetes Service (AKS)

This guide mirrors the **AWS EKS + internal NLB** pattern: run **`spectral-edge`** in **AKS**, expose it with an **internal Azure load balancer** (private IP in your VNet), and optionally front it with **Azure API Management**, **Application Gateway**, or **Azure Front Door** for public or multi-region APIs.

See also: **[`DEPLOY_AWS_EKS_API_GATEWAY.md`](DEPLOY_AWS_EKS_API_GATEWAY.md)** (AWS), **[`DEPLOY_GCP_GKE.md`](DEPLOY_GCP_GKE.md)** (GCP).

## Architecture

```text
Client (VNet / peer / API layer) → Internal Azure LB → Service → spectral-edge pods
```

- **AKS** creates an **internal** load balancer when the **`Service`** is annotated for internal-only (see **`values-azure.yaml`**).
- **spectral-edge** behavior is unchanged: policy scan on HTTP bodies, **`policy_alert`** logs, optional **`-upstream`**.

## Prerequisites

- **AKS** cluster with permissions to create load balancers in the cluster’s **node resource group**.
- `kubectl`, **`az` CLI**, **Helm** 3.x.
- **Azure Container Registry (ACR)** for images (see [`deploy/azure`](../deploy/azure/) Terraform or create manually).

## 1. Build and push the image

Use **`Dockerfile.edge`** (see [`EDGE.md`](EDGE.md)).

```bash
export AZ_RG="spectral-rg"
export AZ_ACR="spectralacr"   # must be globally unique, alphanumeric
export AZ_LOCATION="eastus"
export IMAGE="${AZ_ACR}.azurecr.io/spectral-edge:v1"

az acr login --name "$AZ_ACR"
docker build -f Dockerfile.edge -t "$IMAGE" .
docker push "$IMAGE"
```

Create ACR if needed (or use Terraform in [`deploy/azure/terraform`](../deploy/azure/terraform/)):

```bash
az acr create --resource-group "$AZ_RG" --name "$AZ_ACR" --sku Basic --location "$AZ_LOCATION"
```

Attach AKS to ACR (one-time) so the cluster can pull:

```bash
az aks update -n YOUR_AKS -g YOUR_AKS_RG --attach-acr "$AZ_ACR"
```

## 2. Install the Helm chart (internal load balancer)

```bash
helm upgrade --install spectral-edge ./helm/spectral-edge \
  --namespace spectral-system --create-namespace \
  -f helm/spectral-edge/values-azure.yaml \
  --set image.repository="${AZ_ACR}.azurecr.io/spectral-edge" \
  --set image.tag=v1 \
  --set metrics.listenPort=9090
```

**`metrics.listenPort=9090`** exposes **`/metrics`** only on the metrics `ClusterIP` Service.

Optional:

```bash
  --set upstream.enabled=true --set upstream.url=https://api.openai.com
```

## 3. Verify the internal load balancer

```bash
kubectl get svc -n spectral-system -o wide
```

**INTERNAL-IP** (or **EXTERNAL-IP** for internal LB in some outputs) should be a **private** address in your VNet. **Network Security Groups** must allow your clients or API Management subnet to reach **TCP** on **`service.port`** (default **8080**).

Optional **static internal IP** (Azure):

```yaml
# In values override or --set service.extraAnnotations
service:
  extraAnnotations:
    service.beta.kubernetes.io/azure-load-balancer-internal: "true"
    service.beta.kubernetes.io/azure-load-balancer-ipv4: "10.4.2.20"
```

(Reserve the IP in the AKS subnet first; exact annotation keys can vary slightly by cloud provider version—confirm in Azure LB docs.)

## 4. Networking and security

- **API Management / App Gateway:** Point the backend to the **internal ILB IP:port** or use **private endpoints** / **VNet integration** per Microsoft’s patterns; set **`-trusted-proxy-cidrs`** to your proxy subnets when **`X-Forwarded-For`** is used ([`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)).
- **Secrets:** Prefer **Azure Key Vault** + CSI driver for **`SPECTRAL_EDGE_API_KEY`** instead of plain Kubernetes secrets in regulated environments.

## 5. spectral-mesh (host sensor) on AKS

The **`spectral-mesh`** DaemonSet requires **privileged** BPF access. Ensure your AKS node pool and **Azure Policy** / admission controls allow **privileged** DaemonSets with **`hostPID`**. Build from the root **`Dockerfile`**, push to ACR, and install [`helm/spectral-mesh`](../helm/spectral-mesh/).

## Limits

- Align **`-max-body`** with API Management / gateway payload limits.
- **Streaming** responses may need specific App Gateway or APIM configuration.

## References

- Helm (Azure values): [`helm/spectral-edge/values-azure.yaml`](../helm/spectral-edge/values-azure.yaml)
- Terraform (ACR stub): [`deploy/azure/terraform`](../deploy/azure/terraform/)
- Operations: [`EDGE.md`](EDGE.md)
