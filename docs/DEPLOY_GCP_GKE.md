# Deploy spectral-edge on Google Kubernetes Engine (GKE)

This guide mirrors the **AWS EKS + internal NLB** pattern: run **`spectral-edge`** in **GKE**, expose it with an **internal TCP/UDP load balancer** (private IP in your VPC), and place **API management / WAF** in front if you need a public URL (Apigee, Cloud Armor + external LB, or private clients only).

See also: **[`DEPLOY_AWS_EKS_API_GATEWAY.md`](DEPLOY_AWS_EKS_API_GATEWAY.md)** (AWS), **[`DEPLOY_AZURE_AKS.md`](DEPLOY_AZURE_AKS.md)** (Azure).

## Architecture

```text
Client (VPC / hybrid / API layer) → Internal passthrough LB → Service → spectral-edge pods
```

- **GKE** creates an **internal** `LoadBalancer` `Service` when you set the annotations in **`values-gcp.yaml`** (see below).
- **spectral-edge** scans HTTP bodies, emits **`policy_alert`** logs, optional **`-upstream`** to your LLM provider.

Google Cloud does **not** offer a drop-in equivalent to **AWS API Gateway + VPC Link** on the same primitives; for a managed API front, common options are **Apigee**, **Cloud Endpoints**, or an **external HTTPS load balancer** with **Cloud Armor** pointing at a **NEG** or internal endpoint—those are out of scope for this repo’s Helm chart, but the **internal LB** pattern matches how you front **`spectral-edge`** privately inside the VPC.

## Prerequisites

- **GKE Standard** cluster (not **Autopilot**) if you later run **`spectral-mesh`** with **privileged** BPF; Autopilot restricts privileged pods.
- `kubectl` and `gcloud` configured; **`helm`** 3.x.
- **Artifact Registry** repository for images (see [`deploy/gcp`](../deploy/gcp/) Terraform or create manually).

## 1. Build and push the image

Use **`Dockerfile.edge`** (see [`EDGE.md`](EDGE.md)).

```bash
export GCP_PROJECT="your-project-id"
export GCP_REGION="us-central1"
export REPO="spectral-edge"
export IMAGE="${GCP_REGION}-docker.pkg.dev/${GCP_PROJECT}/${REPO}/spectral-edge:v1"

gcloud auth configure-docker "${GCP_REGION}-docker.pkg.dev"
docker build -f Dockerfile.edge -t "$IMAGE" .
docker push "$IMAGE"
```

Create the Artifact Registry repo once (or use Terraform in [`deploy/gcp/terraform`](../deploy/gcp/terraform/)):

```bash
gcloud artifacts repositories create "$REPO" \
  --repository-format=docker --location="$GCP_REGION" --project="$GCP_PROJECT"
```

## 2. Install the Helm chart (internal load balancer)

From the repo root, use the GCP-specific values file so the `Service` requests an **internal** load balancer (not AWS NLB annotations):

```bash
helm upgrade --install spectral-edge ./helm/spectral-edge \
  --namespace spectral-system --create-namespace \
  -f helm/spectral-edge/values-gcp.yaml \
  --set image.repository="${GCP_REGION}-docker.pkg.dev/${GCP_PROJECT}/${REPO}/spectral-edge" \
  --set image.tag=v1 \
  --set metrics.listenPort=9090
```

**`metrics.listenPort=9090`** keeps **`/metrics`** on a separate `ClusterIP` Service (recommended), same idea as the AWS doc.

Optional upstream:

```bash
  --set upstream.enabled=true --set upstream.url=https://api.openai.com
```

## 3. Verify the internal load balancer

```bash
kubectl get svc -n spectral-system -o wide
```

The **EXTERNAL-IP** column for an internal LB shows a **private** RFC1918 address reachable from peered VPCs or hybrid connectivity. Firewall rules must allow clients (or your API proxy) to reach **TCP `service.port`** (default **8080**) on that IP.

## 4. Networking and security

- **Firewall:** Allow sources that must call **`spectral-edge`** (GKE nodes, proxy subnets, Apigee connectors, etc.) to **:8080** on the ILB IP (or use **tags** / **VPC firewall rules** as per your org).
- **Trusted proxy CIDRs:** If traffic passes through Google’s HTTP(S) load balancers or reverse proxies, set **`-trusted-proxy-cidrs`** via **`extraArgs`** in Helm so **`client_ip`** in **`policy_alert`** is trustworthy (see [`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md)).
- **API key:** Prefer your API gateway / Apigee for auth; use **`apiKey.enabled`** on the chart for defense in depth.

## 5. spectral-mesh (host sensor) on GKE

The **`spectral-mesh`** chart ([`helm/spectral-mesh`](../helm/spectral-mesh/)) runs a **privileged** DaemonSet (`hostPID`, BPF). **GKE Autopilot** does not allow this; use **Standard** clusters and confirm **Pod Security** / **PSP** policies permit privileged DaemonSets. Build the **eBPF** image from the root **`Dockerfile`**, push to Artifact Registry, and install with the same image pull secret pattern as **`spectral-edge`**.

## Limits

- Align **request body** limits with your front proxy (**`-max-body`** on **`spectral-edge`**).
- **Streaming / SSE** may need a different ingress design—validate for your LLM provider.

## References

- Helm (GCP values): [`helm/spectral-edge/values-gcp.yaml`](../helm/spectral-edge/values-gcp.yaml)
- Terraform (Artifact Registry stub): [`deploy/gcp/terraform`](../deploy/gcp/terraform/)
- Operations: [`EDGE.md`](EDGE.md)
