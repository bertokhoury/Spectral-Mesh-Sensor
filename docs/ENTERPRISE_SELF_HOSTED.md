# Enterprise self-hosted deployment

This guide summarizes what **enterprise teams** typically need when running **`spectral-mesh`** and **`spectral-edge`** in **their own** environments (VPC, data center, regulated industries)—beyond the default open-source README.

It complements **[`ENTERPRISE_SUPPORT.md`](ENTERPRISE_SUPPORT.md)** (commercial playbook), **[`SECURITY.md`](SECURITY.md)** (reporting, SBOMs), **[`INFOSEC_SUMMARY.md`](INFOSEC_SUMMARY.md)** (one-pager for reviewers), and cloud-specific guides ([`DEPLOY_AWS_EKS_API_GATEWAY.md`](DEPLOY_AWS_EKS_API_GATEWAY.md), [`DEPLOY_GCP_GKE.md`](DEPLOY_GCP_GKE.md), [`DEPLOY_AZURE_AKS.md`](DEPLOY_AZURE_AKS.md)).

## 1. Security and procurement

| Need | Where to look |
|------|----------------|
| **Vulnerability reporting** | [`SECURITY.md`](SECURITY.md) — private GitHub reporting + email placeholder to replace |
| **SBOM / supply chain** | CycloneDX JSON on **GitHub Releases** (`spectral-edge`); local generation in [`SECURITY.md`](SECURITY.md) |
| **Integrity** | **`checksums.txt`** on releases; optional **cosign** / **GPG** (your keys, your CI secrets) |
| **Supported versions** | Latest tag + `main`; backports only if support contract says so |
| **Data in logs/metrics** | [`DATA_HANDLING.md`](DATA_HANDLING.md), [`INFOSEC_SUMMARY.md`](INFOSEC_SUMMARY.md) |

**Replace** `security@example.com` in [`SECURITY.md`](SECURITY.md) before customer-facing GTM.

## 2. Packaging and lifecycle

### Helm charts

- Charts live under **`helm/spectral-mesh/`** and **`helm/spectral-edge/`**. See each chart’s **`README.md`** for **versioning** (`Chart.yaml` **`version`** / **`appVersion`**) and **upgrade** steps.
- **Enterprise-oriented defaults:** **[`helm/spectral-edge/values-enterprise.yaml`](../helm/spectral-edge/values-enterprise.yaml)** — example **PDB**, **replicas**, **resources** (adjust for your SLOs).

### Upgrade pattern (edge)

1. Read **release notes** / **`CHANGELOG.md`** for breaking flag or metric renames.  
2. **Pin image tag** to a tested digest or semver tag (not `latest` in production).  
3. `helm upgrade` with the same **values** file; roll **Deployment**; watch **`/readyz`** and **`spectral_edge_*`** metrics.  
4. **Policy:** `SIGHUP` reload where supported; otherwise rolling restart.

### Upgrade pattern (mesh)

1. **DaemonSet** rolling update: new image, same **policy** ConfigMap/Secret mounts.  
2. Expect brief **per-node** churn; confirm **uprobe** attach and **ringbuf** drop metrics after upgrade ([`MESH_RUNBOOK.md`](MESH_RUNBOOK.md)).

### Air-gapped / private registry

- **Mirror** images to your registry; **no** outbound internet required at runtime if policy files and images are internal.  
- Mount **policy** from **ConfigMap** / **Secret** / **CSI** as you do for other apps.  
- Generate **SBOM** offline with **`cyclonedx-gomod`** or **Syft** for audits ([`SECURITY.md`](SECURITY.md)).

## 3. Operations

| Topic | Doc |
|--------|-----|
| **Mesh** (BPF, ringbuf, uprobes, reload) | [`RUNBOOK.md`](RUNBOOK.md), **[`MESH_RUNBOOK.md`](MESH_RUNBOOK.md)** |
| **Edge** (auth, proxies, rate limits) | [`EDGE_PRODUCTION.md`](EDGE_PRODUCTION.md), [`EDGE.md`](EDGE.md) |
| **Threat model (edge)** | [`EDGE_THREAT_MODEL.md`](EDGE_THREAT_MODEL.md) |
| **Capacity (edge)** | [`EDGE_CAPACITY.md`](EDGE_CAPACITY.md) |

### High availability

- **`spectral-edge`:** Multiple **Deployment** replicas; **PodDisruptionBudget** (see chart values); **Session affinity** only if your clients require it (most API clients are stateless).  
- **`spectral-mesh`:** **DaemonSet** — HA is **per node**; failure domain is the **host**. Plan **node** maintenance accordingly.

### SLO-oriented signals

- **Edge:** `spectral_edge_http_request_duration_seconds`, upstream errors, policy reload counters ([`EDGE.md`](EDGE.md) metrics list).  
- **Mesh:** `spectral_mesh_ringbuf_*`, uprobe attach counters ([`RUNBOOK.md`](RUNBOOK.md)).

## 4. Identity and secrets at the edge

- **OIDC / SSO** is usually implemented at the **ingress** or **API gateway** in front of **`spectral-edge`**, not inside the binary.  
- **API keys:** Helm **`apiKey`** + **`SPECTRAL_EDGE_API_KEY`**; rotate by updating **Kubernetes Secret** and rolling pods.  
- **mTLS:** Supported via **`spectral-edge`** flags ([`EDGE.md`](EDGE.md)); terminate or pass through per your platform.

## 5. Kubernetes policy (PSA / SCC)

- **`spectral-mesh`:** Requires **privileged**-class access (BPF, uprobes, **hostPID**). **GKE Autopilot** and strict **Pod Security** profiles often **block** this—use **Standard** node pools or **OpenShift** with appropriate **SCC** ([`openshift/`](../openshift/)).  
- **`spectral-edge`:** Runs **non-root** in the chart defaults—suitable for **restricted** namespaces where **LoadBalancer** / **Ingress** are allowed.

## 6. Product boundaries (set expectations in RFPs)

- **OpenSSL `libssl`:** Primary supported stack for the **host sensor**; other TLS implementations may be invisible ([`README.md`](../README.md)).  
- **Edge body size:** Buffered scanning up to **`-max-body`**; not a streaming body scanner ([`EDGE.md`](EDGE.md)).  
- **Blocking (mesh):** Kernel/userspace alignment is a **roadmap** hardening area ([`README.md`](../README.md) roadmap).

## 7. Reference architecture

A typical **self-hosted** pattern:

```text
Internet / corporate clients
  → API gateway / WAF / SSO (customer-owned)
  → internal load balancer
  → spectral-edge (policy scan, optional -upstream to LLM API)
```

Host coverage:

```text
spectral-mesh DaemonSet on Linux worker nodes → metrics + policy_alert to customer SIEM
```

Pick **one** cloud reference from the **DEPLOY_*** guides as your **named** supported stack for first enterprise pilots.

## Related

- [`POLICY_MESH_AND_EDGE.md`](POLICY_MESH_AND_EDGE.md) — shared policy file  
- [`PACKAGING.md`](PACKAGING.md) — privileges, systemd, PSA notes  
